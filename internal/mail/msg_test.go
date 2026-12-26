package mail

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vanam-san/openpst/internal/pst"
)

// same reads a MSG file back and compares it with the email it was made from.
func same(t *testing.T, name string, m *Message) {
	t.Helper()
	var b bytes.Buffer
	if err := m.WriteMSG(&b); err != nil {
		t.Fatal(name, err)
	}
	if keep := os.Getenv("OPENPST_KEEP"); keep != "" {
		os.WriteFile(keep+"/"+CleanName(name+" "+m.Subject)+".msg", b.Bytes(), 0o600)
	}
	got, err := Parse(b.Bytes())
	if err != nil {
		t.Fatal(name, err)
	}
	if got.Subject != m.Subject || !got.Date.Equal(m.Date.Truncate(time.Second)) && !got.Date.Equal(m.Date) || got.From != m.From || len(got.To) != len(m.To) || len(got.Cc) != len(m.Cc) {
		t.Errorf("%s: got %q %v %v %v, want %q %v %v %v", name, got.Subject, got.Date, got.From, got.To, m.Subject, m.Date, m.From, m.To)
	}
	if strings.TrimSpace(got.PlainText()) != strings.TrimSpace(m.PlainText()) {
		t.Errorf("%s: text differs: %q, want %q", name, got.PlainText(), m.PlainText())
	}
	if len(got.Attachments) != len(m.Attachments) {
		t.Fatalf("%s: %d attachments, want %d", name, len(got.Attachments), len(m.Attachments))
	}
	for i, a := range m.Attachments {
		if a.Message != nil {
			if inner := got.Attachments[i].Message; inner == nil || inner.Subject != a.Message.Subject {
				t.Errorf("%s: attached email %+v", name, inner)
			}
			continue
		}
		want, _ := a.Bytes(MaxFile)
		have, err := got.Attachments[i].Bytes(MaxFile)
		if err != nil || !bytes.Equal(want, have) || got.Attachments[i].Name != a.Name {
			t.Errorf("%s: attachment %q has %d bytes, want %q with %d", name, got.Attachments[i].Name, len(have), a.Name, len(want))
		}
	}
}

func TestWriteMSG(t *testing.T) {
	f, err := pst.Open("../../testdata/files/small.pst")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for i, ref := range f.Contents().Messages {
		if i%10 == 0 {
			m, err := f.Read(ref)
			if err != nil {
				t.Fatal(err)
			}
			same(t, "pst", FromPST(m))
		}
	}
	for _, name := range []string{"site-visit-notes.eml", "plain.eml", "contract-renewal.msg"} {
		m, err := ReadFile("../../testdata/files/" + name)
		if err != nil {
			t.Fatal(err)
		}
		same(t, name, m)
		same(t, "around "+name, &Message{Subject: "Outer", Text: "x", Date: time.Unix(1e9, 0), Attachments: []*Attachment{attachedEmail("", m, 0)}})
	}
	big := strings.Repeat("0123456789abcdef", 1<<19) // enough for a second level of tables
	same(t, "big", &Message{Subject: "Big", Text: "x", Date: time.Unix(1e9, 0), Attachments: []*Attachment{
		{Name: "big.bin", Size: int64(len(big)), save: bytesOf(big)}, {Name: "empty.txt", save: bytesOf("")},
		{Name: "4096.bin", Size: 4096, save: bytesOf(big[:4096])}, {Name: "4095.bin", Size: 4095, save: bytesOf(big[:4095])},
	}})
}

func TestWriteDamagedMSG(t *testing.T) {
	m := &Message{Subject: "x", Text: "y", Attachments: []*Attachment{
		{Name: "bad.bin", Size: 9000, save: func(w io.Writer) error { w.Write(make([]byte, 5000)); return pst.ErrDamaged }},
		{Name: "good.txt", Size: 4, save: bytesOf("good")},
	}}
	var b bytes.Buffer
	var partial *PartialError
	if err := m.WriteMSG(&b); !errors.As(err, &partial) || !reflect.DeepEqual(partial.Names, []string{"bad.bin"}) {
		t.Fatal(err)
	}
	got, err := Parse(b.Bytes())
	if err != nil || len(got.Attachments) != 2 {
		t.Fatal(err)
	}
	if good, _ := got.Attachments[1].Bytes(10); string(good) != "good" {
		t.Errorf("%q", good)
	}
	if err := m.WriteMSG(failing{}); err == nil || errors.As(err, &partial) {
		t.Error("a full disk was reported as", err)
	}
}

func TestRichText(t *testing.T) {
	// The example of [MS-OXRTFCP] 4.1.
	b := []byte{0x2d, 0, 0, 0, 0x2b, 0, 0, 0, 0x4c, 0x5a, 0x46, 0x75, 0xf1, 0xc5, 0xc7, 0xa7, 0x03, 0, 0x0a, 0, 0x72, 0x63, 0x70, 0x67, 0x31, 0x32, 0x35, 0x42,
		0x32, 0x0a, 0xf3, 0x20, 0x68, 0x65, 0x6c, 0x09, 0x00, 0x20, 0x62, 0x77, 0x05, 0xb0, 0x6c, 0x64, 0x7d, 0x0a, 0x80, 0x0f, 0xa0}
	got, err := unpackRTF(b)
	if err != nil || string(got) != "{\\rtf1\\ansi\\ansicpg1252\\pard hello world}\r\n" {
		t.Errorf("%q %v", got, err)
	}
	for i := range b {
		unpackRTF(b[:i])
	}
}

func TestWritePage(t *testing.T) {
	m := &Message{Kind: "email", Subject: "<script>x</script>", HTML: `<b onclick=x>Hi</b><script>x</script>`, Headers: "X: <script>", Attachments: []*Attachment{
		{Name: `a"><script>.txt`, Size: 2, save: bytesOf("hi")}, {Name: "secret.txt", Hidden: true, save: bytesOf("s")},
	}, Properties: []Property{{Name: "<script>", Value: "<script>", About: "<script>"}}}
	var b strings.Builder
	if err := m.WritePage(&b, PageOptions{Headers: true, Properties: true, Embed: true}); err != nil {
		t.Fatal(err)
	}
	page := b.String()
	if strings.Contains(page, "<script") || strings.Contains(page, "onclick") || !strings.Contains(page, "base64,aGk=") || strings.Contains(page, "secret.txt") || !strings.Contains(page, "default-src 'none'") {
		t.Error(page)
	}
}

func TestWriteProperties(t *testing.T) {
	var b strings.Builder
	w := csv.NewWriter(&b)
	WriteProperties(w, []string{"=cmd()"}, []Property{{Name: "Subject", Value: "+1, \"two\"\n"}})
	w.Flush()
	if got := b.String(); got != "'=cmd(),,Subject,,\"'+1, \"\"two\"\"\n\",\n" {
		t.Errorf("%q", got)
	}
}
