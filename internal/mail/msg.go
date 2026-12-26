package mail

import (
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/vanam-san/openpst/internal/msg"
	"github.com/vanam-san/openpst/internal/pst"
)

// WriteMSG writes the item as an Outlook message file. Items from an Outlook data file keep all
// their properties. If some attachments can't be read, the rest is still written and the error is
// a *PartialError.
func (m *Message) WriteMSG(w io.Writer) error {
	var partial PartialError
	if err := msg.Write(w, m.item(&partial, 0)); err != nil {
		return err
	}
	if len(partial.Names) > 0 {
		return &partial
	}
	return nil
}

// notCopied are values that mean something only inside the file they were in.
var notCopied = map[uint16]bool{0x0E09: true, 0x0FF9: true, 0x0FFA: true, 0x0FFB: true, 0x0FFF: true, 0x0E05: true, 0x0E12: true, 0x0E13: true}

func (m *Message) item(partial *PartialError, depth int) msg.Item {
	if m.raw == nil {
		return m.newItem(partial, depth)
	}
	out := msg.Item{Props: []pst.Raw{msg.Text(0x0037, m.raw.Subject)}}
	for _, p := range m.raw.Raw() {
		if !notCopied[p.Tag] && (p.Tag < 0x6700 || p.Tag >= 0x7C00) {
			out.Props = append(out.Props, p)
		}
	}
	for _, r := range m.raw.Recipients {
		out.Recipients = append(out.Recipients, r.Raw())
	}
	out.Files = m.itemFiles(partial, depth)
	return out
}

func (m *Message) itemFiles(partial *PartialError, depth int) []msg.File {
	var out []msg.File
	for _, a := range m.Attachments {
		var f msg.File
		if a.Message != nil || a.Link == "" {
			method := 1
			if a.Message != nil && (a.raw != nil || !strings.HasPrefix(strings.ToLower(a.MIME), "application/")) {
				method = 5
			}
			f.Props = append(f.Props, msg.Number(0x3705, method))
			if method == 5 && depth < 20 {
				inner := a.Message.item(partial, depth+1)
				f.Message = &inner
			} else {
				f.Size = a.Size
				f.Data = func(w io.Writer) error {
					n := counting{w: w}
					err := a.Save(&n)
					if n.failed {
						return err
					}
					if err != nil || n.n != a.Size {
						partial.Names = append(partial.Names, a.Name)
					}
					return nil
				}
			}
		}
		if a.raw != nil {
			f.Props = append(f.Props, a.raw.Raw()...)
		} else {
			f.Props = append(f.Props, msg.Text(0x3001, a.Name), msg.Text(0x3707, a.Name), msg.Number(0x0E20, int(min(a.Size, 1<<31-1))))
			if a.MIME != "" {
				f.Props = append(f.Props, msg.Text(0x370E, a.MIME))
			}
			if a.ContentID != "" {
				f.Props = append(f.Props, msg.Text(0x3712, a.ContentID))
			}
			if a.Inline || a.Hidden {
				f.Props = append(f.Props, msg.Flag(0x7FFE, true))
			}
		}
		out = append(out, f)
	}
	return out
}

// newItem makes the properties for an email that did not come from an Outlook file.
func (m *Message) newItem(partial *PartialError, depth int) msg.Item {
	const read = 1
	flags := read
	if len(m.Attachments) > 0 {
		flags |= 0x10
	}
	list := []pst.Raw{
		msg.Text(0x001A, "IPM.Note"), msg.Text(0x0037, m.Subject), msg.Text(0x0070, m.Subject), msg.Number(0x0E07, flags),
		msg.Text(0x0E04, names(m.To)), msg.Text(0x0E03, names(m.Cc)), msg.Text(0x0E02, names(m.Bcc)), msg.Number(0x3FDE, 65001),
	}
	add := func(tag uint16, s string) {
		if s != "" {
			list = append(list, msg.Text(tag, s))
		}
	}
	for _, base := range [][4]uint16{{0x0C1A, 0x0C1E, 0x0C1F, 0x5D01}, {0x0042, 0x0064, 0x0065, 0x5D02}} {
		add(base[0], first(m.From.Name, m.From.Email))
		if m.From.Email != "" {
			add(base[1], "SMTP")
			add(base[2], m.From.Email)
			add(base[3], m.From.Email)
		}
	}
	add(0x007D, m.Headers)
	add(0x1035, m.MessageID)
	if m.Text != "" || m.HTML == "" {
		add(0x1000, m.Text)
	}
	if m.HTML != "" {
		list = append(list, pst.Raw{Tag: 0x1013, Type: 0x0102, Value: []byte(m.HTML)})
	}
	if !m.Date.IsZero() {
		ticks := m.Date.Sub(time.Unix(0, 0)).Nanoseconds()/100 + 116444736000000000
		for _, tag := range []uint16{0x0039, 0x0E06} {
			list = append(list, pst.Raw{Tag: tag, Type: 0x0040, Value: binary.LittleEndian.AppendUint64(nil, uint64(ticks))})
		}
	}
	out := msg.Item{Props: list, Files: m.itemFiles(partial, depth)}
	for i, people := range [][]Address{m.To, m.Cc, m.Bcc} {
		for _, a := range people {
			r := []pst.Raw{msg.Number(0x0C15, i+1), msg.Number(0x0FFE, 6), msg.Number(0x3900, 0), msg.Text(0x3001, first(a.Name, a.Email))}
			if a.Email != "" {
				r = append(r, msg.Text(0x3002, "SMTP"), msg.Text(0x3003, a.Email), msg.Text(0x39FE, a.Email))
			}
			out.Recipients = append(out.Recipients, r)
		}
	}
	return out
}

func names(list []Address) string {
	var out []string
	for _, a := range list {
		out = append(out, first(a.Name, a.Email))
	}
	return strings.Join(out, "; ")
}

// counting tells whether an error came from the file being written or from the one being read.
type counting struct {
	w      io.Writer
	n      int64
	failed bool
}

func (c *counting) Write(b []byte) (int, error) {
	n, err := c.w.Write(b)
	c.n += int64(n)
	c.failed = c.failed || err != nil
	return n, err
}

var errRTF = errors.New("the rich text is damaged")

// RichText returns the email's text as an RTF document, or nil when it has none.
func (m *Message) RichText() []byte {
	b, err := unpackRTF(m.rtf)
	if err != nil {
		return nil
	}
	return b
}

const rtfWords = `{\rtf1\ansi\mac\deff0\deftab720{\fonttbl;}{\f0\fnil \froman \fswiss \fmodern \fscript \fdecor MS Sans SerifSymbolArialTimes New RomanCourier{\colortbl\red0\green0\blue0` +
	"\r\n" + `\par \pard\plain\f0\fs20\b\i\u\tab\tx`

// unpackRTF decompresses Outlook's rich text as described in [MS-OXRTFCP].
func unpackRTF(b []byte) ([]byte, error) {
	le := binary.LittleEndian
	if len(b) < 16 {
		return nil, errRTF
	}
	size, kind := int(le.Uint32(b[4:])), le.Uint32(b[8:])
	b = b[16:]
	if kind == 0x414C454D { // "MELA": stored as it is
		return b[:min(size, len(b))], nil
	}
	if kind != 0x75465A4C || size > 10*len(b) { // "LZFu"; two bytes give at most 17
		return nil, errRTF
	}
	var window [4096]byte
	at := copy(window[:], rtfWords)
	out := make([]byte, 0, size)
	put := func(c byte) {
		out = append(out, c)
		window[at] = c
		at = (at + 1) % len(window)
	}
	for len(b) > 0 {
		control := b[0]
		b = b[1:]
		for bit := range 8 {
			if len(out) >= size {
				return out[:size], nil
			}
			if control>>bit&1 == 0 {
				if len(b) < 1 {
					return out, nil
				}
				put(b[0])
				b = b[1:]
				continue
			}
			if len(b) < 2 {
				return out, nil
			}
			ref := int(b[0])<<8 | int(b[1])
			b = b[2:]
			from := ref >> 4
			if from == at {
				return out, nil
			}
			for i := range ref&15 + 2 {
				put(window[(from+i)%len(window)])
			}
		}
	}
	return out, nil
}
