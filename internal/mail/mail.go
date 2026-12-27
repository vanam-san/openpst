// Package mail turns emails from PST, MSG and EML files into one form the app can index and show.
package mail

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nlink-jp/mailparse"

	"github.com/vanam-san/openpst/internal/pst"
)

type Address struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (a Address) String() string {
	switch {
	case a.Name == "" || a.Name == a.Email:
		return a.Email
	case a.Email == "":
		return a.Name
	}
	return a.Name + " <" + a.Email + ">"
}

type Property struct {
	Tag   string `json:"tag"`
	Name  string `json:"name"`
	Group string `json:"group"`
	About string `json:"about"` // what the property is for
	Value string `json:"value"`
}

// Person is a sender or recipient with everything known about them.
type Person struct {
	Role       string     `json:"role"`
	Name       string     `json:"name"`
	Email      string     `json:"email"`
	Properties []Property `json:"properties"`
}

type Message struct {
	Kind                      string  // see Kind
	Details                   []Field // what a contact, appointment or task holds besides its text
	People                    []Person
	Unread                    bool
	Security                  *Security // set for signed and encrypted emails
	Class, Subject, MessageID string
	From                      Address
	To, Cc, Bcc               []Address
	Date                      time.Time
	Size                      int64
	Headers                   string
	Text, HTML                string

	raw *pst.Message // where the email came from, if that was an Outlook data file
	rtf []byte       // compressed rich text, when that is what the sender wrote

	signed      []byte // see SignedSource
	Attachments []*Attachment
	Properties  []Property
	Problems    []string // parts that could not be read
	Notices     []string // what may be misleading about the sender
}

// Attachment is a file attached to an email.
type Attachment struct {
	Name, MIME, ContentID string
	Size                  int64
	Inline                bool      // shown inside the message instead of in the attachment list
	Hidden                bool      // Outlook does not list it
	Link                  string    // where the file is, when the message holds only a link to it
	Modified              time.Time // when the file was last changed, if that was stored
	Message               *Message  // the email, when one is attached instead of a file
	Properties            []Property
	save                  func(io.Writer) error
	raw                   *pst.Attachment
}

// PartialError means everything was written, except for attachments that could not be read.
type PartialError struct{ Names []string }

func (e *PartialError) Error() string {
	return "part of these attachments could not be read: " + strings.Join(e.Names, ", ")
}

// NewAttachment makes an attachment from data in memory.
func NewAttachment(name, mime string, data []byte) *Attachment {
	return &Attachment{Name: name, MIME: mime, Size: int64(len(data)), save: func(w io.Writer) error { _, err := w.Write(data); return err }}
}

// Save writes the attachment's contents to w.
func (a *Attachment) Save(w io.Writer) error { return a.save(w) }

var errTooLarge = errors.New("the attachment is too large to preview")

// Bytes returns the contents, or an error when there are more than limit bytes.
func (a *Attachment) Bytes(limit int) ([]byte, error) {
	w := &limitedBuffer{limit: limit}
	var partial *PartialError
	if err := a.save(w); err != nil && !errors.As(err, &partial) {
		return nil, err
	}
	return w.Buffer.Bytes(), nil
}

type limitedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		return 0, errTooLarge
	}
	return b.Buffer.Write(p)
}

// FromPST converts a message read from a PST.
func FromPST(m *pst.Message) *Message {
	out := &Message{
		Kind: Kind(m.Class), Class: m.Class, Subject: m.Subject, MessageID: m.MessageID, Size: m.Size, Headers: m.Headers,
		From: Address{m.SenderName, m.SenderEmail}, Date: m.Sent, Text: m.Text, Unread: m.Flags&1 == 0,
	}
	if out.Date.IsZero() {
		out.Date = m.Received
	}
	out.raw = m
	out.Details = details(out, m)
	out.People = senders(m)
	for _, r := range m.Recipients {
		a := Address{r.Name, r.Email}
		out.People = append(out.People, Person{Role: role(r.Kind), Name: r.Name, Email: r.Email, Properties: properties(r.Properties())})
		switch r.Kind {
		case pst.Cc:
			out.Cc = append(out.Cc, a)
		case pst.Bcc:
			out.Bcc = append(out.Bcc, a)
		default:
			out.To = append(out.To, a)
		}
	}
	for _, err := range m.Problems {
		out.Problems = append(out.Problems, err.Error())
	}
	if len(m.HTML) > 0 {
		out.HTML = decodeHTML(m.HTML, m.HTMLCodepage)
	}
	out.rtf = m.RTF
	if out.HTML == "" && len(m.RTF) > 0 {
		html, text := fromRTF(m.RTF)
		out.HTML = html
		if out.Text == "" {
			out.Text = text
		}
	}
	for _, a := range m.Attachments {
		if a.Message != nil {
			inner := FromPST(a.Message)
			inner.Properties = Properties(a.Message)
			e := attachedEmail(a.Name, inner, a.Size)
			e.Properties, e.raw, e.Hidden = properties(a.Properties()), a, a.Hidden
			e.Modified = a.Modified
			out.Attachments = append(out.Attachments, e)
			continue
		}
		out.Attachments = append(out.Attachments, &Attachment{
			Name: a.Name, MIME: a.MIME, ContentID: a.ContentID, Size: a.Size, Hidden: a.Hidden, Link: a.Link, Modified: a.Modified,
			Properties: properties(a.Properties()), save: a.Save, raw: a,
		})
	}
	out.Notices = senderNotices(out, m)
	out.finish()
	return out
}

func properties(list []pst.Property) []Property {
	out := make([]Property, 0, len(list))
	for _, p := range list {
		out = append(out, Property(p))
	}
	return out
}

// Properties returns the stored values of a PST message for the Properties tab.
func Properties(m *pst.Message) []Property { return properties(m.Properties()) }

func role(kind int) string {
	switch kind {
	case pst.Cc:
		return "Cc"
	case pst.Bcc:
		return "Bcc"
	}
	return "To"
}

// senders lists who sent and received a message, which can involve people on behalf of others.
func senders(m *pst.Message) []Person {
	var out []Person
	add := func(role string, name, email string) {
		if name != "" || email != "" {
			out = append(out, Person{Role: role, Name: name, Email: email, Properties: []Property{}})
		}
	}
	add("Sender", m.Str(0x0C1A), first(m.Str(0x5D01), m.Str(0x0C1F)))
	add("Sent for", m.Str(0x0042), first(m.Str(0x5D02), m.Str(0x0065)))
	add("Received by", m.Str(0x0040), first(m.Str(0x5D07), m.Str(0x0076)))
	add("Received for", m.Str(0x0044), first(m.Str(0x5D08), m.Str(0x0078)))
	return out
}

// attachedEmail presents an email attached to another one as an EML file. When the size isn't
// known, it is measured.
func attachedEmail(name string, m *Message, size int64) *Attachment {
	if name = first(name, m.Subject, "Attached email"); !strings.EqualFold(filepath.Ext(name), ".eml") {
		name += ".eml"
	}
	a := &Attachment{Name: name, MIME: "message/rfc822", Size: size, Message: m, save: m.WriteEML}
	if size <= 0 {
		var n counter
		_ = m.WriteEML(&n)
		a.Size = int64(n)
	}
	return a
}

type counter int64

func (c *counter) Write(p []byte) (int, error) { *c += counter(len(p)); return len(p), nil }

// MaxFile is the largest MSG or EML file that is read into memory.
const MaxFile = 512 << 20

// ErrNotEmail means a file is neither a MSG nor an EML email.
var ErrNotEmail = errors.New("this is not an MSG or EML email")

// ReadFile reads a single MSG or EML file.
func ReadFile(path string) (*Message, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxFile+1))
	if err != nil {
		return nil, err
	}
	return parse(b, strings.EqualFold(filepath.Ext(path), ".eml"))
}

// Parse reads a MSG or EML email from memory.
func Parse(b []byte) (*Message, error) { return parse(b, true) }

func parse(b []byte, eml bool) (*Message, error) {
	if m := parseMSG(b); m != nil {
		return m, nil
	}
	p, err := mailparse.ParseBytes(b, mailparse.Options{MaxSize: MaxFile, MaxDecoded: 2 * MaxFile, AssumeEML: eml})
	if errors.Is(err, mailparse.ErrNotMessage) {
		return nil, ErrNotEmail
	}
	if errors.Is(err, mailparse.ErrTooLarge) {
		return nil, fmt.Errorf("the file is larger than %d MB", MaxFile>>20)
	}
	if err != nil {
		return nil, err
	}
	m := fromParsed(p)
	if f, ok := p.Header.First("Content-Type"); ok {
		if kind := strings.ToLower(f.Collapsed()); strings.HasPrefix(kind, "multipart/signed") && strings.Contains(kind, "pkcs7") {
			m.signed = b
		}
	}
	return m, nil
}

// SignedSource returns the whole text of an email with a separate S/MIME signature, or nil. The
// signature is about the exact bytes.
func (m *Message) SignedSource() []byte { return m.signed }

// WithContent returns the email with the text and attachments of another one, which was inside it.
func (m *Message) WithContent(inner *Message) *Message {
	out := *m
	out.Text, out.HTML, out.Attachments, out.rtf = inner.Text, inner.HTML, inner.Attachments, nil
	out.Problems = append(slices.Clone(m.Problems), inner.Problems...)
	if out.Subject == "" {
		out.Subject = inner.Subject
	}
	return &out
}

func fromParsed(p *mailparse.Message) *Message {
	m := &Message{Kind: "email", Subject: p.Subject, MessageID: p.MessageID, Date: p.Date, Size: p.Size}
	list := func(lists []mailparse.AddressList) (out []Address) {
		for _, l := range lists {
			for _, a := range l.Mailboxes {
				out = append(out, Address{a.Name, a.Address})
			}
			if len(l.Mailboxes) == 0 && strings.TrimSpace(l.Raw) != "" {
				out = append(out, Address{Name: l.Raw})
			}
		}
		return out
	}
	if from := append(list(p.From), list(p.Sender)...); len(from) > 0 {
		m.From = from[0]
	}
	m.To, m.Cc, m.Bcc = list(p.To), list(p.Cc), list(p.Bcc)
	if len(p.From) > 1 {
		m.Notices = append(m.Notices, manySenders(m.From, list(p.From[1:])))
	}
	person := func(role string, list []Address) {
		for _, a := range list {
			m.People = append(m.People, Person{Role: role, Name: a.Name, Email: a.Email, Properties: []Property{}})
		}
	}
	person("Sender", list(p.Sender))
	person("From", list(p.From))
	person("To", m.To)
	person("Cc", m.Cc)
	person("Bcc", m.Bcc)
	var headers strings.Builder
	for _, h := range p.Header {
		fmt.Fprintf(&headers, "%s: %s\r\n", h.Name, strings.TrimSpace(h.Raw))
		m.Properties = append(m.Properties, Property{Name: h.Name, Group: "Internet headers", Value: h.Collapsed()})
	}
	m.Headers = headers.String()
	if len(p.Header) == 0 { // an email saved from Outlook that was never sent over the internet
		join := func(list []Address) string {
			var s []string
			for _, a := range list {
				s = append(s, a.String())
			}
			return strings.Join(s, "; ")
		}
		m.Properties = []Property{
			{Name: "Subject", Value: m.Subject}, {Name: "From", Value: m.From.String()}, {Name: "To", Value: join(m.To)},
			{Name: "Cc", Value: join(m.Cc)}, {Name: "Sent", Value: m.Date.UTC().Format("2006-01-02 15:04:05 UTC")},
			{Name: "Message ID", Value: m.MessageID},
		}
		for i := range m.Properties {
			m.Properties[i].Group = "Message"
		}
	}
	for _, b := range p.Bodies {
		// Rich text usually repeats another body, so it is only used when there is nothing else.
		if b.MediaType == "text/html" {
			if m.HTML == "" {
				m.HTML = b.Content
			}
		} else if m.Text == "" {
			m.Text = b.Content
		} else if b.Origin == "mime" {
			m.Text += "\r\n" + b.Content
		}
	}
	for i, a := range p.Attachments {
		if a.Message != nil && len(a.Data) == 0 {
			m.Attachments = append(m.Attachments, attachedEmail(a.Filename, fromParsed(a.Message), 0))
			continue
		}
		var inner *Message
		if a.Message != nil {
			if inner = parseMSG(a.Data); inner == nil {
				inner = fromParsed(a.Message)
			}
		}
		name := a.Filename
		if name == "" && a.Message != nil {
			name = first(a.Message.Subject, "Attached email") + ".eml"
		}
		data := a.Data
		m.Attachments = append(m.Attachments, &Attachment{
			Name: first(name, fmt.Sprintf("Attachment %d", i+1)), MIME: a.MediaType, ContentID: a.ContentID,
			Size: int64(len(data)), Message: inner,
			save: func(w io.Writer) error { _, err := w.Write(data); return err },
		})
	}
	for _, w := range p.Warnings {
		switch w.Code {
		case mailparse.WarnCFBDamaged, mailparse.WarnMSGStructure, mailparse.WarnUnsplitMultipart, mailparse.WarnPartLimit,
			mailparse.WarnDecodedLimit, mailparse.WarnNestedUnreadable, mailparse.WarnAttachmentNotExtracted, mailparse.WarnRTFDamaged,
			mailparse.WarnInvalidBase64, mailparse.WarnTNEFDamaged:
			m.Problems = append(m.Problems, w.Detail)
		}
	}
	m.finish()
	return m
}

var pictureInBody = regexp.MustCompile(`(?i)\ssrc\s*=\s*["']?\s*cid:([^"'\s>]+)`)

// finish decides which attachments are part of the message body. Only pictures the body really
// shows are left out of the list, so nothing can be hidden from the reader.
func (m *Message) finish() {
	shown := map[string]bool{}
	for _, f := range pictureInBody.FindAllStringSubmatch(m.HTML, 1000) {
		shown[contentID(f[1])] = true
	}
	room := int64(maxInline)
	for i, a := range m.Attachments {
		a.Name = CleanName(a.Name)
		if a.Name == "" {
			a.Name = fmt.Sprintf("Attachment %d", i+1)
		}
		a.Inline = a.ContentID != "" && a.Link == "" && shown[strings.ToLower(a.ContentID)] &&
			PictureType(a.Name, a.MIME) != "" && a.Size <= room
		if a.Inline {
			room -= a.Size
		}
	}
}

// contentID turns the address of a picture in the body into the id of its attachment.
func contentID(s string) string {
	if u, err := url.PathUnescape(s); err == nil {
		s = u
	}
	return strings.ToLower(s)
}

// Files returns the attachments to list.
func (m *Message) Files() []*Attachment {
	var out []*Attachment
	for _, a := range m.Attachments {
		if !a.Inline {
			out = append(out, a)
		}
	}
	return out
}

// PlainText returns the body as text, for searching and for the preview line.
func (m *Message) PlainText() string {
	if strings.TrimSpace(m.Text) != "" {
		return m.Text
	}
	return HTMLToText(m.HTML)
}

// CleanName makes a file name from an email safe to use as a name on disk.
func CleanName(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		switch {
		case r < 32 || r == 127 || strings.ContainsRune(`<>:"/\|?*`, r) || r == utf8.RuneError:
			return '_'
		case r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069 || r == 0x200E || r == 0x200F:
			return -1 // direction marks can disguise a file's real extension
		}
		return r
	}, name)
	name = strings.TrimRight(strings.TrimSpace(name), ". ")
	if r := []rune(name); len(r) > 150 {
		ext := []rune(filepath.Ext(name))
		if len(ext) > 20 {
			ext = nil
		}
		name = string(r[:150-len(ext)]) + string(ext)
	}
	base, _, _ := strings.Cut(strings.ToUpper(name), ".")
	switch strings.TrimSpace(base) {
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		name = "_" + name
	}
	return name
}

// fromRTF reads Outlook's compressed rich text. mailparse only does that for whole messages, so
// the text is wrapped in the smallest TNEF message (Outlook's "winmail.dat") that can hold it.
func fromRTF(rtf []byte) (html, text string) {
	le := binary.LittleEndian
	var body []byte
	body = le.AppendUint32(body, 1)          // one property
	body = le.AppendUint32(body, 0x10090102) // compressed rich text
	body = le.AppendUint32(body, 1)          // one value
	body = le.AppendUint32(body, uint32(len(rtf)))
	body = append(body, rtf...)
	body = append(body, make([]byte, (4-len(rtf)%4)%4)...)
	var sum uint16
	for _, b := range body {
		sum += uint16(b)
	}
	tnef := []byte{0x78, 0x9F, 0x3E, 0x22, 1, 0, 1}
	tnef = le.AppendUint32(tnef, 0x00069003) // message properties
	tnef = le.AppendUint32(tnef, uint32(len(body)))
	tnef = append(tnef, body...)
	tnef = le.AppendUint16(tnef, sum)
	m, err := mailparse.ParseTNEF(bytes.NewReader(tnef), mailparse.Options{})
	if err != nil {
		return "", ""
	}
	for _, b := range m.Bodies {
		if b.MediaType == "text/html" && html == "" {
			html = b.Content
		} else if b.MediaType != "text/html" && text == "" {
			text = b.Content
		}
	}
	return html, text
}

func first(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}
