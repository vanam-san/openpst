package app

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nlink-jp/mailparse/msgtest"

	"github.com/vanam-san/openpst/internal/export"
	"github.com/vanam-san/openpst/internal/index"
	"github.com/vanam-san/openpst/internal/mail"
	"github.com/vanam-san/openpst/internal/pst"
)

const files = "../../testdata/files/"

type fakeDesktop struct {
	mu     sync.Mutex
	files  []string
	folder string
	save   string
	opened string
	events []string
}

func (d *fakeDesktop) Emit(event string, _ any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.events = append(d.events, event)
}
func (d *fakeDesktop) PickFiles() ([]string, error)            { return d.files, nil }
func (d *fakeDesktop) PickFolder(string) (string, error)       { return d.folder, nil }
func (d *fakeDesktop) PickSave(_, name string) (string, error) { return d.save, nil }
func (d *fakeDesktop) OpenURL(url string) error                { d.opened = url; return nil }
func (d *fakeDesktop) ShowFile(string) error                   { return nil }
func (d *fakeDesktop) OpenFile(path string, _ bool) error      { d.opened = path; return nil }

type kit struct {
	*testing.T
	s    *Service
	d    *fakeDesktop
	home string
}

func start(t *testing.T, home string) kit {
	d := &fakeDesktop{}
	k := kit{t, New(d, "test", home, home), d, home}
	t.Cleanup(func() {
		if x, _, _ := k.s.parts(); x != nil {
			k.s.Close()
		}
	})
	return k
}

// index adds files and waits until they are indexed.
func (k kit) index(paths ...string) {
	k.Helper()
	if bad, err := k.s.AddFiles(paths); err != nil || len(bad) > 0 {
		k.Fatal(bad, err)
	}
	if err := k.s.StartIndexing(); err != nil {
		k.Fatal(err)
	}
	k.settle()
}

func (k kit) settle() {
	k.Helper()
	for range 600 {
		state, err := k.s.State()
		if err != nil {
			k.Fatal(err)
		}
		busy := state.Running
		for _, f := range state.Files {
			busy = busy || f.Status == index.Indexing || f.Status == index.Waiting
		}
		if !busy {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	k.Fatal("indexing did not finish")
}

func (k kit) search(q index.Query) []index.Email {
	k.Helper()
	found, err := k.s.Search(q)
	if err != nil {
		k.Fatal(err)
	}
	rows, err := k.s.Page(found.ID, 0, 200)
	if err != nil {
		k.Fatal(err)
	}
	if len(rows) != min(200, found.Total) {
		k.Fatalf("%d rows of %d", len(rows), found.Total)
	}
	return rows
}

func TestFullFlow(t *testing.T) {
	k := start(t, t.TempDir())
	k.index(files+"small.pst", files+"contract-renewal.msg", files+"site-visit-notes.eml")

	rows := k.search(index.Query{Text: `"insurance dates 000001"`})
	if len(rows) != 1 || rows[0].Sender != "Priya Nair" {
		t.Fatalf("%+v", rows)
	}
	e, err := k.s.Open(rows[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if e.Subject != "Insurance dates 000001" || e.Folder != "Inbox" || e.File != "small.pst" || e.HTML == "" || len(e.Attachments) != 4 || len(e.Properties) == 0 {
		t.Fatalf("%+v", e)
	}
	want := []string{"pdf", "image", "sheet", "text"}
	for i, a := range e.Attachments {
		if a.Preview != want[i] {
			t.Errorf("%s: preview %q, want %q", a.Name, a.Preview, want[i])
		}
		p, err := k.s.Preview(e.Key, a.Index)
		if err != nil || p.Kind != want[i] {
			t.Errorf("%s: %+v %v", a.Name, p, err)
		}
		if p.URL != "" {
			w := httptest.NewRecorder()
			k.s.ServeHTTP(w, httptest.NewRequest("GET", p.URL, nil))
			if w.Code != 200 || int64(w.Body.Len()) != a.Size {
				t.Errorf("%s: %d, %d of %d bytes", a.Name, w.Code, w.Body.Len(), a.Size)
			}
		} else if w := httptest.NewRecorder(); true {
			k.s.ServeHTTP(w, httptest.NewRequest("GET", "/attachment?key="+e.Key+"&i="+strconv.Itoa(a.Index), nil))
			if w.Code != 415 {
				t.Errorf("%s is served as a page: %d", a.Name, w.Code)
			}
		}
	}

	k.d.folder = t.TempDir()
	for _, count := range []int{4, 8} { // the second time gets new names
		saved, err := k.s.SaveAll(e.Key, false)
		list, _ := os.ReadDir(k.d.folder)
		if err != nil || saved.Count != 4 || saved.Problem != "" || len(list) != count {
			t.Fatalf("%+v %v %v", saved, list, err)
		}
	}

	k.d.save = filepath.Join(t.TempDir(), "email.eml")
	if saved, err := k.s.ExportEmail(e.Key, "eml"); err != nil || saved.Path != k.d.save {
		t.Fatal(saved, err)
	}
	back, err := k.s.OpenFile(k.d.save)
	if err != nil || back.Subject != e.Subject || back.Date != e.Date || back.HTML != e.HTML || len(back.Attachments) != 4 {
		t.Fatalf("exported email differs: %+v %v", back, err)
	}

	msg := k.search(index.Query{Text: "renewal terms", Sources: []int64{2}})
	if len(msg) != 1 {
		t.Fatal(msg)
	}
	if e, err := k.s.Open(msg[0].ID); err != nil || e.File != "contract-renewal.msg" {
		t.Fatal(e, err)
	}
}

func TestSettingsAndRestart(t *testing.T) {
	home := t.TempDir()
	k := start(t, home)
	k.index(files + "small.pst")
	if err := k.s.SetTheme("dark"); err != nil {
		t.Fatal(err)
	}
	if err := k.s.SetTheme("<script>"); err != nil {
		t.Fatal(err)
	}
	if err := k.s.SetUnselected([]int64{1}); err != nil {
		t.Fatal(err)
	}
	k.s.Close()

	k = start(t, home)
	state, err := k.s.State()
	if err != nil || state.Settings.Theme != "dark" || len(state.Settings.Unselected) != 1 || len(state.Files) != 1 || state.Files[0].Status != index.Ready {
		t.Fatalf("%+v %v", state, err)
	}
	if n := len(k.search(index.Query{})); n != 200 {
		t.Fatal(n)
	}
}

// TestCarryOn opens the app again after it closed with files in the queue.
func TestCarryOn(t *testing.T) {
	for _, begun := range []bool{true, false} {
		home := t.TempDir()
		k := start(t, home)
		if bad, err := k.s.AddFiles([]string{files + "small.pst"}); err != nil || len(bad) > 0 {
			t.Fatal(bad, err)
		}
		if begun {
			x, _, _ := k.s.parts()
			if _, err := x.Start(1, 200, nil); err != nil {
				t.Fatal(err)
			}
		}
		k.s.Close()

		k = start(t, home)
		if begun {
			k.settle()
			if n := len(k.search(index.Query{})); n != 200 {
				t.Error(n)
			}
			continue
		}
		time.Sleep(200 * time.Millisecond)
		if state, _ := k.s.State(); state.Files[0].Status != index.Waiting {
			t.Errorf("a file that was never started is %s", state.Files[0].Status)
		}
	}
}

func TestMoveIndex(t *testing.T) {
	k := start(t, t.TempDir())
	k.index(files + "small.pst")
	k.d.folder = t.TempDir()
	if ok, err := k.s.ChangeIndexFolder(); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, err := os.Stat(filepath.Join(k.home, index.FileName)); !os.IsNotExist(err) {
		t.Error("the old index is still there")
	}
	if _, err := os.Stat(filepath.Join(k.d.folder, index.FileName)); err != nil {
		t.Error(err)
	}
	if n := len(k.search(index.Query{Text: "insurance"})); n == 0 {
		t.Error("nothing found after the move")
	}
	// A folder that already has an index is refused, and the app keeps working.
	k.d.folder = t.TempDir()
	os.WriteFile(filepath.Join(k.d.folder, index.FileName), []byte("something"), 0o600)
	if _, err := k.s.ChangeIndexFolder(); err == nil {
		t.Error("replaced another index")
	}
	if n := len(k.search(index.Query{})); n != 200 {
		t.Error(n)
	}
}

func TestDamagedIndex(t *testing.T) {
	home := t.TempDir()
	os.WriteFile(filepath.Join(home, index.FileName), bytes.Repeat([]byte("not a database "), 1000), 0o600)
	k := start(t, home)
	state, err := k.s.State()
	if err != nil || state.IndexError == "" {
		t.Fatalf("%+v %v", state, err)
	}
	if err := k.s.ResetIndex(); err != nil {
		t.Fatal(err)
	}
	k.index(files + "plain.eml")
	if old, _ := filepath.Glob(filepath.Join(home, "*.old")); len(old) != 1 {
		t.Error("the damaged index was not kept", old)
	}
}

func TestAddFolderAndErrors(t *testing.T) {
	k := start(t, t.TempDir())
	dir := t.TempDir()
	b, _ := os.ReadFile(files + "plain.eml")
	os.MkdirAll(filepath.Join(dir, "a", "b"), 0o700)
	os.WriteFile(filepath.Join(dir, "a", "b", "one.EML"), b, 0o600)
	os.WriteFile(filepath.Join(dir, "a", "bad.pst"), b, 0o600)
	os.WriteFile(filepath.Join(dir, "a", "photo.jpg"), b, 0o600)
	bad, err := k.s.AddFiles([]string{dir, files + "small.json", filepath.Join(dir, "gone.pst"), t.TempDir()})
	if err != nil || len(bad) != 4 {
		t.Fatal(bad, err)
	}
	state, _ := k.s.State()
	if len(state.Files) != 1 || state.Files[0].Type != "EML" {
		t.Fatalf("%+v", state.Files)
	}
	for _, r := range bad {
		if r.Reason == "" || strings.Contains(r.Reason, "0x") {
			t.Errorf("%+v", r)
		}
	}
}

func TestMissingFile(t *testing.T) {
	k := start(t, t.TempDir())
	path := filepath.Join(t.TempDir(), "small.pst")
	b, _ := os.ReadFile(files + "small.pst")
	os.WriteFile(path, b, 0o600)
	k.index(path)
	id := k.search(index.Query{Text: "insurance"})[0].ID
	if err := os.Rename(path, path+".moved.pst"); err != nil {
		t.Fatal(err)
	}
	if _, err := k.s.Open(id); err == nil || strings.Contains(err.Error(), "no such file") {
		t.Fatal(err)
	}
	k.d.files = []string{"../../testdata/samples/ansi.pst"}
	if ok, err := k.s.Locate(1); ok || err == nil {
		t.Error("accepted a different file")
	}
	k.d.files = []string{path + ".moved.pst"}
	if ok, err := k.s.Locate(1); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, err := k.s.Open(id); err != nil {
		t.Fatal(err)
	}
}

func TestLinks(t *testing.T) {
	k := start(t, t.TempDir())
	for _, bad := range []string{"javascript:alert(1)", "file:///C:/Windows/System32/calc.exe", "ms-settings:", "calc.exe", `\\server\share`, "vbscript:x", " https://x.example"} {
		if err := k.s.OpenLink(bad); err == nil {
			t.Errorf("opened %q", bad)
		}
	}
	if err := k.s.OpenLink("https://example.com/a?b=c"); err != nil || k.d.opened != "https://example.com/a?b=c" {
		t.Error(err, k.d.opened)
	}
}

func docx(text string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("word/document.xml")
	fmt.Fprintf(w, `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>%s</w:t></w:r></w:p></w:body></w:document>`, text)
	z.Close()
	return b.Bytes()
}

// TestAttachedEmail opens an email inside an email, and the document inside that.
func TestAttachedEmail(t *testing.T) {
	inner := "From: a@x.example\r\nSubject: Inside\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=i\r\n\r\n--i\r\nContent-Type: text/plain\r\n\r\nInner text\r\n--i\r\nContent-Type: application/octet-stream; name=letter.docx\r\nContent-Disposition: attachment; filename=letter.docx\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
		base64.StdEncoding.EncodeToString(docx("Dear reader")) + "\r\n--i--\r\n"
	outer := "From: b@x.example\r\nSubject: Outside\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=o\r\n\r\n--o\r\nContent-Type: text/plain\r\n\r\nOuter text\r\n--o\r\nContent-Type: application/octet-stream; name=inside.eml\r\nContent-Disposition: attachment; filename=inside.eml\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
		base64.StdEncoding.EncodeToString([]byte(inner)) + "\r\n--o--\r\n"
	path := filepath.Join(t.TempDir(), "outside.eml")
	os.WriteFile(path, []byte(outer), 0o600)
	k := start(t, t.TempDir())
	e, err := k.s.OpenFile(path)
	if err != nil || len(e.Attachments) != 1 {
		t.Fatal(e, err)
	}
	p, err := k.s.Preview(e.Key, e.Attachments[0].Index)
	if err != nil || p.Email == nil || p.Email.Subject != "Inside" || len(p.Email.Attachments) != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	key := p.Email.Key
	if p.Email.Outer != "Outside" || !p.Email.Attached {
		t.Errorf("%+v", p.Email)
	}
	k.s.library.emails = nil // it stays open for as long as the user looks at it
	p, err = k.s.Preview(key, 0)
	if err != nil || len(p.Blocks) != 1 || p.Blocks[0].Runs[0].Text != "Dear reader" {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := k.s.OpenItem(9, 1); err == nil {
		t.Error("opened an item of no file")
	}
	for _, bad := range []string{key + "|0", key + "|x", key + "|-1", "pst:x:1", "|", "", strings.Repeat("1|", 5000)} {
		if _, err := k.s.view(bad); err == nil {
			t.Errorf("opened %.20q", bad)
		}
	}
}

// TestChangedSingleFile opens an email again after its file was replaced.
func TestChangedSingleFile(t *testing.T) {
	k := start(t, t.TempDir())
	path := filepath.Join(t.TempDir(), "a.eml")
	os.WriteFile(path, []byte("Subject: First\r\n\r\nx"), 0o600)
	if e, err := k.s.OpenFile(path); err != nil || e.Subject != "First" {
		t.Fatal(e, err)
	}
	os.WriteFile(path, []byte("Subject: The second one\r\n\r\nx"), 0o600)
	if e, err := k.s.OpenFile(path); err != nil || e.Subject != "The second one" {
		t.Fatal(e.Subject, err)
	}
}

func TestBrowse(t *testing.T) {
	k := start(t, t.TempDir())
	k.index(files + "small.pst")
	tree, err := k.s.Tree(1)
	if err != nil {
		t.Fatal(err)
	}
	var inbox TreeFolder
	for _, f := range tree {
		if f.Path == "Inbox" {
			inbox = f
		}
	}
	if inbox.Count == 0 || inbox.Hidden {
		t.Fatalf("%+v", tree)
	}
	all, err := k.s.Items(1, inbox.ID, Listing{}, 0, 1000)
	if err != nil || all.Total != inbox.Count || len(all.Rows) != inbox.Count || all.Rows[0].Date < all.Rows[1].Date {
		t.Fatal(all.Total, err)
	}
	up, _ := k.s.Items(1, inbox.ID, Listing{Sort: "subject", Up: true}, 0, 1000)
	for i := range up.Rows[1:] {
		if strings.ToLower(up.Rows[i].Subject) > strings.ToLower(up.Rows[i+1].Subject) {
			t.Error("not sorted")
		}
	}
	word := strings.Fields(all.Rows[3].Subject)[0]
	some, _ := k.s.Items(1, inbox.ID, Listing{Filter: strings.ToUpper(word)}, 0, 5)
	if some.Total == 0 || some.Total >= all.Total || some.All != all.All || len(some.Rows) > 5 {
		t.Errorf("%d of %d", some.Total, some.All)
	}
	if past, err := k.s.Items(1, inbox.ID, Listing{}, 10_000, 10); err != nil || len(past.Rows) != 0 {
		t.Error(past, err)
	}
	e, err := k.s.OpenItem(1, all.Rows[0].ID)
	if err != nil || e.Subject != all.Rows[0].Subject || e.Folder != "Inbox" || len(e.People) == 0 || e.Kind != "email" {
		t.Fatalf("%+v %v", e, err)
	}
	if info, err := k.s.FolderInfo(1, inbox.ID); err != nil || len(info) < 5 || info[0].Value != "Inbox" {
		t.Error(info, err)
	}
	k.d.save = filepath.Join(t.TempDir(), "p.csv")
	if _, err := k.s.ExportProperties(e.Key); err != nil {
		t.Error(err)
	}
	if page, err := k.s.PrintPage(e.Key); err != nil || !strings.Contains(page, "default-src 'none'") {
		t.Error(err)
	}
	for _, format := range []string{"html", "msg", "original"} {
		k.d.save = filepath.Join(t.TempDir(), "x")
		saved, err := k.s.ExportEmail(e.Key, format)
		if info, bad := os.Stat(saved.Path); err != nil || bad != nil || info.Size() == 0 {
			t.Error(format, saved, err)
		}
	}
	if _, err := k.s.ExportEmail(e.Key, "../x"); err == nil {
		t.Error("a format that does not exist")
	}
}

func TestBrowseProtected(t *testing.T) {
	k := start(t, t.TempDir())
	if _, err := k.s.AddFiles([]string{files + "protected.pst"}); err != nil {
		t.Fatal(err)
	}
	_, e1 := k.s.Tree(1)
	_, e2 := k.s.Items(1, 0x8022, Listing{}, 0, 1)
	_, e3 := k.s.OpenItem(1, 0x200024)
	_, e4 := k.s.FolderInfo(1, 0x8022)
	k.d.folder = t.TempDir()
	_, e5 := k.s.Export(1, 0, export.Default())
	for i, err := range []error{e1, e2, e3, e4, e5} {
		if err == nil || !strings.Contains(err.Error(), "password") {
			t.Error(i, err)
		}
	}
	if ok, err := k.s.Unlock(1, "harbour-test-42"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if tree, err := k.s.Tree(1); err != nil || len(tree) == 0 {
		t.Error(err)
	}
}

func TestExport(t *testing.T) {
	k := start(t, t.TempDir())
	k.index(files + "small.pst")
	k.d.folder = t.TempDir()
	o := export.Default()
	o.Format = export.EML
	if ok, err := k.s.Export(1, 0, o); !ok || err != nil {
		t.Fatal(ok, err)
	}
	k.s.export.wg.Wait()
	if state := k.s.ExportStatus(); state.Running || state.Saved != 200 || state.Error != "" || state.Failed != 0 {
		t.Errorf("%+v", state)
	}
	if state, _ := k.s.State(); state.Settings.Export.Format != export.EML {
		t.Error("the choices were not remembered")
	}
}

func TestOpenAttachment(t *testing.T) {
	k := start(t, t.TempDir())
	path := filepath.Join(t.TempDir(), "a.eml")
	os.WriteFile(path, []byte("Subject: x\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nx\r\n"+
		"--b\r\nContent-Disposition: attachment; filename=note.txt\r\n\r\nhello\r\n--b\r\nContent-Disposition: attachment; filename=\"note.txt.js\"\r\n\r\nalert(1)\r\n--b--\r\n"), 0o600)
	e, err := k.s.OpenFile(path)
	if err != nil || len(e.Attachments) != 2 {
		t.Fatal(e, err)
	}
	if err := k.s.OpenAttachment(e.Key, 1, false); err == nil || k.d.opened != "" {
		t.Error("opened a program")
	}
	if err := k.s.OpenAttachment(e.Key, 0, true); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(k.d.opened); strings.TrimSpace(string(b)) != "hello" || filepath.Base(k.d.opened) != "note.txt" {
		t.Errorf("%q", b)
	}
	k.s.Close()
	k.s.Close() // the window and Wails can both ask for it
	if _, err := os.Stat(k.d.opened); err == nil {
		t.Error("the copy is still there")
	}
}

func TestWholeLetters(t *testing.T) {
	for in, want := range map[string]string{"é": "é", "a\xC3": "a", "漢\xE6\xBC": "漢", "": "", "\xFF": "\xFF", "a\xF0\x9F\x98": "a"} {
		if got := string(wholeLetters([]byte(in))); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestPrintPageIsSafe(t *testing.T) {
	m, err := mail.ReadFile(files + "hostile.eml")
	if err != nil {
		t.Fatal(err)
	}
	m.Subject = "<script>x</script>"
	var b strings.Builder
	if err := m.WritePage(&b, mail.PageOptions{}); err != nil {
		t.Fatal(err)
	}
	page := strings.ToLower(b.String())
	for _, bad := range []string{"<script", "127.0.0.1", "onerror", "<iframe", "refresh"} {
		if strings.Contains(page, bad) {
			t.Errorf("the page holds %q", bad)
		}
	}
}

// TestWinmail opens the email that Outlook put into winmail.dat, and saves the file as it was.
func TestWinmail(t *testing.T) {
	data := msgtest.TNEF(msgtest.TNEFAttr(msgtest.LevelMessage, msgtest.AttSubject, []byte("Harbour plan\x00")),
		msgtest.TNEFAttr(msgtest.LevelMessage, msgtest.AttBody, []byte("The plan is attached.\x00")))
	changed := time.Date(2021, 2, 3, 4, 5, 6, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "a.msg")
	os.WriteFile(path, msgtest.Message([]msgtest.Prop{msgtest.P(0x001A, "IPM.Note"), msgtest.P(0x0037, "Outside")},
		msgtest.Attachment(0, []msgtest.Prop{msgtest.P(0x3705, 1), msgtest.P(0x3707, "winmail.dat"), msgtest.P(0x3701, data), msgtest.P(0x3008, changed)}),
		msgtest.Attachment(1, []msgtest.Prop{msgtest.P(0x3705, 1), msgtest.P(0x3707, "WINMAIL.DAT"), msgtest.P(0x3701, []byte("not one"))})), 0o600)
	k := start(t, t.TempDir())
	e, err := k.s.OpenFile(path)
	if err != nil || len(e.Attachments) != 2 || e.Attachments[0].Preview != "email" {
		t.Fatalf("%+v %v", e, err)
	}
	if in, err := k.s.OpenAttached(e.Key, 0); err != nil || in.Subject != "Harbour plan" || !strings.Contains(in.Text, "The plan") || in.Outer != "Outside" {
		t.Errorf("%+v %v", in, err)
	}
	if _, err := k.s.OpenAttached(e.Key, 1); err == nil {
		t.Error("opened something that is not an email")
	}
	k.d.save = filepath.Join(t.TempDir(), "winmail.dat")
	if _, err := k.s.SaveAttachment(e.Key, 0); err != nil {
		t.Fatal(err)
	}
	k.d.folder = t.TempDir()
	if _, err := k.s.SaveAll(e.Key, false); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{k.d.save, filepath.Join(k.d.folder, "winmail.dat")} {
		b, _ := os.ReadFile(p)
		if info, err := os.Stat(p); err != nil || !bytes.Equal(b, data) || !info.ModTime().Equal(changed) {
			t.Errorf("%s: %d bytes, %v", p, len(b), err)
		}
	}
	k.d.save = filepath.Join(t.TempDir(), "x")
	if saved, err := k.s.ExportEmail(e.Key, "txt"); err != nil || filepath.Ext(saved.Path) != ".txt" {
		t.Error(saved, err)
	}
}

// TestCc uses a file made by Outlook. The made-up ones leave out the text that lists show as Cc.
func TestCc(t *testing.T) {
	k := start(t, t.TempDir())
	k.index("../../testdata/samples/ansi.pst")
	tree, _ := k.s.Tree(1)
	found := false
	for _, f := range tree {
		list, err := k.s.Items(1, f.ID, Listing{}, 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range list.Rows {
			if e, err := k.s.OpenItem(1, r.ID); err != nil || r.Cc == "" || len(e.Cc) == 0 {
				t.Errorf("the list shows Cc %q, the email %+v: %v", r.Cc, e.Cc, err)
			} else if some, _ := k.s.Items(1, f.ID, Listing{Filter: r.Cc}, 0, 10); some.Total != 1 {
				t.Error("the filter does not look at Cc")
			}
			found = true
		}
	}
	if !found {
		t.Error("no items")
	}
	rows := []pst.Row{{ID: 1, Cc: "bo"}, {ID: 2}, {ID: 3, Cc: "Ada"}}
	if got := arrange(rows, Listing{Sort: "cc", Up: true}); !slices.Equal(got, []int32{1, 2, 0}) {
		t.Error(got)
	}
	if got := arrange(rows, Listing{Filter: "ada"}); !slices.Equal(got, []int32{2}) {
		t.Error(got)
	}
}
