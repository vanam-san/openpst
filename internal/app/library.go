package app

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vanam-san/openpst/internal/index"
	"github.com/vanam-san/openpst/internal/ingest"
	"github.com/vanam-san/openpst/internal/mail"
	"github.com/vanam-san/openpst/internal/pst"
	"github.com/vanam-san/openpst/internal/smime"
)

// library opens emails for reading. It keeps recently used PST files open for a short time, so
// moving through results is quick, then lets go of them so other programs can use them.
type library struct {
	s *Service

	mu     sync.Mutex
	files  map[int64]*openFile
	emails []*openEmail    // most recent last
	opened map[string]bool // every file opened without adding it, so that no save can replace it
}

type openFile struct {
	f       *pst.File
	version version
	refs    int
	used    time.Time
	gone    bool // close when the last user is done

	mu      sync.Mutex
	folders []pst.Folder // read on first use
	rows    []pst.Row    // the folder listed last
	listed  pst.NID
	shown   []int32 // places in rows, in the order shown
	how     Listing
}

// version tells whether a file on disk is still the one that was opened.
type version struct {
	size int64
	time time.Time
}

func versionOf(path string) version {
	info, err := os.Stat(path)
	if err != nil {
		return version{}
	}
	return version{info.Size(), info.ModTime()}
}

// The key of an email says where it is, so it can be opened again at any time:
//
//	12              the email with this id in the index
//	pst:3:200024    an item of an added file, by its number there
//	file:C:\a.eml   a file that was opened without adding it
//	12|0|2          the third attachment of the first attachment of email 12
const inside = "|" // can't be part of a Windows path

// openEmail is an email with the place it came from. Emails read from a PST need it open to read
// their attachments, so those hold on to its file.
type openEmail struct {
	key      string
	m        *mail.Message
	source   int64 // 0 for a file opened without adding it
	path     string
	name     string
	folder   string
	file     *openFile
	version  version // of a MSG or EML file
	props    []mail.Property
	attached bool   // came from inside another email
	outer    string // subject of the email this one is attached to
}

const (
	keepFile   = time.Minute
	keepEmails = 12
)

func (l *library) tidy(quit <-chan struct{}) {
	for {
		select {
		case <-quit:
			return
		case <-time.After(20 * time.Second):
		}
		l.mu.Lock()
		for id, f := range l.files {
			if f.refs == 0 && time.Since(f.used) > keepFile {
				l.drop(id)
			}
		}
		l.mu.Unlock()
	}
}

// drop closes a file and forgets the emails read from it. l.mu must be held.
func (l *library) drop(id int64) {
	f := l.files[id]
	if f == nil {
		return
	}
	delete(l.files, id)
	l.emails = slices.DeleteFunc(l.emails, func(e *openEmail) bool { return e.file == f })
	if f.gone = true; f.refs == 0 {
		f.f.Close()
	}
}

func (l *library) forget(id int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.drop(id)
	l.emails = slices.DeleteFunc(l.emails, func(e *openEmail) bool { return e.source == id })
}

func (l *library) closeAll() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for id := range l.files {
		l.drop(id)
	}
}

func (l *library) release(f *openFile) {
	if f == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	f.used = time.Now()
	if f.refs--; f.refs == 0 && f.gone {
		f.f.Close()
	}
}

func (l *library) acquire(id int64, path string) (*openFile, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f, now := l.files[id], versionOf(path)
	if f != nil && now != f.version && now != (version{}) {
		l.drop(id)
		f = nil
	}
	if f == nil {
		p, err := pst.Open(path)
		if err != nil {
			return nil, err
		}
		f = &openFile{f: p, version: now}
		if l.files == nil {
			l.files = map[int64]*openFile{}
		}
		l.files[id] = f
	}
	f.refs++
	f.used = time.Now()
	return f, nil
}

func (l *library) keep(e *openEmail) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.emails = append(l.emails, e)
	if len(l.emails) > keepEmails {
		l.emails = slices.Delete(l.emails, 0, 1)
	}
}

func (l *library) remember(path string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.opened == nil {
		l.opened = map[string]bool{}
	}
	l.opened[path] = true
}

func (l *library) openedFiles() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Collect(maps.Keys(l.opened))
}

// refresh forgets an email if its file has changed since, so that opening it shows what the file
// holds now.
func (l *library) refresh(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	base, _, _ := strings.Cut(key, inside)
	for _, e := range l.emails {
		if e.key != base || e.file != nil {
			continue
		}
		if now := versionOf(e.path); now != e.version && now != (version{}) {
			l.emails = slices.DeleteFunc(l.emails, func(e *openEmail) bool { return e.key == base || strings.HasPrefix(e.key, base+inside) })
		}
		return
	}
}

// browse opens an added Outlook data file. The caller must call done.
func (l *library) browse(id int64) (f *openFile, source index.Source, done func(), err error) {
	x, q, err := l.s.parts()
	if err != nil {
		return nil, source, nil, err
	}
	if source, err = x.Source(id); err != nil {
		return nil, source, nil, errors.New("This file is no longer in the list.")
	}
	if !source.Unlocked {
		return nil, source, nil, plain(ingest.ErrLocked)
	}
	if f, err = l.acquire(id, source.Path); err != nil {
		go q.Check() // shows the file as missing if it is
		return nil, source, nil, plain(err)
	}
	return f, source, func() { l.release(f) }, nil
}

func (f *openFile) tree() []pst.Folder {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.folders == nil {
		f.folders = f.f.Folders()
	}
	return f.folders
}

func (f *openFile) path(id pst.NID) string {
	for _, x := range f.tree() {
		if x.ID == id {
			return x.Path
		}
	}
	return ""
}

// get returns an email by key, reading it if needed. The caller must call done.
func (l *library) get(key string) (e *openEmail, done func(), err error) {
	l.mu.Lock()
	for i, old := range l.emails {
		if old.key == key {
			l.emails = append(slices.Delete(l.emails, i, i+1), old)
			if old.file != nil {
				old.file.refs++
				old.file.used = time.Now()
			}
			l.mu.Unlock()
			return old, func() { l.release(old.file) }, nil
		}
	}
	l.mu.Unlock()

	if i := strings.LastIndex(key, inside); i > 0 {
		return l.attached(key[:i], key[i+1:])
	}
	if path, ok := strings.CutPrefix(key, "file:"); ok {
		e = &openEmail{key: key, version: versionOf(path), path: path, name: filepath.Base(path)}
		m, err := mail.ReadFile(path)
		if err != nil {
			return nil, nil, plain(err)
		}
		l.remember(path)
		e.m, e.props = smime.Open(m, true), m.Properties
		l.keep(e)
		return e, func() {}, nil
	}
	if at, ok := strings.CutPrefix(key, "pst:"); ok {
		a, b, _ := strings.Cut(at, ":")
		source, err1 := strconv.ParseInt(a, 10, 64)
		node, err2 := strconv.ParseUint(b, 16, 32)
		if err1 != nil || err2 != nil {
			return nil, nil, errNotOpen
		}
		return l.read(key, source, pst.NID(node))
	}
	id, err := strconv.ParseInt(key, 10, 64)
	if err != nil {
		return nil, nil, errNotOpen
	}
	x, q, err := l.s.parts()
	if err != nil {
		return nil, nil, err
	}
	row, err := x.Email(id)
	if err != nil {
		return nil, nil, errors.New("This email is no longer in the index.")
	}
	source, err := x.Source(row.Source)
	if err != nil {
		return nil, nil, err
	}
	if !ingest.Single(source.Path) {
		return l.read(key, source.ID, pst.NID(row.Node))
	}
	e = &openEmail{key: key, source: source.ID, version: versionOf(source.Path), path: source.Path, name: source.Name}
	m, err := mail.ReadFile(source.Path)
	if err != nil {
		go q.Check()
		return nil, nil, plain(err)
	}
	e.m, e.props = smime.Open(m, true), m.Properties
	l.keep(e)
	return e, func() {}, nil
}

var errNotOpen = errors.New("This email is no longer open. Go back and open it again.")

// attached opens an email that is attached to another one.
func (l *library) attached(outer, number string) (*openEmail, func(), error) {
	if strings.Count(outer, inside) >= 20 {
		return nil, nil, errors.New("These emails are inside each other too many times.")
	}
	o, done, err := l.get(outer)
	if err != nil {
		return nil, nil, err
	}
	defer done()
	i, err := strconv.Atoi(number)
	if err != nil || i < 0 || i >= len(o.m.Attachments) {
		return nil, nil, errors.New("This attachment no longer exists.")
	}
	a := o.m.Attachments[i]
	m := a.Message
	if m == nil {
		b, err := a.Bytes(mail.MaxFile)
		if err == nil {
			m, err = mail.Parse(b)
		}
		if err != nil {
			return nil, nil, errors.New("This attached email can't be read.")
		}
	}
	e := &openEmail{
		key: outer + inside + number, m: smime.Open(m, true), source: o.source, path: o.path, name: o.name, folder: o.folder, file: o.file,
		props: m.Properties, attached: true, outer: o.m.Subject,
	}
	if e.file != nil {
		l.mu.Lock()
		e.file.refs++
		l.mu.Unlock()
	}
	l.keep(e)
	return e, func() { l.release(e.file) }, nil
}

// read opens an item of an added Outlook data file.
func (l *library) read(key string, id int64, node pst.NID) (*openEmail, func(), error) {
	f, source, done, err := l.browse(id)
	if err != nil {
		return nil, nil, err
	}
	e := &openEmail{key: key, source: source.ID, path: source.Path, name: source.Name, file: f}
	raw, err := f.f.Find(node)
	if err != nil {
		done()
		var broken *pst.ReadError
		if !errors.As(err, &broken) {
			err = fmt.Errorf("this email could not be read. The file may have changed since it was indexed (%w)", err)
			return nil, nil, errors.New(strings.ToUpper(err.Error()[:1]) + err.Error()[1:])
		}
		return nil, nil, plain(err)
	}
	e.m, e.props = smime.Open(mail.FromPST(raw), true), mail.Properties(raw)
	if parent, err := f.f.Parent(node); err == nil {
		e.folder = f.path(parent)
	}
	l.keep(e)
	return e, done, nil
}
