package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/vanam-san/openpst/internal/export"
	"github.com/vanam-san/openpst/internal/mail"
	"github.com/vanam-san/openpst/internal/pst"
)

// TreeFolder is a folder of an added file.
type TreeFolder struct {
	ID     uint32 `json:"id"`
	Parent uint32 `json:"parent"`
	Name   string `json:"name"`
	Path   string `json:"path"`
	Class  string `json:"class"` // what it is for, such as "IPF.Contact"
	Count  int    `json:"count"`
	Unread int    `json:"unread"`
	Hidden bool   `json:"hidden"` // Outlook does not show it
}

// Tree lists the folders of an added file.
func (s *Service) Tree(source int64) ([]TreeFolder, error) {
	f, _, done, err := s.library.browse(source)
	if err != nil {
		return nil, err
	}
	defer done()
	out := []TreeFolder{}
	for _, x := range f.tree() {
		name := x.Name
		if name == "" {
			name = "Unnamed folder"
			if x.ID == x.Parent {
				name = "Root"
			}
		}
		out = append(out, TreeFolder{ID: uint32(x.ID), Parent: uint32(x.Parent), Name: name, Path: x.Path, Class: x.Class, Count: x.Count, Unread: x.Unread, Hidden: x.Hidden})
	}
	slices.SortFunc(out, func(a, b TreeFolder) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// Row is an item in the list of a folder.
type Row struct {
	ID         uint32 `json:"id"`
	Kind       string `json:"kind"`
	Subject    string `json:"subject"`
	From       string `json:"from"`
	To         string `json:"to"`
	Cc         string `json:"cc"`
	Date       int64  `json:"date"` // Unix seconds, 0 when unknown
	Size       int64  `json:"size"`
	Unread     bool   `json:"unread"`
	Files      bool   `json:"files"`
	Importance int    `json:"importance"` // 0 low, 1 normal, 2 high
}

// Listing says how to show a folder.
type Listing struct {
	Sort   string `json:"sort"` // "date", "subject", "from", "to", "cc" or "size"
	Up     bool   `json:"up"`   // smallest or oldest first
	Filter string `json:"filter"`
}

// List is part of a folder's items.
type List struct {
	Total int   `json:"total"` // items that match
	All   int   `json:"all"`   // items in the folder
	Rows  []Row `json:"rows"`
}

// Items lists part of a folder, sorted and filtered.
func (s *Service) Items(source int64, folder uint32, how Listing, from, count int) (List, error) {
	f, _, done, err := s.library.browse(source)
	if err != nil {
		return List{}, err
	}
	defer done()
	f.mu.Lock()
	defer f.mu.Unlock()
	id := pst.NID(folder)
	if f.rows == nil || f.listed != id {
		rows, err := f.f.List(id)
		if err != nil {
			return List{}, plain(err)
		}
		f.rows, f.listed, f.shown = append([]pst.Row{}, rows...), id, nil
	}
	if f.shown == nil || f.how != how {
		f.shown, f.how = arrange(f.rows, how), how
	}
	out := List{Total: len(f.shown), All: len(f.rows), Rows: []Row{}}
	from = min(max(0, from), len(f.shown))
	for _, i := range f.shown[from:min(len(f.shown), from+min(max(0, count), 1000))] {
		r := f.rows[i]
		row := Row{ID: uint32(r.ID), Kind: mail.Kind(r.Class), Subject: r.Subject, From: r.From, To: r.To, Cc: r.Cc, Size: r.Size, Unread: r.Unread, Files: r.Files, Importance: r.Importance}
		if !r.Date.IsZero() {
			row.Date = r.Date.Unix()
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

// arrange returns the places of matching rows in the order to show them.
func arrange(rows []pst.Row, how Listing) []int32 {
	words := strings.Fields(strings.ToLower(how.Filter))
	out := make([]int32, 0, len(rows))
next:
	for i, r := range rows {
		if len(words) > 0 {
			text := strings.ToLower(r.Subject + "\n" + r.From + "\n" + r.To + "\n" + r.Cc)
			for _, w := range words {
				if !strings.Contains(text, w) {
					continue next
				}
			}
		}
		out = append(out, int32(i))
	}
	var by func(a, b *pst.Row) int
	text := func(get func(*pst.Row) string) func(a, b *pst.Row) int {
		keys := make(map[pst.NID]string, len(out))
		for _, i := range out {
			keys[rows[i].ID] = strings.ToLower(get(&rows[i]))
		}
		return func(a, b *pst.Row) int { return strings.Compare(keys[a.ID], keys[b.ID]) }
	}
	switch how.Sort {
	case "subject":
		by = text(func(r *pst.Row) string { return r.Subject })
	case "from":
		by = text(func(r *pst.Row) string { return r.From })
	case "to":
		by = text(func(r *pst.Row) string { return r.To })
	case "cc":
		by = text(func(r *pst.Row) string { return r.Cc })
	case "size":
		by = func(a, b *pst.Row) int { return cmp.Compare(a.Size, b.Size) }
	default:
		by = func(a, b *pst.Row) int { return a.Date.Compare(b.Date) }
	}
	slices.SortFunc(out, func(i, j int32) int {
		a, b := &rows[i], &rows[j]
		n := cmp.Or(by(a, b), a.Date.Compare(b.Date), cmp.Compare(a.ID, b.ID))
		if !how.Up {
			n = -n
		}
		return n
	})
	return out
}

// FolderInfo lists everything stored with a folder.
func (s *Service) FolderInfo(source int64, folder uint32) ([]mail.Property, error) {
	f, src, done, err := s.library.browse(source)
	if err != nil {
		return nil, err
	}
	defer done()
	list, err := f.f.FolderProperties(pst.NID(folder))
	if err != nil {
		return nil, plain(err)
	}
	add := func(name, value, about string) mail.Property {
		return mail.Property{Name: name, Group: "General", Value: value, About: about}
	}
	out := []mail.Property{}
	for _, x := range f.tree() {
		if x.ID == pst.NID(folder) {
			out = append(out, add("Path", x.Path, "Where the folder is in the file."), add("File", src.Path, "The Outlook data file this folder is in."),
				add("File format", f.f.Format(), "Unicode files were made by Outlook 2003 or later, ANSI files by earlier versions."))
		}
	}
	for _, p := range list {
		out = append(out, mail.Property(p))
	}
	return out, nil
}

// general describes an open email in a few words, before its stored properties.
func general(e *openEmail) []mail.Property {
	var out []mail.Property
	add := func(name, value, about string) {
		if value != "" {
			out = append(out, mail.Property{Name: name, Group: "General", Value: value, About: about})
		}
	}
	yes := func(on bool) string {
		if on {
			return "Yes"
		}
		return "No"
	}
	m := e.m
	add("Kind", map[string]string{"email": "Email", "contact": "Contact", "event": "Calendar item", "task": "Task", "note": "Note"}[m.Kind], "What this item is.")
	if !m.Date.IsZero() {
		add("Date", m.Date.Local().Format("Monday 2 January 2006, 15:04:05"), "The date of the item, in the time zone of this PC.")
	}
	body := "Plain text"
	if m.RichText() != nil {
		body = "Rich text"
	} else if m.HTML != "" {
		body = "HTML"
	}
	add("Text format", body, "How the text was written.")
	add("Attachments", fmt.Sprint(len(m.Files())), "Files attached to the item, with hidden ones.")
	if e.file != nil {
		add("Read", yes(!m.Unread), "Whether the item was opened in Outlook.")
	}
	if m.Security != nil {
		add("Signed", yes(m.Security.Signed), "A signature shows who sent the email and that it was not changed.")
		add("Signed by", m.Security.Signer, "The name in the certificate of the signature.")
		add("Encrypted", yes(m.Security.Encrypted), "Only people with the right certificate can read an encrypted email.")
	}
	if e.attached {
		add("Attached to", first(e.outer, "An email without a subject"), "This email is an attachment of another one.")
	}
	add("Folder", e.folder, "The folder the item is in.")
	add("File", e.path, "The file the item is in.")
	return out
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// exportJob is the export that is running. There is one at a time.
type exportJob struct {
	mu     sync.Mutex
	wg     sync.WaitGroup
	cancel context.CancelFunc
	state  ExportState
}

// ExportState tells how an export is going. The "export" event sends it.
type ExportState struct {
	Running  bool     `json:"running"`
	Name     string   `json:"name"` // the folder or file being exported
	Done     int      `json:"done"`
	Total    int      `json:"total"`
	Saved    int      `json:"saved"`
	Path     string   `json:"path"`
	Problems []string `json:"problems"`
	Failed   int      `json:"failed"`
	Error    string   `json:"error"` // why it stopped early
}

func (s *Service) exportOptions() export.Options {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings.Export
}

// ExportStatus returns how the export is going, or how the last one went.
func (s *Service) ExportStatus() ExportState {
	s.export.mu.Lock()
	defer s.export.mu.Unlock()
	return s.export.state
}

// CancelExport stops the export after the email being saved now.
func (s *Service) CancelExport() {
	s.export.mu.Lock()
	defer s.export.mu.Unlock()
	if s.export.cancel != nil {
		s.export.cancel()
	}
}

// Export asks for a place and starts to save the items of a folder, or of the whole file when
// folder is 0. It returns false when the user cancels.
func (s *Service) Export(source int64, folder uint32, options export.Options) (bool, error) {
	options = options.Valid()
	if err := s.change(func(set *Settings) { set.Export = options }); err != nil {
		return false, err
	}
	dir, err := s.desktop.PickFolder("Choose a folder for the export")
	if err != nil || dir == "" {
		return false, err
	}
	f, src, done, err := s.library.browse(source)
	if err != nil {
		return false, err
	}
	name := src.Name
	if folder != 0 {
		if name = f.path(pst.NID(folder)); name == "" {
			name = "Hidden folder"
		}
	}
	job := &s.export
	job.mu.Lock()
	defer job.mu.Unlock()
	if job.state.Running {
		done()
		return false, errors.New("Another export is running. Wait until it is done, or stop it.")
	}
	ctx, cancel := context.WithCancel(context.Background())
	job.cancel = cancel
	job.state = ExportState{Running: true, Name: name, Path: dir, Problems: []string{}}
	s.desktop.Emit("export", job.state)
	job.wg.Go(func() {
		defer done()
		defer cancel()
		last := time.Now()
		r, err := export.Folder(ctx, f.f, pst.NID(folder), dir, options, func(done, total int) {
			if time.Since(last) < 200*time.Millisecond {
				return
			}
			last = time.Now()
			job.mu.Lock()
			job.state.Done, job.state.Total = done, total
			state := job.state
			job.mu.Unlock()
			s.desktop.Emit("export", state)
		})
		job.mu.Lock()
		job.state.Running = false
		job.state.Saved, job.state.Path, job.state.Problems, job.state.Failed = r.Saved, r.Path, r.Problems, r.Failed
		if errors.Is(err, context.Canceled) {
			job.state.Error = "The export was stopped."
		} else if err != nil {
			job.state.Error = sentence(err)
			var broken *pst.ReadError
			if errors.As(err, &broken) {
				job.state.Error = plain(err).Error()
			}
		}
		state := job.state
		job.mu.Unlock()
		s.desktop.Emit("export", state)
	})
	return true, nil
}

// tempFiles holds copies of attachments that were opened in other apps.
type tempFiles struct {
	mu  sync.Mutex
	dir string
	n   int
}

const tempName = "openpst-open-"

// folder returns a new folder for one copy, so its name can stay the same.
func (t *tempFiles) folder() (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.dir == "" {
		dir, err := os.MkdirTemp("", tempName+"*")
		if err != nil {
			return "", err
		}
		t.dir = dir
	}
	t.n++
	dir := filepath.Join(t.dir, fmt.Sprint(t.n))
	return dir, os.Mkdir(dir, 0o700)
}

func (t *tempFiles) remove() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.dir != "" {
		removeTemp(t.dir)
		t.dir = ""
	}
}

func removeTemp(dir string) {
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			_ = os.Chmod(path, 0o600) // Windows doesn't delete read-only files
		}
		return nil
	})
	_ = os.RemoveAll(dir) // a file that is still open stays until the next start
}

// removeOldTemp removes copies that were still open when the app closed.
func removeOldTemp() {
	list, _ := filepath.Glob(filepath.Join(os.TempDir(), tempName+"*"))
	for _, dir := range list {
		if info, err := os.Lstat(dir); err == nil && info.IsDir() && time.Since(info.ModTime()) > 24*time.Hour {
			removeTemp(dir)
		}
	}
}
