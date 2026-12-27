// Package export saves many items of an Outlook data file at once. The app and the command-line
// tool share it.
package export

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/vanam-san/openpst/internal/disk"
	"github.com/vanam-san/openpst/internal/drive"
	"github.com/vanam-san/openpst/internal/mail"
	"github.com/vanam-san/openpst/internal/pst"
	"github.com/vanam-san/openpst/internal/smime"
)

// What to export.
const (
	Emails      = "emails"
	Attachments = "attachments"
	Properties  = "properties"
)

// Formats an email can be saved in.
const (
	HTML     = "html"     // one web page that needs no other files
	EML      = "eml"      // the internet standard, for other mail apps
	MSG      = "msg"      // for Outlook
	Text     = "txt"      // plain text, with the sender, recipients and date
	Original = "original" // the message text exactly as it was stored: HTML, RTF or plain text
)

// Options are the choices for an export.
type Options struct {
	What       string `json:"what"`
	Format     string `json:"format"`
	Name       string `json:"name"`       // pattern for file names, see Fields
	Subfolders bool   `json:"subfolders"` // also the folders inside
	Keep       bool   `json:"keep"`       // make the same folders on disk; otherwise everything goes together
	Files      bool   `json:"files"`      // save attachments as files beside each email
	Hidden     bool   `json:"hidden"`     // also attachments Outlook does not list
	Headers    bool   `json:"headers"`    // HTML: include the internet headers
	Properties bool   `json:"properties"` // HTML: include all properties
	Embed      bool   `json:"embed"`      // HTML: put attachments into the page
}

// Fields are what a name pattern can contain.
var Fields = []string{"{date}", "{time}", "{subject}", "{from}", "{to}", "{folder}", "{number}"}

// DefaultName is the pattern for new users.
const DefaultName = "{date} {time} {subject}"

// Default returns the choices for new users.
func Default() Options {
	return Options{What: Emails, Format: HTML, Name: DefaultName, Subfolders: true, Keep: true}
}

// Valid replaces choices that don't exist.
func (o Options) Valid() Options {
	if o.What != Attachments && o.What != Properties {
		o.What = Emails
	}
	if o.Format != EML && o.Format != MSG && o.Format != Text && o.Format != Original {
		o.Format = HTML
	}
	if strings.TrimSpace(o.Name) == "" {
		o.Name = DefaultName
	}
	return o
}

// Result tells what was saved.
type Result struct {
	Path     string   `json:"path"`
	Saved    int      `json:"saved"`    // files
	Problems []string `json:"problems"` // the first ones, in words for the user
	Failed   int      `json:"failed"`   // how many problems there were
}

const maxProblems = 100

func (r *Result) problem(name string, err error) {
	if r.Failed++; r.Failed <= maxProblems {
		if name == "" {
			name = "An item without a subject"
		}
		r.Problems = append(r.Problems, name+": "+err.Error())
	}
}

var errFull = errors.New("There isn't enough free space in this folder.")

// Folder exports a folder of a file into dir, or the whole file when folder is 0. A result comes
// with every error, because some files may have been saved.
func Folder(ctx context.Context, f *pst.File, folder pst.NID, dir string, o Options, progress func(done, total int)) (Result, error) {
	o = o.Valid()
	out := Result{Path: dir, Problems: []string{}}
	refs, folders, err := choose(f, folder, o.Subfolders)
	if err != nil {
		return out, err
	}
	x := &exporter{o: o, dir: dir, out: &out, dirs: map[string]string{}}
	if o.What == Properties {
		path, err := x.saver.New(dir, "Properties.csv", func(w *os.File) error { return x.properties(ctx, w, f, refs, folders, progress) })
		if err == nil {
			out.Path, out.Saved = path, 1
		}
		return out, err
	}
	for i, ref := range refs {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		progress(i, len(refs))
		m, err := read(f, ref)
		if err != nil {
			var broken *pst.ReadError
			if errors.As(err, &broken) {
				return out, err
			}
			out.problem("An item in "+folders[ref.Folder], err)
			continue
		}
		if m == nil {
			continue
		}
		if err := x.item(m, folders[ref.Folder], i+1); err != nil {
			if drive.Free(dir) < 16<<20 {
				return out, errFull
			}
			out.problem(m.Subject, err)
		}
	}
	progress(len(refs), len(refs))
	return out, nil
}

func read(f *pst.File, ref pst.MessageRef) (*mail.Message, error) {
	raw, err := f.Find(ref.ID)
	if err != nil {
		return nil, err
	}
	if mail.Kind(raw.Class) == "" {
		return nil, nil // settings
	}
	return smime.Open(mail.FromPST(raw), true), nil
}

// choose lists the items to export and the names of their folders.
func choose(f *pst.File, folder pst.NID, inside bool) ([]pst.MessageRef, map[pst.NID]string, error) {
	names := map[pst.NID]string{}
	list := f.Folders()
	parent := map[pst.NID]pst.NID{}
	for _, x := range list {
		names[x.ID], parent[x.ID] = x.Path, x.Parent
	}
	if folder != 0 && !inside {
		rows, err := f.List(folder)
		if err != nil {
			return nil, nil, err
		}
		refs := make([]pst.MessageRef, 0, len(rows))
		for _, r := range rows {
			refs = append(refs, pst.MessageRef{ID: r.ID, Folder: folder})
		}
		return refs, names, nil
	}
	var refs []pst.MessageRef
	c := f.Contents()
	for _, x := range c.Folders {
		if _, ok := names[x.ID]; !ok {
			names[x.ID], parent[x.ID] = x.Path, x.Parent
		}
	}
	for _, r := range c.Messages {
		if folder != 0 {
			at := r.Folder
			for range 100 {
				if at == folder || at == parent[at] {
					break
				}
				at = parent[at]
			}
			if at != folder {
				continue
			}
		}
		if names[r.Folder] == "" {
			names[r.Folder] = "Recovered items"
		}
		refs = append(refs, r)
	}
	return refs, names, nil
}

type exporter struct {
	o     Options
	dir   string
	out   *Result
	saver disk.Saver
	dirs  map[string]string // folder in the file to folder on disk
}

// place returns the folder on disk for a folder of the file, making it if needed.
func (x *exporter) place(folder string) (string, error) {
	if !x.o.Keep || folder == "" {
		return x.dir, nil
	}
	if dir, ok := x.dirs[folder]; ok {
		return dir, nil
	}
	dir := x.dir
	for _, part := range strings.Split(folder, "/") {
		if part = shorten(mail.CleanName(part), 80); part == "" {
			part = "_"
		}
		dir = filepath.Join(dir, part)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	x.dirs[folder] = dir
	return dir, nil
}

func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return strings.TrimRight(string(r[:n]), ". ")
	}
	return s
}

// Name fills in a name pattern. The result is safe to use as a file name, without an ending.
func Name(pattern string, m *mail.Message, folder string, number int) string {
	date, clock := "No date", ""
	if !m.Date.IsZero() {
		date, clock = m.Date.Local().Format("2006-01-02"), m.Date.Local().Format("15.04.05")
	}
	to := ""
	if len(m.To) > 0 {
		to = m.To[0].Name
		if to == "" {
			to = m.To[0].Email
		}
	}
	from := m.From.Name
	if from == "" {
		from = m.From.Email
	}
	subject := m.Subject
	if strings.TrimSpace(subject) == "" {
		subject = "No subject"
	}
	if i := strings.LastIndex(folder, "/"); i >= 0 {
		folder = folder[i+1:]
	}
	name := strings.NewReplacer("{date}", date, "{time}", clock, "{subject}", shorten(subject, 100), "{from}", shorten(from, 60), "{to}", shorten(to, 60),
		"{folder}", shorten(folder, 60), "{number}", fmt.Sprintf("%06d", number)).Replace(pattern)
	name = strings.NewReplacer("/", "_", `\`, "_", "\t", " ", "\r", " ", "\n", " ").Replace(name)
	if name = shorten(mail.CleanName(strings.Join(strings.Fields(name), " ")), 120); name == "" {
		name = "Email " + strconv.Itoa(number)
	}
	return name
}

func (x *exporter) item(m *mail.Message, folder string, number int) error {
	dir, err := x.place(folder)
	if err != nil {
		return err
	}
	if x.o.What == Attachments {
		x.files(m, dir)
		return nil
	}
	name := Name(x.o.Name, m, folder, number)
	path, err := x.saver.New(dir, name+Ending(m, x.o.Format), func(f *os.File) error { return Write(f, m, x.o) })
	var partial *mail.PartialError
	if errors.As(err, &partial) {
		x.out.problem(m.Subject, err)
	} else if err != nil {
		return err
	}
	x.out.Saved++
	if len(m.Problems) > 0 {
		x.out.problem(m.Subject, errors.New("part of this email is damaged and was left out"))
	}
	finish(path, m, x.o.Format)
	if x.o.Files && x.wanted(m) > 0 {
		inside, err := x.saver.Folder(dir, name+" files")
		if err != nil {
			return err
		}
		x.files(m, inside)
	}
	return nil
}

func finish(path string, m *mail.Message, format string) {
	if format != HTML {
		disk.MarkDownloaded(path)
	}
	disk.Date(path, m.Date)
}

func (x *exporter) wanted(m *mail.Message) (n int) {
	for _, a := range m.Files() {
		if !a.Hidden || x.o.Hidden {
			n++
		}
	}
	return n
}

func (x *exporter) files(m *mail.Message, dir string) {
	for _, a := range m.Files() {
		if a.Hidden && !x.o.Hidden {
			continue
		}
		var damaged error
		path, err := x.saver.New(dir, a.Name, func(f *os.File) error {
			var bad error
			damaged, bad = SaveFile(a, f)
			return bad
		})
		if err != nil || damaged != nil {
			x.out.problem(a.Name, errors.Join(err, damaged))
		}
		if err == nil {
			x.out.Saved++
			disk.MarkDownloaded(path)
			disk.Date(path, a.Modified)
		}
	}
}

// SaveFile writes an attachment. When all of it could be read but some may be wrong, the file is
// kept and damaged says so.
func SaveFile(a *mail.Attachment, f *os.File) (damaged, err error) {
	err = a.Save(f)
	var partial *mail.PartialError
	if errors.As(err, &partial) {
		return err, nil
	}
	if errors.Is(err, pst.ErrDamaged) {
		if info, e := f.Stat(); e == nil && info.Size() == a.Size {
			return errors.New(a.Name + " is damaged. All of it was saved, but some of it may be wrong."), nil
		}
	}
	return nil, err
}

// Ending returns the file name ending for an email in a format.
func Ending(m *mail.Message, format string) string {
	if format != Original {
		return "." + format
	}
	switch {
	case m.RichText() != nil:
		return ".rtf"
	case m.HTML != "":
		return ".html"
	}
	return ".txt"
}

// Write writes one email in the chosen format. The error is a *mail.PartialError when only some
// attachments could not be read.
func Write(w io.Writer, m *mail.Message, o Options) error {
	switch o.Format {
	case EML:
		return m.WriteEML(w)
	case MSG:
		return m.WriteMSG(w)
	case Text:
		return m.WriteText(w)
	case Original:
		b := m.RichText()
		if b == nil {
			text := m.HTML
			if text == "" {
				text = m.DetailText() + m.Text
			}
			b = []byte("\uFEFF" + text) // the mark says the text is UTF-8
		}
		_, err := w.Write(b)
		return err
	}
	return m.WritePage(w, mail.PageOptions{Headers: o.Headers, Properties: o.Properties, Embed: o.Embed, Hidden: o.Hidden})
}

func (x *exporter) properties(ctx context.Context, out io.Writer, f *pst.File, refs []pst.MessageRef, folders map[pst.NID]string, progress func(done, total int)) error {
	if _, err := io.WriteString(out, "\uFEFF"); err != nil { // so that Excel reads it as UTF-8
		return err
	}
	w := csv.NewWriter(out)
	w.UseCRLF = true
	if err := w.Write([]string{"Folder", "Item", "Subject", "Tag", "Name", "Group", "Value", "Description"}); err != nil {
		return err
	}
	for i, ref := range refs {
		if err := ctx.Err(); err != nil {
			return err
		}
		progress(i, len(refs))
		raw, err := f.Find(ref.ID)
		if err != nil {
			var broken *pst.ReadError
			if errors.As(err, &broken) {
				return err
			}
			x.out.problem("An item in "+folders[ref.Folder], err)
			continue
		}
		m := mail.FromPST(raw)
		if err := mail.WriteProperties(w, []string{folders[ref.Folder], fmt.Sprintf("%x", uint32(ref.ID)), m.Subject}, m.AllProperties()); err != nil {
			return err
		}
	}
	progress(len(refs), len(refs))
	w.Flush()
	return w.Error()
}
