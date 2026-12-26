package msg

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"slices"
	"strings"

	"github.com/vanam-san/openpst/internal/pst"
)

// Item is a message to write.
type Item struct {
	Props      []pst.Raw
	Recipients [][]pst.Raw
	Files      []File
}

// File is an attachment. It holds either data or another message.
type File struct {
	Props   []pst.Raw
	Size    int64
	Data    func(io.Writer) error
	Message *Item
}

const (
	typeInt32   = 0x0003
	typeObject  = 0x000D
	typeString  = 0x001F
	typeGUID    = 0x0048
	typeBinary  = 0x0102
	multi       = 0x1000
	unicodeText = 0x00040000 // the store support flag that says texts are Unicode
)

// writer collects the named properties used anywhere in the file, which are numbered together.
type writer struct {
	names map[pst.PropName]uint16
	list  []pst.PropName
}

// Write writes a message as a MSG file. When part of an attachment can't be read, the rest is
// still written and the error is returned.
func Write(w io.Writer, m Item) error {
	x := &writer{names: map[pst.PropName]uint16{}}
	root := &entry{name: "Root Entry", clsid: [16]byte{0x0B, 0x0D, 0x02, 0, 0, 0, 0, 0, 0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	x.message(root, m, 0)
	x.nameMap(root.storage("__nameid_version1.0"))
	return writeCompound(w, root)
}

func (x *writer) message(at *entry, m Item, depth int) {
	head := make([]byte, 24, 32)
	le := binary.LittleEndian
	for i, v := range []int{len(m.Recipients), len(m.Files), len(m.Recipients), len(m.Files)} {
		le.PutUint32(head[8+i*4:], uint32(v))
	}
	if depth == 0 {
		head = head[:32]
	}
	support := pst.Raw{Tag: 0x340D, Type: typeInt32, Value: le.AppendUint32(nil, unicodeText)}
	x.props(at, head, append(drop(m.Props, 0x340D), support), nil)
	for i, r := range m.Recipients {
		id := pst.Raw{Tag: 0x3000, Type: typeInt32, Value: le.AppendUint32(nil, uint32(i))}
		x.props(at.storage(fmt.Sprintf("__recip_version1.0_#%08X", i)), make([]byte, 8), append(drop(r, 0x3000), id), nil)
	}
	for i, f := range m.Files {
		s := at.storage(fmt.Sprintf("__attach_version1.0_#%08X", i))
		number := pst.Raw{Tag: 0x0E21, Type: typeInt32, Value: le.AppendUint32(nil, uint32(i))}
		props := append(drop(f.Props, 0x0E21, 0x3701), number)
		var extra []byte
		switch {
		case f.Message != nil:
			x.message(s.storage("__substg1.0_3701000D"), *f.Message, depth+1)
			extra = record(typeObject, 0x3701, 0xFFFFFFFF, 1)
		case f.Data != nil:
			s.stream("__substg1.0_37010102", f.Size, f.Data)
			extra = record(typeBinary, 0x3701, uint32(f.Size), 0)
		}
		x.props(s, make([]byte, 8), props, extra)
	}
}

func drop(list []pst.Raw, tags ...uint16) []pst.Raw {
	return slices.DeleteFunc(slices.Clone(list), func(r pst.Raw) bool { return slices.Contains(tags, r.Tag) })
}

func record(typ, tag uint16, a, b uint32) []byte {
	le := binary.LittleEndian
	out := make([]byte, 16)
	le.PutUint16(out, typ)
	le.PutUint16(out[2:], tag)
	le.PutUint32(out[4:], 6) // readable and writable
	le.PutUint32(out[8:], a)
	le.PutUint32(out[12:], b)
	return out
}

// props writes the property list of a message, recipient or attachment.
func (x *writer) props(at *entry, list []byte, props []pst.Raw, extra []byte) {
	le := binary.LittleEndian
	seen := map[uint16]bool{}
	for _, p := range props {
		tag := p.Tag
		if tag >= 0x8000 {
			tag = x.number(p.Name)
		}
		if seen[tag] {
			continue
		}
		seen[tag] = true
		name := fmt.Sprintf("__substg1.0_%04X%04X", tag, p.Type)
		b := p.Value
		switch p.Type {
		case 0x0002, typeInt32, 0x0004, 0x000A, 0x000B: // up to four bytes
			var v [4]byte
			copy(v[:], b)
			list = append(list, record(p.Type, tag, le.Uint32(v[:]), 0)...)
		case 0x0005, 0x0006, 0x0007, 0x0014, 0x0040: // eight bytes
			if len(b) >= 8 {
				list = append(list, record(p.Type, tag, le.Uint32(b), le.Uint32(b[4:]))...)
			}
		case typeString:
			at.bytes(name, b)
			list = append(list, record(p.Type, tag, uint32(len(b)+2), 0)...)
		case typeBinary, typeGUID:
			at.bytes(name, b)
			list = append(list, record(p.Type, tag, uint32(len(b)), 0)...)
		case multi | typeString, multi | typeBinary:
			var sizes []byte
			for i, v := range pst.Split(b) {
				if i == 1<<12 {
					break // a damaged list
				}
				if p.Type == multi|typeString {
					v = append(slices.Clone(v), 0, 0)
				}
				sizes = le.AppendUint32(sizes, uint32(len(v)))
				if p.Type == multi|typeBinary {
					sizes = le.AppendUint32(sizes, 0)
				}
				at.bytes(fmt.Sprintf("%s-%08X", name, i), v)
			}
			at.bytes(name, sizes)
			list = append(list, record(p.Type, tag, uint32(len(sizes)), 0)...)
		case multi | 0x0002, multi | typeInt32, multi | 0x0004, multi | 0x0005, multi | 0x0006, multi | 0x0007, multi | 0x0014, multi | 0x0040, multi | typeGUID:
			at.bytes(name, b)
			list = append(list, record(p.Type, tag, uint32(len(b)), 0)...)
		}
	}
	at.bytes("__properties_version1.0", append(list, extra...))
}

func (x *writer) number(n pst.PropName) uint16 {
	key := pst.PropName{Set: n.Set, ID: n.ID, Text: strings.ToLower(n.Text)}
	tag, ok := x.names[key]
	if !ok {
		tag = 0x8000 + uint16(min(len(x.list), 0x7FFE))
		x.names[key] = tag
		x.list = append(x.list, n)
	}
	return tag
}

// nameMap writes what the numbers of named properties stand for.
func (x *writer) nameMap(at *entry) {
	le := binary.LittleEndian
	var sets, entries, texts []byte
	known := map[pst.Set]uint16{pst.SetMAPI: 1, pst.SetStrings: 2}
	hashes := map[uint16][]byte{}
	for i, n := range x.list {
		set, ok := known[n.Set]
		if !ok {
			set = uint16(3 + len(sets)/16)
			known[n.Set] = set
			sets = append(sets, n.Set...)
		}
		id, kind, hash := n.ID, set<<1, n.ID
		if n.Text != "" {
			b := pst.UTF16(n.Text)
			id, kind = uint32(len(texts)), kind|1
			hash = ^crc32.Update(0xffffffff, crc32.IEEETable, b)
			texts = le.AppendUint32(texts, uint32(len(b)))
			texts = append(texts, b...)
			texts = append(texts, make([]byte, (4-len(b)%4)%4)...)
		}
		row := func(first uint32) []byte {
			b := le.AppendUint32(nil, first)
			b = le.AppendUint16(b, kind)
			return le.AppendUint16(b, uint16(i))
		}
		entries = append(entries, row(id)...)
		stream := 0x1000 + uint16((hash^uint32(kind))%0x1F)
		hashes[stream] = append(hashes[stream], row(hash)...)
	}
	at.bytes("__substg1.0_00020102", sets)
	at.bytes("__substg1.0_00030102", entries)
	at.bytes("__substg1.0_00040102", texts)
	ids := make([]uint16, 0, len(hashes))
	for id := range hashes {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, cmp.Compare)
	for _, id := range ids {
		at.bytes(fmt.Sprintf("__substg1.0_%04X0102", id), hashes[id])
	}
}

// Text, Number and Flag make values for messages that don't come from an Outlook file.
func Text(tag uint16, s string) pst.Raw {
	return pst.Raw{Tag: tag, Type: typeString, Value: pst.UTF16(s)}
}
func Number(tag uint16, n int) pst.Raw {
	return pst.Raw{Tag: tag, Type: typeInt32, Value: binary.LittleEndian.AppendUint32(nil, uint32(n))}
}
func Flag(tag uint16, on bool) pst.Raw {
	b := []byte{0, 0}
	if on {
		b[0] = 1
	}
	return pst.Raw{Tag: tag, Type: 0x000B, Value: b}
}
