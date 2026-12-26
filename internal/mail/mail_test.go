package mail

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"

	"github.com/vanam-san/openpst/internal/pst"
)

const files = "../../testdata/files/"

func read(t *testing.T, name string) *Message {
	t.Helper()
	m, err := ReadFile(files + name)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMSG(t *testing.T) {
	m := read(t, "contract-renewal.msg")
	if m.Subject != "Contract renewal: draft terms" || m.From != (Address{"Priya Nair", "priya@northgate.example"}) {
		t.Errorf("subject %q, from %v", m.Subject, m.From)
	}
	if len(m.To) != 1 || m.To[0].Email != "tom@harrow.example" || len(m.Cc) != 1 || m.Cc[0].Email != "accounts@harrow.example" {
		t.Errorf("to %v, cc %v", m.To, m.Cc)
	}
	if !m.Date.Equal(time.Date(2022, 3, 14, 10, 42, 7, 0, time.UTC)) {
		t.Errorf("date %v", m.Date)
	}
	if !strings.Contains(m.Text, "draft terms for the contract renewal") || !strings.Contains(m.HTML, "Contract renewal") {
		t.Errorf("text %q, html %q", m.Text, m.HTML)
	}
	if len(m.Attachments) != 2 || m.Attachments[0].Name != "Renewal terms.pdf" || m.Attachments[1].Name != "Cost comparison.xlsx" {
		t.Fatalf("attachments %+v", m.Attachments)
	}
	if b, err := m.Attachments[0].Bytes(1 << 20); err != nil || !bytes.HasPrefix(b, []byte("%PDF-")) {
		t.Errorf("pdf: %v, % x", err, b[:min(8, len(b))])
	}
	if len(m.Properties) == 0 {
		t.Error("no properties")
	}
}

func TestEML(t *testing.T) {
	m := read(t, "site-visit-notes.eml")
	if m.Subject != "Site visit notes – Zoë" || m.From.Email != "sam@okoro.example" || m.MessageID == "" {
		t.Errorf("subject %q, from %v, id %q", m.Subject, m.From, m.MessageID)
	}
	if !m.Date.Equal(time.Date(2022, 10, 11, 7, 15, 0, 0, time.UTC)) {
		t.Errorf("date %v", m.Date)
	}
	if len(m.Attachments) != 1 || m.Attachments[0].Name != "site.png" || m.Attachments[0].Inline {
		t.Errorf("attachments %+v", m.Attachments)
	}
	if !strings.Contains(m.Headers, "Message-ID: <notes@okoro.example>") {
		t.Errorf("headers %q", m.Headers)
	}
	if m := read(t, "plain.eml"); m.Subject != "Invoice 2291" || !strings.Contains(m.PlainText(), "licence renewal") {
		t.Errorf("plain: %q %q", m.Subject, m.Text)
	}
}

func TestNotEmail(t *testing.T) {
	path := t.TempDir() + "/x.msg"
	os.WriteFile(path, []byte("not an email"), 0o600)
	if _, err := ReadFile(path); err != ErrNotEmail {
		t.Fatalf("got %v", err)
	}
}

func TestHostileHTML(t *testing.T) {
	got := read(t, "hostile.eml").SafeHTML()
	if !strings.Contains(got.HTML, "Visible text stays") || !strings.Contains(got.HTML, "Hostile email") {
		t.Errorf("text was lost: %s", got.HTML)
	}
	if got.Blocked < 5 {
		t.Errorf("blocked %d", got.Blocked)
	}
	checkSafe(t, got.HTML)
}

// checkSafe fails when cleaned HTML could still run code or load something.
func checkSafe(t *testing.T, src string) {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "html", "head", "body":
			default:
				if n.Namespace != "" || !allowed[n.DataAtom] {
					t.Errorf("<%s> survived in %q", n.Data, src)
				}
			}
			for _, a := range n.Attr {
				v := strings.ToLower(strings.TrimSpace(a.Val))
				switch {
				case strings.HasPrefix(a.Key, "on"), a.Key == "href", a.Key == "srcset", a.Key == "background", a.Key == "action":
					t.Errorf("attribute %s survived in %q", a.Key, src)
				case a.Key == "src" && !strings.HasPrefix(v, "data:image/"):
					t.Errorf("src %q survived", a.Val)
				case a.Key == "data-href" && !strings.HasPrefix(v, "http") && !strings.HasPrefix(v, "mailto:"):
					t.Errorf("link %q survived", a.Val)
				case a.Key == "style" && (strings.Contains(v, "url(") || strings.Contains(v, "expression(")):
					t.Errorf("style %q survived", a.Val)
				}
			}
			if n.Data == "style" && n.FirstChild != nil {
				v := strings.ToLower(n.FirstChild.Data)
				if strings.Contains(v, "url(") || strings.Contains(v, "@import") {
					t.Errorf("style sheet %q survived", v)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
}

func FuzzSafeHTML(f *testing.F) {
	for _, s := range []string{
		`<img src=x onerror=alert(1)>`, `<a href="java&#10;script:alert(1)">x</a>`, `<svg><style><img src=x onerror=1></style></svg>`,
		`<style>@im/**/port url(x);a{b:u/**/rl(http://x)}</style>`, `<div style="background:\75rl(http://x)">`, `<o:p>text<b>bold</b></o:p>`,
		`<table><script>1</script><tr><td background=http://x>`, `<math><mtext><style><img src onerror=1>`, `<noscript><p title="</noscript><img src=x onerror=1>">`,
		`<style>uurl(x)rl(http://x)</style>`, `<style>@@import x;import url(y);</style>`,
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		checkSafe(t, (&Message{HTML: src}).SafeHTML().HTML)
	})
}

func TestLinksAndPictures(t *testing.T) {
	m := &Message{
		HTML: `<a href="https://a.example/x?y=1" title="Your bank">bank</a><a href="javascript:1">js</a>` +
			`<img src="cid:Logo@x"><img src="https://t.example/p.gif"><o:p>Word <b>text</b></o:p>`,
		Attachments: []*Attachment{{Name: "logo.png", ContentID: "logo@X", save: func(w io.Writer) error {
			_, err := w.Write([]byte("png"))
			return err
		}}, {Name: "../../evil?.exe", ContentID: "unused"}},
	}
	m.finish()
	got := m.SafeHTML()
	for _, want := range []string{`data-href="https://a.example/x?y=1"`, `title="https://a.example/x?y=1"`, `src="data:image/png;base64,cG5n"`, "Word <b>text</b>"} {
		if !strings.Contains(got.HTML, want) {
			t.Errorf("%q is missing from %s", want, got.HTML)
		}
	}
	if got.Blocked != 1 || strings.Contains(got.HTML, "t.example") {
		t.Errorf("blocked %d in %s", got.Blocked, got.HTML)
	}
	if !m.Attachments[0].Inline || m.Attachments[1].Inline || m.Attachments[1].Name != "evil_.exe" {
		t.Errorf("attachments %+v %+v", m.Attachments[0], m.Attachments[1])
	}
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		`C:\temp\a.pdf`: "a.pdf", "../../x": "x", "con.txt": "_con.txt", "a\u202Efdp.exe": "afdp.exe", "a:b*c. ": "a_b_c", "...": "",
		strings.Repeat("x", 300) + ".docx": strings.Repeat("x", 145) + ".docx",
	} {
		if got := CleanName(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestHTMLToText(t *testing.T) {
	got := HTMLToText("<title>no</title><style>no</style><p>One <b>two</b>three</p><p>Caf&eacute;<br>next</p><script>no</script><td>a</td><td>b</td>")
	if want := "One twothree\nCafé\nnext\na b"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRTF(t *testing.T) {
	rtf := `{\rtf1\ansi\ansicpg1252 Rich \b text\b0  body\par}`
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(rtf)+12))
	b = binary.LittleEndian.AppendUint32(b, uint32(len(rtf)))
	b = append(b, "MELA\x00\x00\x00\x00"...) // stored without compression
	m := FromPST(&pst.Message{RTF: append(b, rtf...)})
	if !strings.Contains(m.PlainText(), "Rich text body") {
		t.Errorf("got %q %q", m.Text, m.HTML)
	}
}

func TestDecodeHTML(t *testing.T) {
	for name, c := range map[string]struct {
		in   string
		page uint32
	}{
		"utf-8": {"<p>é", 65001}, "windows-1252": {"<p>\xE9", 1252}, "unmarked": {"<p>\xE9", 0}, "bom": {"\xEF\xBB\xBF<p>é", 1252},
		"meta": {`<meta charset="iso-8859-2"><p>` + "\xE9", 0},
	} {
		if got := decodeHTML([]byte(c.in), c.page); !strings.HasSuffix(got, "<p>é") {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

// TestExport writes emails as EML and reads them back.
func TestExport(t *testing.T) {
	inner := read(t, "site-visit-notes.eml")
	outer := read(t, "contract-renewal.msg")
	outer.Subject = "Résumé — 日本語 " + strings.Repeat("long subject ", 12)
	outer.Attachments = append(outer.Attachments, attachedEmail("", inner, 0))
	outer.Bcc = []Address{{Name: "Only a name"}}
	var b bytes.Buffer
	if err := outer.WriteEML(&b); err != nil {
		t.Fatal(err)
	}
	got, err := Parse(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != strings.TrimSpace(outer.Subject) || got.From != outer.From || !got.Date.Equal(outer.Date) || got.Text != outer.Text || got.HTML != outer.HTML {
		t.Errorf("got %+v", got)
	}
	if len(got.Attachments) != 3 || len(got.Problems) > 0 {
		t.Fatalf("attachments %d, problems %v", len(got.Attachments), got.Problems)
	}
	for i := range 2 {
		a, _ := outer.Attachments[i].Bytes(1 << 20)
		b, _ := got.Attachments[i].Bytes(1 << 20)
		if !bytes.Equal(a, b) || got.Attachments[i].Name != outer.Attachments[i].Name {
			t.Errorf("attachment %d changed", i)
		}
	}
	nested, err := got.Attachments[2].Bytes(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	if m, err := Parse(nested); err != nil || m.Subject != inner.Subject || len(m.Attachments) != 1 {
		t.Errorf("attached email: %v %+v", err, m)
	}
}

func TestClasses(t *testing.T) {
	for class, want := range map[string]bool{
		"IPM.Note": true, "ipm.note.SMIME": true, "IPM.Schedule.Meeting.Request": true, "REPORT.IPM.Note.NDR": true, "": true,
		"IPM.Contact": false, "ipm.appointment.X": false, "IPM.Microsoft.FolderDesign": false,
	} {
		if (Kind(class) == "email") != want {
			t.Errorf("%q", class)
		}
	}
}

func bytesOf(s string) func(io.Writer) error {
	return func(w io.Writer) error { _, err := io.WriteString(w, s); return err }
}

// TestNothingHidden checks that files the body refers to but can't show stay in the list.
func TestNothingHidden(t *testing.T) {
	m := &Message{
		HTML: `<img src="cid:scan"><img src='cid:pic%40x'><a href="cid:doc">file</a> cid:said`,
		Attachments: []*Attachment{
			{Name: "scan.tif", MIME: "image/tiff", ContentID: "scan"}, {Name: "pic.png", ContentID: "pic@x", save: bytesOf("p")},
			{Name: "contract.pdf", ContentID: "doc"}, {Name: "said.png", ContentID: "said"},
			{Name: "seen by outlook only.txt", Hidden: true},
		},
	}
	m.finish()
	if got := m.Files(); len(got) != 4 || got[0].Name != "scan.tif" {
		t.Errorf("listed %d", len(got))
	}
}

func TestDeepAndHostileHTML(t *testing.T) {
	deep := func(n int) *Message {
		return &Message{HTML: strings.Repeat("<div>", n) + "hello" + strings.Repeat("</div>", n)}
	}
	if got := deep(450).SafeHTML(); !strings.Contains(got.HTML, "hello") {
		t.Error("text in deep HTML was lost")
	}
	if got := deep(2000).SafeHTML(); !got.Failed && !strings.Contains(got.HTML, "hello") {
		t.Error("very deep HTML was lost without a word")
	}
	start := time.Now()
	s := &sanitizer{m: &Message{}}
	if got := s.css(strings.Repeat("ur", 200_000) + "url()" + strings.Repeat("l()", 200_000)); strings.Contains(got, "url(") {
		t.Error("an address survived")
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("a style sheet took %v", took)
	}
	if got := s.css("a{color:red;background:url(x) no-repeat}"); got != "a{color:red;background: no-repeat}" {
		t.Errorf("got %q", got)
	}
}

func TestSafeLink(t *testing.T) {
	for in, want := range map[string]string{
		"https://x.example/50%off": "https://x.example/50%25off", "https://x.example/?q=100%": "https://x.example/?q=100%",
		"https://x.example/a%zz%%b": "https://x.example/a%25zz%25%25b", "https://x.example/%20": "https://x.example/%20",
		"javascript:%zz": "", "www.x.example": "",
	} {
		if got := safeLink(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// TestExportWithDamage checks that one unreadable attachment doesn't stop an export.
func TestExportWithDamage(t *testing.T) {
	m := &Message{Subject: "x", Text: "body", Attachments: []*Attachment{
		{Name: "bad.txt", save: func(w io.Writer) error { io.WriteString(w, "half"); return pst.ErrDamaged }},
		{Name: "cloud.docx", Link: "https://files.example/cloud.docx", save: func(io.Writer) error { return pst.ErrLinked }},
		{Name: "good.txt", save: bytesOf("good")},
	}}
	outer := &Message{Subject: "outer", Text: "outer", Attachments: []*Attachment{attachedEmail("", m, 0)}}
	var b bytes.Buffer
	var partial *PartialError
	if err := outer.WriteEML(&b); !errors.As(err, &partial) || len(partial.Names) != 1 || partial.Names[0] != "bad.txt" {
		t.Fatal(err)
	}
	got, err := Parse(b.Bytes())
	if err != nil || got.Attachments[0].Message == nil {
		t.Fatal(err, got)
	}
	inner := got.Attachments[0].Message
	if len(inner.Attachments) != 3 || inner.Attachments[2].Size != 4 || inner.Attachments[1].Name != "cloud.docx.txt" {
		t.Errorf("attachments %+v", inner.Attachments)
	}
	if err := m.WriteEML(failing{}); err == nil || errors.As(err, &partial) {
		t.Errorf("a full disk was reported as %v", err)
	}
}

type failing struct{}

func (failing) Write([]byte) (int, error) { return 0, io.ErrShortWrite }

func TestOneOff(t *testing.T) {
	b := append(make([]byte, 22), 0x00, 0x90)
	for _, c := range "Zoë Marsh\x00SMTP\x00zoe@marsh.example\x00" {
		b = binary.LittleEndian.AppendUint16(b, uint16(c))
	}
	if name, email := oneOff(b); name != "Zoë Marsh" || email != "zoe@marsh.example" {
		t.Errorf("got %q %q", name, email)
	}
	oneOff(b[:31])
}
