package app

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vanam-san/openpst/internal/disk"
	"github.com/vanam-san/openpst/internal/export"
	"github.com/vanam-san/openpst/internal/ingest"
	"github.com/vanam-san/openpst/internal/mail"
	"github.com/vanam-san/openpst/internal/office"
	"github.com/vanam-san/openpst/internal/pst"
)

// Email is an email ready to show.
type Email struct {
	Key         string          `json:"key"`   // used to ask for its attachments
	Kind        string          `json:"kind"`  // "email", "contact", "event", "task" or "note"
	Outer       string          `json:"outer"` // subject of the email this one is attached to
	Attached    bool            `json:"attached"`
	Unread      bool            `json:"unread"`
	Details     []mail.Field    `json:"details"` // what a contact, event or task holds besides its text
	People      []mail.Person   `json:"people"`
	Security    *mail.Security  `json:"security"` // null for an ordinary email
	Subject     string          `json:"subject"`
	From        mail.Address    `json:"from"`
	To          []mail.Address  `json:"to"`
	Cc          []mail.Address  `json:"cc"`
	Bcc         []mail.Address  `json:"bcc"`
	Date        int64           `json:"date"` // Unix seconds, 0 when unknown
	HTML        string          `json:"html"` // cleaned; empty for a text email
	Text        string          `json:"text"`
	Blocked     int             `json:"blocked"`
	Headers     string          `json:"headers"`
	Properties  []mail.Property `json:"properties"`
	Attachments []Attachment    `json:"attachments"`
	Problems    []string        `json:"problems"`
	Notices     []string        `json:"notices"` // what may be misleading about the sender
	Path        string          `json:"path"`
	File        string          `json:"file"`
	Folder      string          `json:"folder"`
}

// Attachment is one attached file.
type Attachment struct {
	Index   int    `json:"index"`
	Name    string `json:"name"`
	Type    string `json:"type"` // the file name's ending, such as "PDF"
	Size    int64  `json:"size"`
	Preview string `json:"preview"` // "pdf", "image", "text", "sheet", "document", "email" or ""
	Hidden  bool   `json:"hidden"`  // Outlook does not list it
	Link    string `json:"link"`    // where the file is, when the email holds only a link to it

	Properties []mail.Property `json:"properties"`
}

// Open returns an indexed email.
func (s *Service) Open(id int64) (Email, error) { return s.view(strconv.FormatInt(id, 10)) }

// OpenFile returns a MSG or EML file without adding it to the index.
func (s *Service) OpenFile(path string) (Email, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return Email{}, err
	}
	return s.view("file:" + path)
}

// OpenAttached returns an email that is attached to another one.
func (s *Service) OpenAttached(key string, i int) (Email, error) {
	return s.view(key + inside + strconv.Itoa(i))
}

// OpenItem returns an item of an added file.
func (s *Service) OpenItem(source int64, id uint32) (Email, error) {
	return s.view(fmt.Sprintf("pst:%d:%x", source, id))
}

func (s *Service) view(key string) (Email, error) {
	s.library.refresh(key)
	e, done, err := s.library.get(key)
	if err != nil {
		return Email{}, err
	}
	defer done()
	body := e.m.SafeHTML()
	out := Email{
		Key: e.key, Subject: e.m.Subject, From: e.m.From, To: list(e.m.To), Cc: list(e.m.Cc), Bcc: list(e.m.Bcc),
		HTML: body.HTML, Blocked: body.Blocked, Headers: e.m.Headers, Properties: append(general(e), e.props...), Attachments: attachments(e.m),
		Problems: list(e.m.Problems), Notices: list(e.m.Notices), Path: e.path, File: e.name, Folder: e.folder, Kind: e.m.Kind, Outer: e.outer, Attached: e.attached,
		Unread: e.m.Unread, Details: list(e.m.Details), People: list(e.m.People), Security: e.m.Security,
	}
	if body.Failed {
		out.Problems = append(out.Problems, "The formatted text could not be read, so the plain text is shown.")
	}
	if !e.m.Date.IsZero() {
		out.Date = e.m.Date.Unix()
	}
	if out.HTML == "" {
		out.Text = e.m.PlainText()
	}
	return out, nil
}

// list makes sure the screens get an empty list and never null.
func list[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}

func attachments(m *mail.Message) []Attachment {
	out := []Attachment{}
	for i, a := range m.Attachments {
		if !a.Inline {
			kind := strings.ToUpper(strings.TrimPrefix(filepath.Ext(a.Name), "."))
			if kind == "" || len(kind) > 5 {
				kind = "FILE"
			}
			out = append(out, Attachment{
				Index: i, Name: a.Name, Type: kind, Size: a.Size, Preview: previewKind(a), Hidden: a.Hidden, Link: a.Link, Properties: list(a.Properties),
			})
		}
	}
	return out
}

// isEmail reports whether an attached file is an email or holds one. Outlook puts a whole email in
// winmail.dat when it sends one to other apps.
func isEmail(a *mail.Attachment) bool {
	switch strings.ToLower(a.MIME) {
	case "message/rfc822", "application/vnd.ms-outlook", "application/ms-tnef", "application/vnd.ms-tnef":
		return true
	}
	return strings.EqualFold(a.Name, "winmail.dat")
}

func previewKind(a *mail.Attachment) string {
	if a.Link != "" {
		return ""
	}
	if a.Message != nil || isEmail(a) {
		return "email"
	}
	switch ext := strings.ToLower(filepath.Ext(a.Name)); ext {
	case ".pdf":
		return "pdf"
	case ".xlsx", ".xlsm":
		return "sheet"
	case ".docx", ".docm":
		return "document"
	case ".eml", ".msg":
		return "email"
	case ".txt", ".csv", ".tsv", ".log", ".json", ".xml", ".md", ".ics", ".vcf", ".ini", ".yaml", ".yml", ".html", ".htm", ".css", ".sql", ".rtf":
		return "text"
	}
	if mail.PictureType(a.Name, a.MIME) != "" {
		return "image"
	}
	if a.MIME == "application/pdf" {
		return "pdf"
	}
	if a.MIME == "text/plain" {
		return "text"
	}
	return ""
}

// Preview is an attachment's contents in a form that is safe to show.
type Preview struct {
	Kind   string         `json:"kind"`
	URL    string         `json:"url"`    // for "pdf" and "image"
	Text   string         `json:"text"`   // for "text"
	Sheets []office.Sheet `json:"sheets"` // for "sheet"
	Blocks []office.Block `json:"blocks"` // for "document"
	Email  *Email         `json:"email"`  // for "email"
	More   bool           `json:"more"`   // the end was left out
	Reason string         `json:"reason"` // why there is no preview
}

const (
	maxText    = 2 << 20
	maxOffice  = 100 << 20
	maxPicture = 200 << 20
)

func (s *Service) attachment(key string, i int) (*openEmail, *mail.Attachment, func(), error) {
	e, done, err := s.library.get(key)
	if err != nil {
		return nil, nil, nil, err
	}
	if i < 0 || i >= len(e.m.Attachments) {
		done()
		return nil, nil, nil, errors.New("This attachment no longer exists.")
	}
	return e, e.m.Attachments[i], done, nil
}

// Preview reads an attachment for showing it.
func (s *Service) Preview(key string, i int) (Preview, error) {
	_, a, done, err := s.attachment(key, i)
	if err != nil {
		return Preview{}, err
	}
	defer done()
	p := Preview{Kind: previewKind(a), Sheets: []office.Sheet{}, Blocks: []office.Block{}}
	none := func(reason string) (Preview, error) {
		return Preview{Reason: reason, Sheets: p.Sheets, Blocks: p.Blocks}, nil
	}
	switch p.Kind {
	case "":
		if a.Link != "" {
			return none("This file is not in the email. The email only has a link to it: " + a.Link)
		}
		return none("OpenPST can't preview this type of file. Save it to open it in its own app.")
	case "pdf", "image":
		p.URL = "/attachment?" + url.Values{"key": {key}, "i": {strconv.Itoa(i)}}.Encode()
		return p, nil
	case "email":
		view, err := s.OpenAttached(key, i)
		if err != nil {
			return none(err.Error())
		}
		p.Email = &view
		return p, nil
	}
	b, err := a.Bytes(maxOffice)
	if err != nil {
		return none("This attachment can't be previewed: " + err.Error() + ".")
	}
	switch p.Kind {
	case "text":
		if len(b) > maxText {
			b, p.More = wholeLetters(b[:maxText]), true
		}
		p.Text = decodeFile(b)
	case "sheet":
		if p.Sheets, err = office.Workbook(b); err != nil {
			return none("This workbook is damaged, protected by a password, or in a format OpenPST can't read.")
		}
	case "document":
		if p.Blocks, p.More, err = office.Document(b); err != nil {
			return none("This document is damaged, protected by a password, or in a format OpenPST can't read.")
		}
	}
	return p, nil
}

// wholeLetters leaves out a letter of several bytes that was cut off at the end.
func wholeLetters(b []byte) []byte {
	for i := len(b) - 1; i >= max(0, len(b)-utf8.UTFMax); i-- {
		if utf8.RuneStart(b[i]) {
			if !utf8.FullRune(b[i:]) {
				return b[:i]
			}
			break
		}
	}
	return b
}

func decodeFile(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		return pst.Decode(b[2:], 1200)
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		b = b[3:]
	}
	return pst.Decode(b, 0)
}

// ServeHTTP gives the preview screen the contents of PDF files and pictures.
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	i, err := strconv.Atoi(r.URL.Query().Get("i"))
	if err != nil {
		http.Error(w, "bad attachment", http.StatusBadRequest)
		return
	}
	_, a, done, err := s.attachment(r.URL.Query().Get("key"), i)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	defer done()
	// The type comes from the app, not from the email, so an attachment can never load as a page.
	kind := ""
	switch previewKind(a) {
	case "pdf":
		kind = "application/pdf"
	case "image":
		kind = mail.PictureType(a.Name, a.MIME)
	default:
		http.Error(w, "no preview", http.StatusUnsupportedMediaType)
		return
	}
	b, err := a.Bytes(maxPicture)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", kind)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", strconv.Itoa(len(b)))
	_, _ = w.Write(b)
}

// Saved tells where something was saved. Path is empty when the user cancelled.
type Saved struct {
	Path    string `json:"path"`
	Count   int    `json:"count"`
	Problem string `json:"problem"` // set when the file was saved but part of it is damaged
}

func writeAttachment(a *mail.Attachment, problem *string) func(*os.File) error {
	return func(f *os.File) error {
		damaged, err := export.SaveFile(a, f)
		if damaged != nil {
			*problem = sentence(damaged)
		}
		return err
	}
}

func sentence(err error) string {
	s := err.Error()
	if s == "" {
		return s
	}
	s = strings.ToUpper(s[:1]) + s[1:]
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

// SaveAttachment asks where to save one attachment.
func (s *Service) SaveAttachment(key string, i int) (Saved, error) {
	_, a, done, err := s.attachment(key, i)
	if err != nil {
		return Saved{}, err
	}
	defer done()
	path, err := s.desktop.PickSave("Save attachment", a.Name)
	if err != nil || path == "" {
		return Saved{}, err
	}
	if err := s.writable(path); err != nil {
		return Saved{}, err
	}
	out := Saved{Path: path, Count: 1}
	if err := disk.Replace(path, writeAttachment(a, &out.Problem)); err != nil {
		return Saved{}, fmt.Errorf("%s could not be saved: %w", a.Name, err)
	}
	disk.MarkDownloaded(path)
	disk.Date(path, a.Modified)
	return out, nil
}

// OpenAttachment opens a copy of an attachment in its own app, or lets the user choose the app.
// Files that could run a program are refused.
func (s *Service) OpenAttachment(key string, i int, choose bool) error {
	_, a, done, err := s.attachment(key, i)
	if err != nil {
		return err
	}
	defer done()
	if disk.Program(a.Name) {
		return errors.New("This kind of file can run programs, so OpenPST doesn't open it. Save it if you are sure it is safe.")
	}
	dir, err := s.temp.folder()
	if err != nil {
		return err
	}
	problem := ""
	var saver disk.Saver
	path, err := saver.New(dir, a.Name, writeAttachment(a, &problem))
	if err != nil {
		return fmt.Errorf("%s could not be opened: %w", a.Name, err)
	}
	disk.MarkDownloaded(path)
	_ = os.Chmod(path, 0o400) // changes to a copy would be lost
	return s.desktop.OpenFile(path, choose)
}

// SaveAll asks for a folder and saves every listed attachment in it. Attachments that Outlook
// hides are saved only when asked for.
func (s *Service) SaveAll(key string, hidden bool) (Saved, error) {
	e, done, err := s.library.get(key)
	if err != nil {
		return Saved{}, err
	}
	defer done()
	dir, err := s.desktop.PickFolder("Choose a folder for the attachments")
	if err != nil || dir == "" {
		return Saved{}, err
	}
	out := Saved{Path: dir}
	var problems []string
	var saver disk.Saver
	for _, a := range e.m.Files() {
		if a.Hidden && !hidden {
			continue
		}
		problem := ""
		path, err := saver.New(dir, a.Name, writeAttachment(a, &problem))
		if err != nil {
			problem = fmt.Sprintf("%s could not be saved: %v", a.Name, err)
		} else {
			disk.MarkDownloaded(path)
			disk.Date(path, a.Modified)
			out.Count++
		}
		if problem != "" {
			problems = append(problems, problem)
		}
	}
	out.Problem = strings.Join(problems, " ")
	return out, nil
}

// ExportEmail saves one email as "eml", "msg", "html", "pdf", "txt" or "original".
func (s *Service) ExportEmail(key, format string) (Saved, error) {
	e, done, err := s.library.get(key)
	if err != nil {
		return Saved{}, err
	}
	defer done()
	ext := "." + format
	switch format {
	case "pdf":
	case export.HTML, export.EML, export.MSG, export.Text, export.Original:
		ext = export.Ending(e.m, format)
	default:
		return Saved{}, errors.New("This format does not exist.")
	}
	name := mail.CleanName(strings.NewReplacer("/", "_", `\`, "_").Replace(e.m.Subject))
	if name == "" {
		name = "Email"
	}
	path, err := s.desktop.PickSave("Save email as", name+ext)
	if err != nil || path == "" {
		return Saved{}, err
	}
	if !strings.EqualFold(filepath.Ext(path), ext) {
		path += ext
		if _, err := os.Lstat(path); err == nil {
			return Saved{}, errTaken // Windows only asked about the name without the ending
		}
	}
	if err := s.writable(path); err != nil {
		return Saved{}, err
	}
	out := Saved{Path: path, Count: 1}
	if format == "pdf" {
		page, err := s.PrintPage(key)
		if err == nil {
			err = printPDF(page, path)
		}
		if err != nil {
			return Saved{}, fmt.Errorf("The email could not be saved: %w", err)
		}
		return out, nil
	}
	options := s.exportOptions()
	options.Format = format
	err = disk.Replace(path, func(f *os.File) error {
		err := export.Write(f, e.m, options)
		var partial *mail.PartialError
		if errors.As(err, &partial) {
			out.Problem = sentence(err)
			return nil
		}
		return err
	})
	if err != nil {
		return Saved{}, fmt.Errorf("The email could not be saved: %w", err)
	}
	if format == export.Original {
		disk.MarkDownloaded(path)
	}
	return out, nil
}

// PrintPage returns an email as a web page for the printer.
func (s *Service) PrintPage(key string) (string, error) {
	e, done, err := s.library.get(key)
	if err != nil {
		return "", err
	}
	defer done()
	var b strings.Builder
	if err := e.m.WritePage(&b, mail.PageOptions{}); err != nil {
		return "", err
	}
	return b.String(), nil
}

// ExportProperties saves everything stored with an email as a table (CSV).
func (s *Service) ExportProperties(key string) (Saved, error) {
	e, done, err := s.library.get(key)
	if err != nil {
		return Saved{}, err
	}
	defer done()
	return s.SaveTable("Properties", e.m.AllProperties())
}

// SaveTable saves a list of properties as a table (CSV).
func (s *Service) SaveTable(name string, rows []mail.Property) (Saved, error) {
	if name = mail.CleanName(name); name == "" {
		name = "Properties"
	}
	path, err := s.desktop.PickSave("Export properties", name+".csv")
	if err != nil || path == "" {
		return Saved{}, err
	}
	if err := s.writable(path); err != nil {
		return Saved{}, err
	}
	err = disk.Replace(path, func(f *os.File) error {
		if _, err := f.WriteString("\uFEFF"); err != nil {
			return err
		}
		w := csv.NewWriter(f)
		w.UseCRLF = true
		if err := w.Write([]string{"Tag", "Name", "Group", "Value", "Description"}); err != nil {
			return err
		}
		if err := mail.WriteProperties(w, nil, rows); err != nil {
			return err
		}
		w.Flush()
		return w.Error()
	})
	if err != nil {
		return Saved{}, fmt.Errorf("The table could not be saved: %w", err)
	}
	return Saved{Path: path, Count: 1}, nil
}

// IsSingle reports whether a path is a single email file.
func (s *Service) IsSingle(path string) bool { return ingest.Single(path) }
