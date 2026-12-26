package smime

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/vanam-san/openpst/internal/mail"
)

func read(t *testing.T, name string) *mail.Message {
	t.Helper()
	m, err := mail.ReadFile("../../testdata/smime/" + name + ".eml")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func plan(m *mail.Message) bool {
	return strings.Contains(m.Text, "The berth plan is confidential.") && len(m.Attachments) == 1 && m.Attachments[0].Name == "berths.txt"
}

// TestWithoutKeys is what the index sees.
func TestWithoutKeys(t *testing.T) {
	for _, name := range []string{"detached", "opaque"} {
		if m := Open(read(t, name), false); !m.Security.Signed || !plan(m) || m.From.Email != "priya@harbour.example" || m.Subject == "" {
			t.Errorf("%s: %+v %q", name, m.Security, m.Text)
		}
	}
	for _, name := range []string{"encrypted", "both"} {
		if m := Open(read(t, name), false); !m.Security.Encrypted || m.Security.Problem == "" || plan(m) {
			t.Errorf("%s: %+v", name, m.Security)
		}
	}
	if m := (&mail.Message{Text: "x"}); Open(m, true) != m {
		t.Error("an ordinary email was changed")
	}
}

// TestFromOutlook checks the two forms in which Outlook keeps signed emails in its own files.
func TestFromOutlook(t *testing.T) {
	entity := read(t, "detached").SignedSource()
	var p7m bytes.Buffer
	if err := read(t, "opaque").Attachments[0].Save(&p7m); err != nil {
		t.Fatal(err)
	}
	for class, data := range map[string][]byte{"IPM.Note.SMIME.MultipartSigned": entity, "IPM.Note.SMIME": p7m.Bytes()} {
		eml := &mail.Message{Class: class, Subject: "x", Attachments: []*mail.Attachment{mail.NewAttachment("smime.p7m", "", data)}}
		if m := Open(eml, false); !plan(m) {
			t.Errorf("%s: %+v", class, m)
		}
	}
}

func FuzzOpen(f *testing.F) {
	for _, name := range []string{"detached", "opaque", "encrypted"} {
		b, err := os.ReadFile("../../testdata/smime/" + name + ".eml")
		if err != nil {
			f.Fatal(err)
		}
		f.Add(b)
		if m, _ := mail.Parse(b); len(m.Attachments) > 0 {
			p, _ := m.Attachments[0].Bytes(1 << 20)
			f.Add(p)
		}
	}
	f.Add(bytes.Repeat([]byte{0x24, 0x80}, 5000))
	f.Fuzz(func(t *testing.T, b []byte) {
		cms(b)
		octets(b, 0)
		splitSigned(b)
		if m, err := mail.Parse(b); err == nil {
			Open(m, false)
		}
	})
}
