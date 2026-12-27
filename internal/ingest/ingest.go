// Package ingest reads mailbox files into the index. It works through a queue, one file at a time
// on each drive, and can stop at any moment and continue later.
package ingest

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/vanam-san/openpst/internal/drive"
	"github.com/vanam-san/openpst/internal/index"
	"github.com/vanam-san/openpst/internal/mail"
	"github.com/vanam-san/openpst/internal/pst"
	"github.com/vanam-san/openpst/internal/smime"
)

const (
	readAhead   = 100       // emails read together
	batchEmails = 1000      // emails saved in one step
	batchBytes  = 16 << 20  // or this much text, whichever comes first
	maxBody     = 1 << 20   // characters of one email that are searchable
	snippetSize = 160       // characters shown under a result
	spareSpace  = 300 << 20 // always left free on the index drive
)

// Queue indexes the files that have been added.
type Queue struct {
	x      *index.Index
	notify func() // called after every change

	mu     sync.Mutex
	run    bool
	ctx    context.Context
	cancel context.CancelFunc
	active map[int64]*job
	held   map[int64]int // files being removed or updated, which must not start
	wg     sync.WaitGroup
}

type job struct {
	drive  string
	cancel context.CancelFunc
	done   chan struct{}
}

func New(x *index.Index, notify func()) *Queue {
	return &Queue{x: x, notify: notify, active: map[int64]*job{}, held: map[int64]int{}}
}

// Running reports whether the queue is working or paused.
func (q *Queue) Running() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.run && len(q.active) > 0
}

// Start works through every waiting file.
func (q *Queue) Start() {
	q.mu.Lock()
	if !q.run {
		q.run = true
		q.ctx, q.cancel = context.WithCancel(context.Background())
	}
	q.mu.Unlock()
	q.schedule()
}

// Resume continues with files that were partly read when the app closed. Files that were never
// started keep waiting for Start.
func (q *Queue) Resume() error {
	sources, err := q.x.Sources()
	if err != nil {
		return err
	}
	for _, s := range sources {
		if s.Status == index.Waiting && (s.Total > 0 || s.ModTime == 0) {
			q.Start()
			break
		}
	}
	return nil
}

// Pause stops after the emails being saved now and returns once everything has stopped.
func (q *Queue) Pause() {
	q.mu.Lock()
	if q.run {
		q.run = false
		q.cancel()
	}
	q.mu.Unlock()
	q.wg.Wait()
	q.notify()
}

// schedule starts the next waiting file on every drive that is free.
func (q *Queue) schedule() {
	defer q.notify()
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.run {
		return
	}
	// Read under the lock, so that a file held or removed meanwhile is not started.
	sources, err := q.x.Sources()
	if err != nil {
		return
	}
	busy := map[string]bool{}
	for _, j := range q.active {
		busy[j.drive] = true
	}
	for _, s := range sources {
		if s.Status != index.Waiting || q.active[s.ID] != nil || q.held[s.ID] > 0 {
			continue
		}
		d := drive.Of(s.Path).ID
		if busy[d] {
			continue
		}
		busy[d] = true
		ctx, cancel := context.WithCancel(q.ctx)
		j := &job{drive: d, cancel: cancel, done: make(chan struct{})}
		q.active[s.ID] = j
		q.wg.Go(func() {
			q.index(ctx, s.ID)
			q.mu.Lock()
			delete(q.active, s.ID)
			q.mu.Unlock()
			cancel()
			close(j.done)
			q.schedule()
		})
	}
}

// stop ends work on one file and waits for it. The file can't start again until release is called.
func (q *Queue) stop(id int64) (release func()) {
	q.mu.Lock()
	q.held[id]++
	j := q.active[id]
	q.mu.Unlock()
	if j != nil {
		j.cancel()
		<-j.done
	}
	return sync.OnceFunc(func() {
		q.mu.Lock()
		defer q.mu.Unlock()
		if q.held[id]--; q.held[id] == 0 {
			delete(q.held, id)
		}
	})
}

// Describe explains an error from opening or reading a file in plain words.
func Describe(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "The file can't be found. It may have been moved, or its drive is disconnected."
	case errors.Is(err, errSpace):
		return "There isn't enough free space for the index. Free some space or choose another index folder."
	case errors.Is(err, fs.ErrPermission):
		return "Windows doesn't allow this file to be read. Check its permissions."
	case drive.Busy(err):
		return "Another program is using this file. Close Outlook, then try again."
	case errors.Is(err, ErrLocked):
		return "This file needs its password first."
	case errors.Is(err, mail.ErrNotEmail):
		return "This is not an MSG or EML email."
	case errors.Is(err, pst.ErrNotPST):
		return "This is not an Outlook data file."
	case errors.Is(err, pst.ErrVersion):
		return "This version of the Outlook data file format is not supported."
	case errors.Is(err, pst.ErrDamaged):
		return "The file is too damaged to open. Outlook's Inbox Repair Tool (scanpst.exe) may be able to repair a copy of it."
	}
	return "The file can't be read: " + err.Error()
}

var (
	// ErrAdded means the same file is in the list already.
	ErrAdded = errors.New("this file has already been added")
	// ErrLocked means the user has not given the file's password yet.
	ErrLocked = errors.New("this file is protected by a password")
)

// Mailbox reports whether path has the name of an Outlook data file.
func Mailbox(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".pst" || ext == ".ost"
}

// Single reports whether path is one email (MSG or EML) and not a mailbox.
func Single(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".msg" || ext == ".eml"
}

// probe opens a file just long enough to identify it.
func probe(path string) (key string, protected bool, err error) {
	if Single(path) {
		if _, err := mail.ReadFile(path); err != nil {
			return "", false, err
		}
		f, err := os.Open(path)
		if err != nil {
			return "", false, err
		}
		defer f.Close()
		h := sha256.New()
		_, err = io.Copy(h, f)
		return fmt.Sprintf("%x", h.Sum(nil)), false, err
	}
	f, err := pst.Open(path)
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	return f.Key(), f.Protected(), nil
}

// Add puts a file in the list. It is indexed after Start, or right away if the queue was started
// before and is not paused.
func (q *Queue) Add(path string) (index.Source, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return index.Source{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return index.Source{}, err
	}
	key, protected, err := probe(path)
	if err != nil {
		return index.Source{}, err
	}
	s := index.Source{
		Path: path, Name: filepath.Base(path), Size: info.Size(), ModTime: info.ModTime().UnixNano(), Key: key, Status: index.Waiting,
		Unlocked: !protected,
	}
	if protected {
		s.Status = index.Locked
	}
	sources, err := q.x.Sources()
	if err != nil {
		return s, err
	}
	for _, old := range sources {
		if old.Status == index.Removing {
			if strings.EqualFold(old.Path, path) {
				if err := q.x.Clear(context.Background(), old.ID, true); err != nil {
					return s, err
				}
			}
			continue
		}
		same := old.Key == s.Key && old.Size == s.Size && old.ModTime == s.ModTime
		if strings.EqualFold(old.Path, path) || same && old.Status != index.Missing {
			return old, ErrAdded
		}
		if same { // the missing file, found again
			return old, q.Locate(old.ID, path)
		}
	}
	if s.ID, err = q.x.AddSource(s); err != nil {
		return s, err
	}
	q.schedule()
	return s, nil
}

// Unlock checks a file's password. The password itself is never stored.
func (q *Queue) Unlock(id int64, password string) (bool, error) {
	s, err := q.x.Source(id)
	if err != nil {
		return false, err
	}
	f, err := pst.Open(s.Path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	if !f.CheckPassword(password) {
		return false, nil
	}
	if err := q.x.Unlock(id); err != nil {
		return false, err
	}
	if s.Status == index.Locked || s.Status == index.Skipped {
		if err := q.x.SetStatus(id, index.Waiting, ""); err != nil {
			return false, err
		}
	}
	q.schedule()
	return true, nil
}

// Skip leaves a protected file out.
func (q *Queue) Skip(id int64) error {
	defer q.notify()
	if s, err := q.x.Source(id); err != nil || s.Unlocked {
		return err
	}
	return q.x.SetStatus(id, index.Skipped, "")
}

// Remove takes a file out of the list and deletes its index. The file itself is not touched.
func (q *Queue) Remove(id int64) error {
	defer q.stop(id)()
	defer q.notify()
	// If the app closes before this is done, Check finishes it.
	if err := q.x.SetStatus(id, index.Removing, ""); err != nil {
		return err
	}
	q.notify() // it leaves the list now; the rest can take a minute
	return q.x.Clear(context.Background(), id, true)
}

// Update indexes a file again from the start.
func (q *Queue) Update(id int64) error {
	release := q.stop(id)
	defer release()
	s, err := q.x.Source(id)
	if err != nil {
		return err
	}
	if !s.Unlocked {
		return ErrLocked
	}
	// Without a known version, the old emails are cleared before the file is read.
	if err := q.x.SetFile(id, s.Path, s.Name, s.Size, 0); err != nil {
		return err
	}
	release()
	return q.Retry(id)
}

// Retry puts a failed or missing file back in the queue. It continues where it stopped.
func (q *Queue) Retry(id int64) error {
	if s, err := q.x.Source(id); err != nil {
		return err
	} else if !s.Unlocked {
		return ErrLocked
	}
	if err := q.x.SetStatus(id, index.Waiting, ""); err != nil {
		return err
	}
	q.Start()
	return nil
}

// Locate records the new place of a file that was moved.
func (q *Queue) Locate(id int64, path string) error {
	s, err := q.x.Source(id)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	key, _, err := probe(path)
	if err != nil {
		return err
	}
	if key != s.Key || info.Size() != s.Size {
		return errors.New("this is a different file from the one that was indexed")
	}
	// The time of the indexed version is kept, so settle sees when the file has changed since. The
	// key of a single email is made from all of it, so that can't have changed.
	if s.Path, s.Name = path, filepath.Base(path); Single(path) {
		s.ModTime = info.ModTime().UnixNano()
	}
	if err := q.x.SetFile(id, s.Path, s.Name, s.Size, s.ModTime); err != nil {
		return err
	}
	return q.settle(s)
}

// settle gives a file that is available again the status it had.
func (q *Queue) settle(s index.Source) error {
	defer q.schedule()
	status := index.Waiting
	if !s.Unlocked {
		status = index.Locked
	} else if s.Total > 0 && s.Done >= s.Total {
		status = index.Ready
		if info, err := os.Stat(s.Path); err == nil && changed(s, info) {
			status = index.Changed
		}
	}
	return q.x.SetStatus(s.ID, status, "")
}

// changed reports whether a file is different from when it was indexed.
func changed(s index.Source, info os.FileInfo) bool {
	return info.Size() != s.Size || info.ModTime().UnixNano() != s.ModTime
}

// Check looks for files that were moved, changed or disconnected since they were indexed.
func (q *Queue) Check() error {
	sources, err := q.x.Sources()
	if err != nil {
		return err
	}
	for _, s := range sources {
		info, err := os.Stat(s.Path)
		switch s.Status {
		case index.Ready, index.Waiting, index.Changed:
			if err != nil {
				err = q.x.SetStatus(s.ID, index.Missing, Describe(err))
			} else if s.Status == index.Ready && changed(s, info) {
				err = q.x.SetStatus(s.ID, index.Changed, "")
			}
		case index.Removing:
			err = q.x.Clear(context.Background(), s.ID, true)
		case index.Missing:
			if err == nil {
				err = q.settle(s)
			} else {
				err = nil
			}
		default:
			err = nil
		}
		if err != nil {
			return err
		}
	}
	q.notify()
	return nil
}

// index reads one file from where it stopped before.
func (q *Queue) index(ctx context.Context, id int64) {
	err := q.read(ctx, id)
	status, message := index.Failed, ""
	switch {
	case errors.Is(err, ErrLocked):
		status = index.Locked
	case err == nil:
		if err = q.x.Finish(id); err == nil {
			return
		}
		message = Describe(err)
	case ctx.Err() != nil:
		status = index.Waiting
	default:
		message = Describe(err)
		var broken *pst.ReadError
		if errors.As(err, &broken) || errors.Is(err, fs.ErrNotExist) {
			status = index.Missing
			message = "The drive stopped responding or the file was moved. Reconnect the drive, then try again."
		}
	}
	_ = q.x.SetStatus(id, status, message)
}

var errSpace = errors.New("there is not enough free space for the index")

func (q *Queue) read(ctx context.Context, id int64) error {
	s, err := q.x.Source(id)
	if err != nil {
		return err
	}
	info, err := os.Stat(s.Path)
	if err != nil {
		return err
	}
	again := changed(s, info)
	if again {
		// A different version of the file: what was indexed may not match any more. The version stays
		// unknown until reading starts, so if this is interrupted it is done again.
		if err := q.x.SetFile(id, s.Path, s.Name, info.Size(), 0); err != nil {
			return err
		}
		if err := q.x.Reset(id); err != nil {
			return err
		}
		q.notify() // clearing can take a minute
		if err := q.x.Clear(ctx, id, false); err != nil {
			return err
		}
		s.Size, s.Total, s.Done = info.Size(), 0, 0
	} else if err := q.x.SetStatus(id, index.Indexing, ""); err != nil {
		return err
	}
	q.notify()
	seen := func() error {
		if !again {
			return nil
		}
		return q.x.SetFile(id, s.Path, s.Name, info.Size(), info.ModTime().UnixNano())
	}
	if free := drive.Free(q.x.Dir()); free < spareSpace+uint64(s.Size)/50 {
		return errSpace
	}
	if Single(s.Path) {
		if err := q.single(s); err != nil {
			return err
		}
		return seen()
	}
	f, err := pst.Open(s.Path)
	if err != nil {
		return err
	}
	defer f.Close()

	if f.Protected() && !s.Unlocked {
		return ErrLocked
	}

	c := f.Contents()
	if len(c.Messages) == 0 && len(c.Problems) > 0 {
		return c.Problems[0]
	}
	folders := make([]index.Folder, 0, len(c.Folders))
	known := map[pst.NID]bool{}
	for _, folder := range c.Folders {
		if folder.Path == "" {
			continue
		}
		folders = append(folders, index.Folder{Node: uint32(folder.ID), Path: folder.Path})
		known[folder.ID] = true
	}
	for _, m := range c.Messages {
		if !known[m.Folder] {
			known[m.Folder] = true
			folders = append(folders, index.Folder{Node: uint32(m.Folder), Path: "Recovered emails"})
		}
	}
	ids, err := q.x.Start(id, len(c.Messages), folders)
	if err != nil {
		return err
	}
	if err := seen(); err != nil {
		return err
	}
	q.notify()
	return q.messages(ctx, f, id, ids, c.Messages, min(s.Done, len(c.Messages)))
}

// single indexes a MSG or EML file.
func (q *Queue) single(s index.Source) error {
	if s.Done > 0 {
		return nil
	}
	m, err := mail.ReadFile(s.Path)
	if err != nil {
		return err
	}
	folders, err := q.x.Start(s.ID, 1, []index.Folder{{}})
	if err != nil {
		return err
	}
	return q.x.Add(s.ID, []index.Email{entry(smime.Open(m, false), folders[0], 0)}, 0, 1)
}

type batch struct {
	emails     []index.Email
	unreadable int
	done       int // position after this batch
	bytes      int
	err        error
}

// messages reads ahead while the previous batch is being saved.
func (q *Queue) messages(ctx context.Context, f *pst.File, id int64, folders map[uint32]int64, refs []pst.MessageRef, from int) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	batches := make(chan batch, 1)
	go func() {
		defer close(batches)
		b := batch{done: from}
		send := func() bool {
			select {
			case batches <- b:
				b = batch{done: b.done}
				return true
			case <-ctx.Done():
				return false
			}
		}
		for b.done < len(refs) && ctx.Err() == nil {
			part := refs[b.done:min(b.done+readAhead, len(refs))]
			for _, r := range readPart(f, part, folders) {
				if b.err = r.err; b.err != nil {
					send()
					return
				}
				if r.unreadable {
					b.unreadable++
				} else if !r.skip {
					b.emails = append(b.emails, r.email)
					b.bytes += len(r.email.Body)
				}
			}
			b.done += len(part)
			if (len(b.emails) >= batchEmails || b.bytes >= batchBytes || b.done%(5*batchEmails) == 0) && !send() {
				return
			}
		}
		send()
	}()
	for b := range batches {
		if b.err != nil {
			return b.err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if drive.Free(q.x.Dir()) < spareSpace {
			return errSpace
		}
		if err := q.x.Add(id, b.emails, b.unreadable, b.done); err != nil {
			return err
		}
		q.notify()
	}
	return ctx.Err()
}

type result struct {
	email            index.Email
	skip, unreadable bool
	err              error
}

func readPart(f *pst.File, refs []pst.MessageRef, folders map[uint32]int64) []result {
	out := make([]result, len(refs))
	var wg sync.WaitGroup
	workers := max(1, min(4, runtime.NumCPU()-1))
	for w := range workers {
		wg.Go(func() {
			for i := w; i < len(refs); i += workers {
				out[i] = readOne(f, refs[i], folders)
			}
		})
	}
	wg.Wait()
	return out
}

func readOne(f *pst.File, ref pst.MessageRef, folders map[uint32]int64) (r result) {
	raw, err := f.Read(ref)
	if err == nil {
		for _, p := range raw.Problems {
			var broken *pst.ReadError
			if errors.As(p, &broken) {
				err = p
			}
		}
	}
	if err != nil {
		var broken *pst.ReadError
		if errors.As(err, &broken) {
			return result{err: err} // the drive, not this email
		}
		return result{unreadable: true}
	}
	if mail.Kind(raw.Class) == "" {
		return result{skip: true}
	}
	return result{email: entry(smime.Open(mail.FromPST(raw), false), folders[uint32(ref.Folder)], uint32(ref.ID))}
}

// entry turns an email into its row in the index.
func entry(m *mail.Message, folder int64, node uint32) index.Email {
	e := index.Email{
		Folder: folder, Node: node, Kind: m.Kind, Subject: m.Subject, Sender: m.From.Name, SenderEmail: m.From.Email,
		Damaged: len(m.Problems) > 0,
	}
	if e.Sender == "" {
		e.Sender = e.SenderEmail
	}
	if !m.Date.IsZero() {
		e.Sent = m.Date.Unix()
	}
	var people []string
	for _, list := range [][]mail.Address{m.To, m.Cc, m.Bcc} {
		for _, a := range list {
			people = append(people, a.String())
		}
	}
	e.Recipients = strings.Join(people, "; ")
	var names []string
	for _, a := range m.Files() {
		names = append(names, a.Name)
	}
	e.Files, e.FileNames = len(names) > 0, strings.Join(names, "\n")
	e.Body = cut(m.PlainText(), maxBody)
	if len(m.Details) > 0 {
		e.Body = cut(m.DetailText()+e.Body, maxBody)
	}
	e.Snippet = snippet(e.Body)
	return e
}

func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}

func snippet(body string) string {
	return cut(strings.Join(strings.Fields(cut(body, 4*snippetSize)), " "), snippetSize)
}
