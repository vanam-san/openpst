package mail

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"strings"
	"testing"
	"time"

	m "github.com/nlink-jp/mailparse/msgtest"

	"github.com/vanam-san/openpst/internal/pst"
)

func parsed(t *testing.T, b []byte) *Message {
	t.Helper()
	got, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestItemsAsMSG saves contacts and calendar items as MSG files, and reads everything back.
func TestItemsAsMSG(t *testing.T) {
	seen := map[string]bool{}
	for _, name := range []string{"outlook-password.pst", "ansi.pst"} {
		f, err := pst.Open("../../testdata/samples/" + name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		for _, ref := range f.Contents().Messages {
			raw, err := f.Read(ref)
			if err != nil {
				t.Fatal(err)
			}
			if Kind(raw.Class) == "" {
				continue
			}
			want := FromPST(raw)
			var b bytes.Buffer
			if err := want.WriteMSG(&b); err != nil {
				t.Fatal(err)
			}
			got := parsed(t, b.Bytes())
			seen[got.Kind] = true
			if got.Kind != want.Kind || got.Class != want.Class || !reflect.DeepEqual(got.Details, want.Details) || !got.Date.Equal(want.Date) || len(got.Problems) > 0 {
				t.Errorf("%s: got %q %q %v %v, want %q %q %v", want.Subject, got.Kind, got.Details, got.Date, got.Problems, want.Kind, want.Details, want.Date)
			}
			if len(got.People) != len(want.People) {
				t.Errorf("%s: %d people, want %d", want.Subject, len(got.People), len(want.People))
			}
			// Every stored value is there, apart from those that belong to the mailbox.
			have := map[string]string{}
			for _, p := range got.AllProperties() {
				have[p.Name+p.Tag[6:]] = p.Value
			}
			for _, p := range raw.Raw() {
				if notCopied[p.Tag] || p.Tag >= 0x6700 && p.Tag < 0x7C00 || p.Tag == 0x340D || p.Type == 0x000A {
					continue
				}
				found := false
				for _, q := range want.raw.Export() {
					if q.Tag[:6] == "0x"+hex4(p.Tag) {
						_, found = have[q.Name+q.Tag[6:]]
						if !found { // texts become Unicode
							_, found = have[q.Name+strings.Replace(q.Tag[6:], "01E", "01F", 1)]
						}
					}
				}
				if !found {
					t.Errorf("%s: lost 0x%04X type 0x%04X %+v", want.Subject, p.Tag, p.Type, p.Name)
				}
			}
			// A copy of the copy holds the same.
			var again bytes.Buffer
			if err := got.WriteMSG(&again); err != nil {
				t.Fatal(err)
			}
			if third := parsed(t, again.Bytes()); !reflect.DeepEqual(third.Details, want.Details) || len(third.Properties) != len(got.Properties) {
				t.Errorf("%s: a second copy has %d properties, not %d", want.Subject, len(third.Properties), len(got.Properties))
			}
		}
	}
	if !seen["contact"] || !seen["event"] {
		t.Error("only saw", seen)
	}
}

func hex4(n uint16) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{digits[n>>12], digits[n>>8&15], digits[n>>4&15], digits[n&15]})
}

// TestMSGFromElsewhere reads files that OpenPST did not write.
func TestMSGFromElsewhere(t *testing.T) {
	changed := time.Date(2021, 2, 3, 4, 5, 6, 0, time.UTC)
	deep := m.Embedded([]m.Prop{m.P(0x001A, "IPM.Contact"), m.P(0x3001, "Ada Berg"), m.P(0x3A16, "Berg Boats")})
	inner := m.Embedded([]m.Prop{m.P(0x001A, "IPM.Note"), m.P(0x0037, "Inner"), m.P(0x1000, "Inner text")},
		m.Attachment(0, []m.Prop{m.P(0x3705, 5), m.P(0x3001, "Ada Berg")}, deep))
	b := m.Message([]m.Prop{
		m.P(0x001A, "IPM.Note"), m.P(0x3FFD, 1251), m.P(0x0037, m.String8("\xCF\xF0\xE8\xE2\xE5\xF2")), m.P(0x1000, m.String8("\xCC\xE8\xF0")),
		m.P(0x0C1A, "Priya Nair"), m.P(0x0C1F, "/O=NORTHGATE/CN=PRIYA"),
		m.P(0x007D, "From: Priya Nair <priya@northgate.example>\r\nTo: Tom <tom@harrow.example>\r\nMessage-ID: <1@northgate.example>\r\n"),
	},
		m.Recipient(0, m.P(0x0C15, 1), m.P(0x3001, "Tom"), m.P(0x3003, "/O=HARROW/CN=TOM")),
		m.Attachment(1, []m.Prop{m.P(0x3705, 5), m.P(0x3001, "Inner")}, inner),
		m.Attachment(0, []m.Prop{m.P(0x3705, 1), m.P(0x3707, "notes.txt"), m.P(0x3701, []byte("notes")), m.P(0x3008, changed)}),
		m.Attachment(2, []m.Prop{m.P(0x3705, 4), m.P(0x3707, "plan.docx"), m.P(0x3708, `\\server\plan.docx`)}),
		m.Attachment(3, []m.Prop{m.P(0x3705, 6), m.P(0x3001, "Drawing")}, m.Dir("__substg1.0_3701000D", m.Stream("CONTENTS", []byte("x")))),
	)
	got := parsed(t, b)
	if got.Subject != "Привет" || got.Text != "Мир" || got.MessageID != "<1@northgate.example>" {
		t.Errorf("%q %q %q", got.Subject, got.Text, got.MessageID)
	}
	if got.From != (Address{"Priya Nair", "priya@northgate.example"}) || len(got.To) != 1 || got.To[0].Email != "tom@harrow.example" {
		t.Errorf("from %v to %v", got.From, got.To)
	}
	if len(got.Attachments) != 4 {
		t.Fatal(len(got.Attachments))
	}
	if a := got.Attachments[0]; a.Name != "notes.txt" || !a.Modified.Equal(changed) || len(a.Properties) != 4 {
		t.Errorf("%+v", a)
	}
	in := got.Attachments[1].Message
	if in == nil || in.Text != "Inner text" || len(in.Attachments) != 1 || in.Attachments[0].Message == nil {
		t.Fatalf("%+v", in)
	}
	if c := in.Attachments[0].Message; c.Kind != "contact" || len(c.Details) != 2 || c.Subject != "Ada Berg" {
		t.Errorf("%+v", c)
	}
	if got.Attachments[2].Link != `\\server\plan.docx` {
		t.Errorf("%+v", got.Attachments[2])
	}
	if err := got.Attachments[3].Save(&bytes.Buffer{}); err == nil || len(got.Problems) != 1 {
		t.Error("an object that was left out is not mentioned", err, got.Problems)
	}
}

func TestDamagedMSG(t *testing.T) {
	props := []m.Prop{m.P(0x001A, "IPM.Note"), m.P(0x0037, "Cut"), m.P(0x1000, strings.Repeat("text ", 2000))}
	good := m.Message(props)
	if p := parsed(t, good).Problems; len(p) != 0 {
		t.Error(p)
	}
	if got := parsed(t, good[:len(good)-6000]); len(got.Problems) == 0 {
		t.Error("a file that was cut off seems whole")
	}
	var left []*m.Node // the list still says there is a text
	for _, n := range m.Object(m.HeaderTopLevel, props) {
		if n.Name != "__substg1.0_1000001F" {
			left = append(left, n)
		}
	}
	b, _ := m.Build(3, left...)
	if got := parsed(t, b); len(got.Problems) == 0 || got.Subject != "Cut" {
		t.Error("a missing text is not mentioned", got.Problems)
	}
	// Emails inside each other without end.
	nested := m.Embedded([]m.Prop{m.P(0x0037, "last")})
	for range 30 {
		nested = m.Embedded([]m.Prop{m.P(0x0037, "x")}, m.Attachment(0, []m.Prop{m.P(0x3705, 5)}, nested))
	}
	if got := parsed(t, m.Message(props, m.Attachment(0, []m.Prop{m.P(0x3705, 5)}, nested))); got.Attachments[0].Message == nil {
		t.Error("lost the first ones")
	}
	// An old Office file has the same container.
	b, _ = m.Build(3, m.Stream("WordDocument", []byte("x")))
	if parseMSG(b) != nil {
		t.Error("took a document for an email")
	}
}

func winmail(damage bool) []byte {
	b := m.TNEF(m.TNEFAttr(m.LevelMessage, m.AttSubject, []byte("Harbour plan\x00")), m.TNEFAttr(m.LevelMessage, m.AttBody, []byte("The plan is attached.\x00")),
		m.TNEFAttr(m.LevelAttachment, m.AttAttachRendData, make([]byte, 14)), m.TNEFAttr(m.LevelAttachment, m.AttAttachTitle, []byte("plan.txt\x00")),
		m.TNEFAttr(m.LevelAttachment, m.AttAttachData, []byte("the plan")))
	if damage {
		return b[:len(b)-5]
	}
	return b
}

func eml(headers, kind, body string) []byte {
	return []byte("Subject: x\r\n" + headers + "MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nx\r\n--b\r\n" +
		kind + "\r\n\r\n" + body + "\r\n--b--\r\n")
}

func TestDamageAndNotices(t *testing.T) {
	file := "Content-Type: application/octet-stream; name=a.bin\r\nContent-Transfer-Encoding: base64"
	from := "From: Ada <ada@x.example>\r\n"
	for name, c := range map[string]struct {
		b                 []byte
		problems, notices int
	}{
		"whole":        {eml(from, file, "aGVsbG8="), 0, 0},
		"no padding":   {eml(from, file, "aGVsbG8"), 0, 0},
		"bad base64":   {eml(from, file, "aGV\x01\x02sbG8="), 1, 0},
		"two senders":  {eml(from+"From: Bo <bo@y.example>\r\n", file, "aGVsbG8="), 0, 1},
		"list":         {eml(from+"Sender: list@z.example\r\n", file, "aGVsbG8="), 0, 0},
		"good winmail": {winmail(false), 0, 0},
		"cut winmail":  {winmail(true), 1, 0},
	} {
		got := parsed(t, c.b)
		if (len(got.Problems) > 0) != (c.problems > 0) || len(got.Notices) != c.notices {
			t.Errorf("%s: problems %q, notices %q", name, got.Problems, got.Notices)
		}
	}
	two := parsed(t, eml(from+"From: Bo <bo@y.example>\r\n", file, "aGVsbG8=")).Notices[0]
	if !strings.Contains(two, "Ada <ada@x.example> is shown") || !strings.Contains(two, "Bo <bo@y.example>") {
		t.Error(two)
	}
}

func TestSenderNotices(t *testing.T) {
	header := func(from string) m.Prop { return m.P(0x007D, "Received: x\r\nFrom: "+from+"\r\nSubject: x\r\n") }
	sender, sentFor := m.P(0x5D01, "helper@x.example"), m.P(0x5D02, "ada@x.example")
	for name, c := range map[string]struct {
		props []m.Prop
		want  int
	}{
		"same":            {[]m.Prop{m.P(0x5D01, "ADA@x.example"), header("Ada\r\n <ada@x.example>")}, 0},
		"for someone":     {[]m.Prop{sender, sentFor, header("ada@x.example")}, 0},
		"different":       {[]m.Prop{m.P(0x0C1A, "Ada"), sentFor, header("Bo <bo@evil.example>")}, 1},
		"inside only":     {[]m.Prop{m.P(0x0C1F, "/O=X/CN=ADA"), header("ada@x.example")}, 0},
		"no headers":      {[]m.Prop{sender}, 0},
		"no From":         {[]m.Prop{sender, m.P(0x007D, "Subject: x\r\n")}, 0},
		"unreadable From": {[]m.Prop{sender, header("<<>>")}, 0},
	} {
		if got := parsed(t, m.Message(append(c.props, m.P(0x001A, "IPM.Note")))); len(got.Notices) != c.want || len(got.Problems) > 0 {
			t.Errorf("%s: %q %q", name, got.Notices, got.Problems)
		}
	}
}

func TestWriteText(t *testing.T) {
	x := &Message{Kind: "email", Subject: "Boats\r\nBcc: x", From: Address{"Ada", "ada@x.example"}, To: []Address{{"", "bo@y.example"}}, Date: time.Date(2024, 5, 6, 12, 0, 0, 0, time.Local),
		HTML: "<p>One</p><p>Two é</p><script>no</script>", Attachments: []*Attachment{{Name: "a.pdf"}, {Name: "logo.png", Hidden: true}}}
	var b strings.Builder
	if err := x.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	if want := "\uFEFFSubject: Boats Bcc: x\r\nFrom: Ada <ada@x.example>\r\nTo: bo@y.example\r\nDate: 6 May 2024, 12:00\r\nAttachments: a.pdf\r\n\r\nOne\r\nTwo é\r\n"; b.String() != want {
		t.Errorf("%q", b.String())
	}
	b.Reset()
	c := &Message{Kind: "contact", Subject: "Ada Berg", Details: []Field{{"Company", "Berg Boats"}}, Text: "a\nb\r\n"}
	if c.WriteText(&b); b.String() != "\uFEFFSubject: Ada Berg\r\nCompany: Berg Boats\r\n\r\na\r\nb\r\n" {
		t.Errorf("%q", b.String())
	}
	if x.WriteText(failing{}) == nil {
		t.Error("a full disk went unnoticed")
	}
}

// FuzzMSG changes a MSG file anywhere, and reads all of it.
func FuzzMSG(f *testing.F) {
	small := m.Message([]m.Prop{m.P(0x001A, "IPM.Contact"), m.P(0x0037, "Ada"), m.P(0x1000, "text"), m.P(0x1013, []byte("<p>x</p>")), m.P(0x0039, time.Unix(1e9, 0))},
		m.Recipient(0, m.P(0x0C15, 1), m.P(0x3001, "Tom")),
		m.Attachment(0, []m.Prop{m.P(0x3705, 1), m.P(0x3707, "a.txt"), m.P(0x3701, bytes.Repeat([]byte("a"), 5000))}),
		m.Attachment(1, []m.Prop{m.P(0x3705, 5)}, m.Embedded([]m.Prop{m.P(0x0037, "Inner")})))
	source, err := pst.Open("../../testdata/samples/outlook-password.pst")
	if err != nil {
		f.Fatal(err)
	}
	seeds := [][]byte{small}
	for _, ref := range source.Contents().Messages { // these have named properties and lists
		if raw, err := source.Read(ref); err == nil && len(seeds) < 3 {
			var b bytes.Buffer
			FromPST(raw).WriteMSG(&b)
			seeds = append(seeds, b.Bytes())
		}
	}
	source.Close()
	for i, s := range seeds {
		for at := 0; at < len(s); at += 509 {
			f.Add(uint8(i), uint32(at), []byte{0xFF, 1})
		}
	}
	f.Fuzz(func(t *testing.T, which uint8, at uint32, change []byte) {
		data := bytes.Clone(seeds[int(which)%len(seeds)])
		copy(data[int(at)%len(data):], change)
		slow := time.AfterFunc(5*time.Second, func() { panic("reading took too long") })
		defer slow.Stop()
		got, err := Parse(data)
		if err != nil {
			return
		}
		got.AllProperties()
		got.SafeHTML()
		var n counter
		got.WriteMSG(&n)
		if n > counter(20*len(data)+1<<20) {
			t.Fatalf("%d bytes became %d", len(data), n)
		}
		got.WriteEML(&n)
		got.WriteText(&n)
	})
}

func TestNamesRoundTrip(t *testing.T) {
	parts := [][]byte{[]byte("a"), nil, []byte("bcd")}
	if got := pst.Split(pst.Join(parts)); len(got) != 3 || string(got[2]) != "bcd" || len(got[1]) != 0 {
		t.Errorf("%q", got)
	}
	bad := binary.LittleEndian.AppendUint32(nil, 1<<31)
	if len(pst.Names(nil, append(bad, 1, 0, 0, 0), nil)) != 0 {
		t.Error("a name from nowhere")
	}
}
