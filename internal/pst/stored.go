package pst

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// Stored is a message from somewhere else than an Outlook data file, such as a MSG file. NewMessage
// makes it work like one from a data file.
type Stored struct {
	Props      []Value
	Recipients [][]Value
	Files      []StoredFile
	Problems   []error
}

// StoredFile is an attachment of a Stored message.
type StoredFile struct {
	Props   []Value
	Message *Stored // set when an email is attached instead of a file
}

// Value is one property. Lists are in the form that data files keep them in, see Join.
type Value struct {
	Tag, Type uint16
	Size      int64
	Data      func() ([]byte, error) // called each time the value is needed
}

// Join puts texts or binary values together the way Split takes them apart.
func Join(parts [][]byte) []byte {
	out := binary.LittleEndian.AppendUint32(nil, uint32(len(parts)))
	at := 4 + 4*len(parts)
	for _, p := range parts {
		out = binary.LittleEndian.AppendUint32(out, uint32(at))
		at += len(p)
	}
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// NewMessage returns a stored message. names says what the tags of 0x8000 and up stand for.
func NewMessage(s Stored, names map[uint16]PropName) *Message {
	f := &File{}
	f.names.done, f.names.back, f.names.tags = true, names, map[PropName]uint16{}
	for tag, n := range names {
		f.names.tags[PropName{n.Set, n.ID, strings.ToLower(n.Text)}] = tag
	}
	return f.stored(s, 0)
}

func (f *File) values(list []Value, page uint32) *props {
	p := &props{heap: &heap{f: f}, memory: list, page: page}
	for i, v := range list {
		x := prop{tag: v.Tag, typ: v.Type}
		switch v.Type {
		case typeInt16, typeInt32, typeBool, typeFloat32, typeError:
			if b, err := v.Data(); err == nil {
				copy(x.raw[:], b)
			}
		default:
			binary.LittleEndian.PutUint32(x.raw[:], uint32(i))
		}
		p.list = append(p.list, x)
	}
	// Where the text code page is not stored, that of the internet text is the best guess.
	for _, tag := range []uint16{0x3FFD, 0x3FDE} {
		if v, ok := p.int(tag); ok && p.page == 0 {
			p.page = uint32(v)
		}
	}
	return p
}

var errNoData = errors.New("this attachment is an object of another app, which can't be saved")

func (f *File) stored(s Stored, page uint32) *Message {
	m := &Message{p: f.values(s.Props, page), Problems: s.Problems}
	m.fill()
	for _, r := range s.Recipients {
		p := f.values(r, m.p.page)
		kind, _ := p.int(0x0C15)
		m.Recipients = append(m.Recipients, Recipient{
			Kind: int(kind & 0xf), Name: first(p.str(0x3001), p.str(0x5FF6)), Email: smtp(p.str(0x39FE), p.str(0x3003)), p: p,
		})
	}
	for i, x := range s.Files {
		a := newAttachment(f.values(x.Props, m.p.page))
		_, data := a.p.get(0x3701)
		switch method, _ := a.p.int(0x3705); {
		case x.Message != nil:
			a.Message = f.stored(*x.Message, m.p.page)
			a.Size, _ = a.p.int(0x0E20)
		case data:
			a.Size = a.p.size(0x3701)
		case a.linked(method):
		default:
			a.missing = errNoData
			m.Problems = append(m.Problems, fmt.Errorf("attachment %d: %w", i+1, errNoData))
		}
		m.Attachments = append(m.Attachments, a)
	}
	return m
}

func (p *props) remembered(ref uint32) ([]byte, error) {
	if int64(ref) >= int64(len(p.memory)) {
		return nil, ErrDamaged
	}
	return p.memory[ref].Data()
}

// value and each read a value wherever it is.
func (p *props) value(ref uint32) ([]byte, error) {
	if p.memory != nil {
		return p.remembered(ref)
	}
	return p.heap.value(ref)
}

func (p *props) each(ref uint32, fn func([]byte) error) error {
	if p.memory == nil {
		return p.heap.each(ref, fn)
	}
	b, err := p.remembered(ref)
	if len(b) > 0 {
		if bad := fn(b); bad != nil {
			return bad
		}
	}
	return err
}
