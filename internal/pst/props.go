package pst

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	typeCurrency = 0x0006
	typeAppTime  = 0x0007
	typeError    = 0x000A
	typeGUID     = 0x0048
	typeServerID = 0x00FB
	multi        = 0x1000 // added to a type for a list of values
)

// Property is one stored value, formatted for display.
type Property struct {
	Tag   string // property id and type in hexadecimal
	Name  string
	Group string
	About string // what the property is for
	Value string
}

// Raw is one stored value for copying to another file. Texts are always UTF-16.
type Raw struct {
	Tag, Type uint16
	Name      PropName // for tags of 0x8000 and up
	Value     []byte
}

// Properties lists everything stored with the message.
func (m *Message) Properties() []Property { return m.p.properties(display) }

// Export lists the same with long values in full.
func (m *Message) Export() []Property { return m.p.properties(1 << 20) }

// Raw returns every value stored with the message.
func (m *Message) Raw() []Raw { return m.p.raws() }

// Properties lists everything stored with the attachment.
func (a *Attachment) Properties() []Property {
	if a.p == nil {
		return nil
	}
	return a.p.properties(display)
}

// Raw returns every value stored with the attachment, except its contents.
func (a *Attachment) Raw() []Raw {
	if a.p == nil {
		return nil
	}
	return a.p.raws(0x3701)
}

// Properties lists everything stored with the recipient.
func (r Recipient) Properties() []Property {
	if r.p != nil {
		return r.p.properties(display)
	}
	var out []Property
	if r.row.t == nil {
		return nil
	}
	for _, c := range r.row.t.cols {
		b, typ, err := r.row.cell(c.tag)
		if err != nil || typ == 0 || c.tag == 0x67F2 || c.tag == 0x67F3 {
			continue
		}
		out = append(out, r.row.t.f.describe(c.tag, typ, b, r.row.t.codepage, display))
	}
	return out
}

// Raw returns every value stored with the recipient.
func (r Recipient) Raw() []Raw {
	if r.p != nil {
		return r.p.raws()
	}
	var out []Raw
	if r.row.t == nil {
		return nil
	}
	for _, c := range r.row.t.cols {
		if b, typ, err := r.row.cell(c.tag); err == nil && typ != 0 && c.tag < 0x6700 {
			out = append(out, Raw{Tag: c.tag, Type: typ, Value: b}.unicode(r.row.t.codepage))
		}
	}
	return out
}

// FolderProperties lists everything stored with a folder.
func (f *File) FolderProperties(id NID) ([]Property, error) {
	p, err := f.nodeProps(id)
	if err != nil {
		return nil, err
	}
	return p.properties(display), nil
}

// Properties lists everything stored about the file itself.
func (f *File) Properties() []Property { return f.store.properties(display) }

// Str, Num and Time return one value of an item.
func (m *Message) Str(tag uint16) string { return m.p.str(tag) }
func (m *Message) Num(tag uint16) (int64, bool) {
	if v, ok := m.p.get(tag); ok && v.typ == typeFloat64 {
		if b, err := m.p.value(v.ref()); err == nil && len(b) >= 8 {
			return int64(math.Round(math.Float64frombits(binary.LittleEndian.Uint64(b)) * 100)), true // a share, as a percentage
		}
	}
	return m.p.int(tag)
}
func (m *Message) Time(tag uint16) time.Time {
	if v, ok := m.p.get(tag); ok && v.typ == typeTime {
		if b, err := m.p.value(v.ref()); err == nil {
			return anyTime(b)
		}
	}
	return time.Time{}
}

// Texts returns a value that is a list of texts.
func (m *Message) Texts(tag uint16) []string {
	v, ok := m.p.get(tag)
	if !ok || v.typ != multi|typeString && v.typ != multi|typeString8 {
		return nil
	}
	b, err := m.p.value(v.ref())
	if err != nil {
		return nil
	}
	var out []string
	for _, s := range Split(b) {
		out = append(out, decodeText(v.typ&^multi, s, m.p.page))
	}
	return out
}

// Blobs returns a value that is a list of binary values.
func (m *Message) Blobs(tag uint16) [][]byte {
	if v, ok := m.p.get(tag); ok && v.typ == multi|typeBinary {
		if b, err := m.p.value(v.ref()); err == nil {
			return Split(b)
		}
	}
	return nil
}

// Tag returns the number the message's file uses for a named property, or 0.
func (m *Message) Tag(set Set, id uint32) uint16 { return m.tag(PropName{Set: set, ID: id}) }

// TextTag is like Tag for a property named by a text.
func (m *Message) TextTag(set Set, name string) uint16 {
	return m.tag(PropName{Set: set, Text: name})
}

func (m *Message) tag(n PropName) uint16 {
	if m.p == nil || m.p.heap == nil {
		return 0
	}
	return m.p.f.tag(n)
}

// Split takes a stored list of texts or binary values apart.
func Split(b []byte) [][]byte {
	le := binary.LittleEndian
	if len(b) < 4 {
		return nil
	}
	n := int64(le.Uint32(b))
	if 4+n*4 > int64(len(b)) {
		return nil
	}
	out := make([][]byte, 0, n)
	for i := range n {
		from, to := int64(le.Uint32(b[4+i*4:])), int64(len(b))
		if i+1 < n {
			to = int64(le.Uint32(b[8+i*4:]))
		}
		if from < 4+n*4 || from > to || to > int64(len(b)) {
			return out
		}
		out = append(out, b[from:to])
	}
	return out
}

func (p *props) raws(skip ...uint16) []Raw {
	out := make([]Raw, 0, len(p.list))
next:
	for _, v := range p.list {
		for _, s := range skip {
			if v.tag == s {
				continue next
			}
		}
		r := Raw{Tag: v.tag, Type: v.typ}
		if v.tag >= 0x8000 {
			name, ok := p.f.name(v.tag)
			if !ok {
				continue
			}
			r.Name = name
		}
		b, err := p.stored(v)
		if err != nil && !isPartial(err) {
			continue
		}
		r.Value = b
		out = append(out, r.unicode(p.page))
	}
	return out
}

func (r Raw) unicode(codepage uint32) Raw {
	switch r.Type {
	case typeString8:
		r.Type, r.Value = typeString, UTF16(Decode(r.Value, codepage))
	case multi | typeString8:
		parts := Split(r.Value)
		head := binary.LittleEndian.AppendUint32(nil, uint32(len(parts)))
		var rest []byte
		for _, s := range parts {
			head = binary.LittleEndian.AppendUint32(head, uint32(4+4*len(parts)+len(rest)))
			rest = append(rest, UTF16(Decode(s, codepage))...)
		}
		r.Type, r.Value = multi|typeString, append(head, rest...)
	}
	return r
}

// stored returns a value's bytes, wherever they are.
func (p *props) stored(v prop) ([]byte, error) {
	switch v.typ {
	case typeInt16, typeInt32, typeBool, typeFloat32, typeError:
		return v.raw[:], nil
	}
	return p.value(v.ref())
}

const display = 200 // characters of a value shown on screen

func (p *props) properties(limit int) []Property {
	out := make([]Property, 0, len(p.list))
	for _, v := range p.list {
		if t := v.typ &^ multi; t == typeBinary || t == typeObject || v.typ == typeString || v.typ == typeString8 {
			// Long values are not read only to show their length.
			if n := p.size(v.tag); t == typeBinary || t == typeObject || n > maxShown && limit == display {
				d := p.f.describe(v.tag, v.typ, nil, p.page, limit)
				d.Value = plural(n, "byte")
				out = append(out, d)
				continue
			}
		}
		b, err := p.stored(v)
		d := p.f.describe(v.tag, v.typ, b, p.page, limit)
		if err != nil && !isPartial(err) {
			d.Value = "Can't be read"
		}
		out = append(out, d)
	}
	return out
}

const maxShown = 1 << 20

func plural(n int64, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

// describe names a value and formats it.
func (f *File) describe(tag, typ uint16, b []byte, codepage uint32, limit int) Property {
	p := Property{Tag: fmt.Sprintf("0x%04X%04X", tag, typ), Value: format(tag, typ, b, codepage, limit)}
	k, ok := known[tag]
	if tag >= 0x8000 {
		k = meaning{}
		if n, named := f.name(tag); named {
			if k, ok = knownNames[PropName{n.Set, n.ID, strings.ToLower(n.Text)}]; !ok {
				k = meaning{name: n.Text, group: "Other"}
				if n.Text == "" {
					k.name = fmt.Sprintf("Named property 0x%04X", n.ID)
				}
			}
		}
	}
	p.Name, p.Group, p.About = k.name, k.group, k.about
	if p.Group == "" {
		p.Group = "Other"
	}
	return p
}

func format(tag, typ uint16, b []byte, codepage uint32, limit int) string {
	le := binary.LittleEndian
	cut := func(s string) string {
		if len(s) <= limit {
			return s
		}
		if r := []rune(s); len(r) > limit {
			return string(r[:limit]) + "…"
		}
		return s
	}
	if typ&multi != 0 && typ != typeError {
		base := typ &^ multi
		var parts []string
		switch base {
		case typeString, typeString8:
			for _, s := range Split(b) {
				if parts = append(parts, decodeText(base, s, codepage)); len(parts) == 100 {
					break
				}
			}
			return cut(strings.Join(parts, "; "))
		case typeInt16, typeInt32, typeInt64, typeTime, typeFloat64:
			size := map[uint16]int{typeInt16: 2, typeInt32: 4}[base]
			if size == 0 {
				size = 8
			}
			for ; len(b) >= size && len(parts) < 100; b = b[size:] {
				parts = append(parts, format(0, base, b[:size], codepage, limit))
			}
			return cut(strings.Join(parts, "; "))
		}
		return "Not shown"
	}
	need := func(n int) bool { return len(b) >= n }
	switch typ {
	case typeInt16:
		if need(2) {
			return fmt.Sprint(int16(le.Uint16(b)))
		}
	case typeInt32:
		if need(4) {
			return number(tag, int32(le.Uint32(b)))
		}
	case typeInt64:
		if need(8) {
			return fmt.Sprint(int64(le.Uint64(b)))
		}
	case typeCurrency:
		if need(8) {
			return fmt.Sprintf("%.4f", float64(int64(le.Uint64(b)))/10000)
		}
	case typeFloat32:
		if need(4) {
			return fmt.Sprint(math.Float32frombits(le.Uint32(b)))
		}
	case typeFloat64, typeAppTime:
		if need(8) {
			return fmt.Sprint(math.Float64frombits(le.Uint64(b)))
		}
	case typeBool:
		if need(1) {
			if b[0] != 0 {
				return "Yes"
			}
			return "No"
		}
	case typeTime:
		if t := anyTime(b); !t.IsZero() {
			return t.Format("2006-01-02 15:04:05 UTC")
		}
		return "None"
	case typeString, typeString8:
		s := decodeText(typ, b, codepage)
		if tag == 0x0037 {
			s = cleanSubject(s)
		}
		return cut(s)
	case typeGUID:
		if need(16) {
			return fmt.Sprintf("{%08X-%04X-%04X-%X-%X}", le.Uint32(b), le.Uint16(b[4:]), le.Uint16(b[6:]), b[8:10], b[10:16])
		}
	case typeBinary, typeObject, typeServerID:
		return plural(int64(len(b)), "byte")
	}
	return "Not shown"
}

// number explains numbers that stand for something.
func number(tag uint16, n int32) string {
	pick := func(words ...string) string {
		if n >= 0 && int(n) < len(words) {
			return words[n]
		}
		return fmt.Sprint(n)
	}
	switch tag {
	case 0x0017:
		return pick("Low", "Normal", "High")
	case 0x0036:
		return pick("Normal", "Personal", "Private", "Confidential")
	case 0x0026:
		return map[int32]string{-1: "Low", 0: "Normal", 1: "Urgent"}[n]
	case 0x0C15:
		return map[int32]string{0: "Sender", 1: "To", 2: "Cc", 3: "Bcc"}[n&0xf]
	case 0x3705:
		return pick("None", "Stored in the email", "Linked file", "Linked file", "Linked file", "Attached email", "Embedded object", "Cloud file")
	case 0x1090:
		return pick("Not flagged", "Completed", "Flagged")
	case 0x0E07:
		var on []string
		for bit, word := range []string{"Read", "Unmodified", "Submitted", "Unsent", "Has attachments", "From me", "Hidden", "Resend", "Read receipt requested", "Unread receipt requested", "Read at least once"} {
			if n&(1<<bit) != 0 {
				on = append(on, word)
			}
		}
		if len(on) == 0 {
			return "Unread"
		}
		return strings.Join(on, ", ")
	}
	return fmt.Sprint(n)
}

type meaning struct{ name, group, about string }
