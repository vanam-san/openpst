// Package app holds what the screens can ask the program to do. Every exported method of Service
// can be called from the frontend.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/vanam-san/openpst/internal/disk"
	"github.com/vanam-san/openpst/internal/drive"
	"github.com/vanam-san/openpst/internal/index"
	"github.com/vanam-san/openpst/internal/ingest"
)

// Desktop is what the service needs from the window it runs in.
type Desktop interface {
	Emit(event string, data any)
	PickFiles() ([]string, error)
	PickFolder(title string) (string, error)
	PickSave(title, name string) (string, error)
	OpenURL(url string) error
	ShowFile(path string) error
	OpenFile(path string, choose bool) error
}

// Service is the app behind the screens.
type Service struct {
	desktop      Desktop
	version      string
	settingsPath string

	mu         sync.Mutex
	settings   Settings
	x          *index.Index
	q          *ingest.Queue
	indexError string
	pending    []string // files given on the command line
	drives     map[string]driveSeen
	results    []found
	nextResult int
	stopSearch context.CancelFunc
	rest       *time.Timer // gives memory back when no one is searching

	changed chan struct{}
	quit    chan struct{}
	closing sync.Once
	library library
	export  exportJob
	temp    tempFiles
}

type driveSeen struct {
	info drive.Info
	at   time.Time
}

// New starts the service. configDir holds the settings, indexDir the search index unless the user
// chose another folder.
func New(desktop Desktop, version, configDir, indexDir string) *Service {
	s := &Service{
		desktop: desktop, version: version, settingsPath: filepath.Join(configDir, "settings.json"),
		rest:   time.AfterFunc(5*time.Second, debug.FreeOSMemory),
		drives: map[string]driveSeen{}, changed: make(chan struct{}, 1), quit: make(chan struct{}),
	}
	var damaged error
	s.settings, damaged = loadSettings(s.settingsPath, indexDir)
	// The index is found again after the app is installed to another folder. With OPENPST_HOME both
	// folders are the same and may be on a USB drive, whose letter changes.
	if indexDir != configDir && damaged == nil {
		_ = s.settings.save(s.settingsPath)
	}
	s.library.s = s
	s.openIndex(true)
	go s.announce()
	go s.library.tidy(s.quit)
	go removeOldTemp()
	return s
}

// openIndex opens the index. With resume, files that were partly indexed continue.
func (s *Service) openIndex(resume bool) {
	x, err := index.Open(s.settings.IndexDir)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.x, s.q, s.indexError = nil, nil, ""
	if err != nil {
		s.indexError = fmt.Sprintf("The search index in %s can't be opened: %v", s.settings.IndexDir, err)
		return
	}
	s.x, s.q = x, ingest.New(x, s.touch)
	q := s.q
	go func() {
		_ = q.Check()
		if resume {
			s.mu.Lock()
			if s.q == q { // not closed or moved meanwhile
				_ = q.Resume()
			}
			s.mu.Unlock()
		}
		_ = x.Load()
		s.touch()
		_ = x.ClearLeftovers(context.Background())
	}()
}

// Close stops all work. Indexing continues from the same place next time.
//
//wails:ignore
func (s *Service) Close() { s.closing.Do(s.close) }

func (s *Service) close() {
	s.CancelExport()
	s.export.wg.Wait()
	s.temp.remove()
	s.mu.Lock()
	x, q := s.x, s.q
	s.x, s.q = nil, nil
	s.mu.Unlock()
	close(s.quit)
	s.rest.Stop()
	if q != nil {
		q.Pause()
	}
	s.library.closeAll()
	if x != nil {
		x.Close()
	}
}

// touch asks for the screens to be updated soon.
func (s *Service) touch() {
	select {
	case s.changed <- struct{}{}:
	default:
	}
}

// announce sends the state to the screens after changes, a few times a second at most.
func (s *Service) announce() {
	for {
		select {
		case <-s.quit:
			return
		case <-s.changed:
			if state, err := s.State(); err == nil {
				s.desktop.Emit("state", state)
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
}

var errNoIndex = errors.New("the search index is not open")

func (s *Service) parts() (*index.Index, *ingest.Queue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.x == nil {
		return nil, nil, errNoIndex
	}
	return s.x, s.q, nil
}

// File is an added file as the screens show it.
type File struct {
	index.Source
	Type  string     `json:"type"` // "PST", "MSG" or "EML"
	Drive drive.Info `json:"drive"`
}

// State is everything the screens need to know about the added files.
type State struct {
	Version    string     `json:"version"`
	Files      []File     `json:"files"`
	Running    bool       `json:"running"`
	Settings   Settings   `json:"settings"`
	IndexDrive drive.Info `json:"indexDrive"`
	IndexFree  uint64     `json:"indexFree"`
	IndexError string     `json:"indexError"`
}

func (s *Service) drive(path string) drive.Info {
	key := filepath.VolumeName(path)
	if key == "" {
		key = filepath.Dir(path)
	}
	s.mu.Lock()
	seen, ok := s.drives[key]
	s.mu.Unlock()
	if ok && time.Since(seen.at) < time.Minute {
		return seen.info
	}
	info := drive.Of(path)
	s.mu.Lock()
	s.drives[key] = driveSeen{info, time.Now()}
	s.mu.Unlock()
	return info
}

// State returns the current state. The "state" event sends the same after each change.
func (s *Service) State() (State, error) {
	s.mu.Lock()
	x, q := s.x, s.q
	state := State{Version: s.version, Files: []File{}, Settings: s.settings, IndexError: s.indexError}
	s.mu.Unlock()
	state.IndexDrive = s.drive(filepath.Join(state.Settings.IndexDir, index.FileName))
	state.IndexFree = drive.Free(state.Settings.IndexDir)
	if x == nil {
		return state, nil
	}
	sources, err := x.Sources()
	if err != nil {
		return state, err
	}
	for _, src := range sources {
		if src.Status == index.Removing {
			continue
		}
		state.Files = append(state.Files, File{
			Source: src, Type: strings.ToUpper(strings.TrimPrefix(filepath.Ext(src.Path), ".")), Drive: s.drive(src.Path),
		})
	}
	state.Running = q.Running()
	return state, nil
}

// Rejected is a file that could not be added.
type Rejected struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// ChooseFiles lets the user pick files and adds them.
func (s *Service) ChooseFiles() ([]Rejected, error) {
	paths, err := s.desktop.PickFiles()
	if err != nil {
		return nil, err
	}
	return s.AddFiles(paths)
}

// AddFiles adds files, or every email file inside a folder.
func (s *Service) AddFiles(paths []string) ([]Rejected, error) {
	_, q, err := s.parts()
	if err != nil {
		return nil, err
	}
	rejected := []Rejected{}
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			rejected = append(rejected, s.addFolder(q, path)...)
			continue
		}
		if _, err := q.Add(path); errors.Is(err, ingest.ErrAdded) {
			rejected = append(rejected, Rejected{filepath.Base(path), "This file has already been added."})
		} else if err != nil {
			rejected = append(rejected, Rejected{filepath.Base(path), ingest.Describe(err)})
		}
	}
	return rejected, nil
}

func (s *Service) addFolder(q *ingest.Queue, dir string) (rejected []Rejected) {
	found := 0
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // a folder that can't be opened
		}
		if d.Type().IsRegular() && (ingest.Mailbox(path) || ingest.Single(path)) {
			found++
			if _, err := q.Add(path); err != nil && !errors.Is(err, ingest.ErrAdded) {
				rejected = append(rejected, Rejected{d.Name(), ingest.Describe(err)})
			}
		}
		return nil
	})
	if found == 0 {
		rejected = append(rejected, Rejected{filepath.Base(dir), "This folder holds no PST, OST, MSG or EML files."})
	}
	return rejected
}

// Unlock tries a password. It returns false when the password is wrong.
func (s *Service) Unlock(id int64, password string) (bool, error) {
	_, q, err := s.parts()
	if err != nil {
		return false, err
	}
	ok, err := q.Unlock(id, password)
	return ok, plain(err)
}

func (s *Service) queue(fn func(*ingest.Queue) error) error {
	_, q, err := s.parts()
	if err != nil {
		return err
	}
	return plain(fn(q))
}

// plain turns an error into words for the user.
func plain(err error) error {
	if err == nil {
		return nil
	}
	return errors.New(ingest.Describe(err))
}

func (s *Service) Skip(id int64) error {
	return s.queue(func(q *ingest.Queue) error { return q.Skip(id) })
}
func (s *Service) Retry(id int64) error {
	return s.queue(func(q *ingest.Queue) error { return q.Retry(id) })
}

// StartIndexing starts or continues with every waiting file.
func (s *Service) StartIndexing() error {
	return s.queue(func(q *ingest.Queue) error { q.Start(); return nil })
}

// PauseIndexing stops until StartIndexing.
func (s *Service) PauseIndexing() error {
	return s.queue(func(q *ingest.Queue) error { q.Pause(); return nil })
}

// Remove takes a file out of the app. The file itself stays where it is.
func (s *Service) Remove(id int64) error {
	s.library.forget(id)
	return s.queue(func(q *ingest.Queue) error { return q.Remove(id) })
}

// Update indexes a changed file again.
func (s *Service) Update(id int64) error {
	s.library.forget(id)
	return s.queue(func(q *ingest.Queue) error { return q.Update(id) })
}

// Locate asks where a missing file is now. It returns false when the user cancels.
func (s *Service) Locate(id int64) (bool, error) {
	paths, err := s.desktop.PickFiles()
	if err != nil || len(paths) == 0 {
		return false, err
	}
	_, q, err := s.parts()
	if err != nil {
		return false, err
	}
	if err := q.Locate(id, paths[0]); err != nil {
		if strings.HasPrefix(err.Error(), "this is a different file") {
			return false, errors.New("This is a different file from the one that was indexed.")
		}
		return false, plain(err)
	}
	return true, nil
}

// Dark reports whether the window starts dark. system says whether Windows is.
//
//wails:ignore
func (s *Service) Dark(system bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings.Theme == "dark" || s.settings.Theme == "system" && system
}

// SetTheme saves the chosen theme.
func (s *Service) SetTheme(theme string) error {
	return s.change(func(set *Settings) {
		if slices.Contains([]string{"system", "light", "dark"}, theme) {
			set.Theme = theme
		}
	})
}

// SetLayout saves how the screens for folders are arranged.
func (s *Service) SetLayout(layout string) error {
	return s.change(func(set *Settings) {
		if layout == "default" || layout == "classic" {
			set.Layout = layout
		}
	})
}

// SetUnselected remembers which files are left out of searches.
func (s *Service) SetUnselected(ids []int64) error {
	if ids == nil {
		ids = []int64{}
	}
	return s.change(func(set *Settings) { set.Unselected = ids })
}

func (s *Service) change(fn func(*Settings)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.settings)
	return s.settings.save(s.settingsPath)
}

// ChangeIndexFolder lets the user move the index. It returns false when the user cancels.
func (s *Service) ChangeIndexFolder() (bool, error) {
	dir, err := s.desktop.PickFolder("Choose a folder for the search index")
	if err != nil || dir == "" {
		return false, err
	}
	return true, s.moveIndex(dir)
}

func (s *Service) moveIndex(dir string) error {
	s.mu.Lock()
	x, q, old := s.x, s.q, s.settings.IndexDir
	s.mu.Unlock()
	if same, _ := filepath.Rel(old, dir); same == "." {
		return nil
	}
	to := filepath.Join(dir, index.FileName)
	if _, err := os.Stat(to); err == nil {
		return errors.New("This folder already holds an OpenPST index. Choose another folder.")
	}
	files, err := indexFiles(old)
	if err != nil && x != nil {
		return fmt.Errorf("The index could not be moved: %w", err)
	}
	var size uint64
	for _, p := range files {
		if info, err := os.Stat(p); err == nil {
			size += uint64(info.Size())
		}
	}
	if drive.Free(dir) < size/10*11 {
		return errors.New("There isn't enough free space in this folder for the index.")
	}
	running := q != nil && q.Running()
	if x != nil {
		q.Pause()
		s.library.closeAll()
		s.mu.Lock()
		s.x, s.q = nil, nil
		s.mu.Unlock()
		if err := x.Close(); err != nil {
			s.openIndex(false)
			return err
		}
		if files, err = indexFiles(old); err == nil {
			err = copyIndex(files, dir)
		}
		if err != nil {
			s.openIndex(false)
			return fmt.Errorf("The index could not be moved: %w", err)
		}
	}
	err = s.change(func(set *Settings) { set.IndexDir = dir })
	s.openIndex(false)
	if err != nil {
		return err
	}
	if x != nil {
		_, now, err := s.parts()
		if err != nil {
			s.touch()
			return fmt.Errorf("The index doesn't open in the new folder. The old one is still in %s.", old)
		}
		if running {
			now.Start()
		}
		s.touch()
		if removeAll(files) != nil {
			return fmt.Errorf("The index was moved, but the old copy in %s could not be deleted. It holds text from your emails, so delete it yourself.", old)
		}
	}
	s.touch()
	if x == nil {
		return fmt.Errorf("OpenPST uses the new folder now. The old index could not be opened, so it was not moved. If %s still has a file named %s, delete it yourself: it holds text from your emails.", old, index.FileName)
	}
	return nil
}

// copyIndex copies the files of a closed index to dir, all or none. When its drive is full, the
// newest emails are still in the -wal file.
func copyIndex(files []string, dir string) error {
	var made []string
	for _, p := range files {
		info, err := os.Stat(p)
		if err == nil && (info.Size() == 0 || strings.HasSuffix(p, "-shm")) {
			continue
		}
		if err == nil {
			err = copyInto(dir, p)
		}
		if err != nil {
			_ = removeAll(made)
			return err
		}
		made = append(made, filepath.Join(dir, filepath.Base(p)))
	}
	return nil
}

func copyInto(dir, path string) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	return disk.Replace(filepath.Join(dir, filepath.Base(path)), func(out *os.File) error { _, err := io.Copy(out, in); return err })
}

// ResetIndex starts with an empty index when the old one can't be opened. The old file is kept
// under another name.
func (s *Service) ResetIndex() error {
	if x, _, _ := s.parts(); x != nil {
		return nil
	}
	path := filepath.Join(s.settings.IndexDir, index.FileName)
	if err := os.Rename(path, path+time.Now().Format(".20060102-150405.old")); err != nil && !os.IsNotExist(err) {
		return err
	}
	_ = os.Remove(path + "-wal")
	_ = os.Remove(path + "-shm")
	s.openIndex(false)
	s.touch()
	return nil
}

// Folders lists the folders of all searchable files.
func (s *Service) Folders() ([]index.Folder, error) {
	x, _, err := s.parts()
	if err != nil {
		return nil, err
	}
	return x.Folders()
}

type found struct {
	id  int
	ids []int64
}

// Found is the outcome of a search. Page returns the emails themselves.
type Found struct {
	ID    int          `json:"id"`
	Total int          `json:"total"`
	Terms []index.Term `json:"terms"` // what to highlight
}

// Search finds emails. A newer search stops an older one.
func (s *Service) Search(q index.Query) (Found, error) {
	x, _, err := s.parts()
	if err != nil {
		return Found{}, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.mu.Lock()
	if s.stopSearch != nil {
		s.stopSearch()
	}
	s.stopSearch = cancel
	s.nextResult++
	s.rest.Reset(5 * time.Second)
	id := s.nextResult
	s.mu.Unlock()
	ids, err := x.Search(ctx, q)
	if err != nil {
		if ctx.Err() != nil {
			return Found{}, errors.New("cancelled")
		}
		return Found{}, err
	}
	s.mu.Lock()
	s.results = append(s.results, found{id, ids})
	if len(s.results) > 3 {
		s.results = slices.Delete(s.results, 0, 1)
	}
	s.mu.Unlock()
	out := Found{ID: id, Total: len(ids), Terms: []index.Term{}}
	for _, t := range index.Terms(q.Text) {
		if !t.Not {
			out.Terms = append(out.Terms, t)
		}
	}
	return out, nil
}

// Page returns some of the emails a search found.
func (s *Service) Page(id, offset, count int) ([]index.Email, error) {
	x, _, err := s.parts()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	i := slices.IndexFunc(s.results, func(f found) bool { return f.id == id })
	var ids []int64
	if i >= 0 {
		ids = s.results[i].ids
	}
	s.mu.Unlock()
	if offset < 0 || offset >= len(ids) || count <= 0 {
		return []index.Email{}, nil
	}
	return x.Emails(ids[offset:min(len(ids), offset+min(count, 200))])
}

// OpenLink opens a link from an email in the browser, after the screen has asked the user.
func (s *Service) OpenLink(link string) error {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto" {
		return errors.New("This link can't be opened.")
	}
	return s.desktop.OpenURL(u.String())
}

// ShowFile shows a saved file in File Explorer.
func (s *Service) ShowFile(path string) error { return s.desktop.ShowFile(path) }

// Receive takes files opened from Windows, such as a double-clicked MSG file.
//
//wails:ignore
func (s *Service) Receive(paths []string) {
	s.mu.Lock()
	for _, p := range paths {
		if p != "" && !strings.HasPrefix(p, "-") {
			s.pending = append(s.pending, p)
		}
	}
	n := len(s.pending)
	s.mu.Unlock()
	if n > 0 {
		s.desktop.Emit("received", nil)
	}
}

// Received returns the files from Receive once.
func (s *Service) Received() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.pending
	s.pending = nil
	if out == nil {
		out = []string{}
	}
	return out
}
