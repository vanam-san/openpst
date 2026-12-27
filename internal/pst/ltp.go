package pst

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"sync"
	"time"
)

// Property value types from [MS-OXCDATA] 2.11.1.
const (
	typeInt16   = 0x0002
	typeInt32   = 0x0003
	typeFloat32 = 0x0004
	typeFloat64 = 0x0005
	typeBool    = 0x000B
	typeObject  = 0x000D
	typeInt64   = 0x0014
	typeString8 = 0x001E
	typeString  = 0x001F
	typeTime    = 0x0040
	typeBinary  = 0x0102
)

// heap is a node's data split into small numbered allocations.
type heap struct {
	f      *File
	blocks [][]byte
	node   node
	damage error // set when some of the data has a wrong checksum

	mu      sync.Mutex
	subs    map[NID]node // loaded on first use
	subsErr error        // set when some of subs could not be read
}

func (f *File) heap(n node, signature byte) (*heap, uint32, error) {
	blocks, err := f.blocks(n.data)
	if err != nil && !isPartial(err) {
		return nil, 0, err
	}
	if len(blocks) == 0 || len(blocks[0]) < 12 || blocks[0][2] != 0xEC || blocks[0][3] != signature {
		return nil, 0, fmt.Errorf("%w: property heap", ErrDamaged)
	}
	return &heap{f: f, blocks: blocks, node: n, damage: err}, binary.LittleEndian.Uint32(blocks[0][4:]), nil
}

// item returns the allocation hid refers to.
func (h *heap) item(hid uint32) ([]byte, error) {
	if hid == 0 {
		return nil, nil
	}
	index, block := int(hid>>5&0x7ff), int(hid>>16)
	if h.f.large {
		index, block = int(hid>>5&0x3fff), int(hid>>19)
	}
	bad := fmt.Errorf("%w: heap item %#x", ErrDamaged, hid)
	if hid&0x1f != 0 || index == 0 || block >= len(h.blocks) {
		return nil, bad
	}
	b := h.blocks[block]
	if len(b) < 2 {
		return nil, bad
	}
	m := int(binary.LittleEndian.Uint16(b))
	if m+4 > len(b) || index > int(binary.LittleEndian.Uint16(b[m:])) || m+4+index*2+2 > len(b) {
		return nil, bad
	}
	from, to := int(binary.LittleEndian.Uint16(b[m+2+index*2:])), int(binary.LittleEndian.Uint16(b[m+4+index*2:]))
	if from > to || to > m {
		return nil, bad
	}
	return b[from:to:to], nil
}

// children returns the node's private child nodes. With an error, the list may still hold some.
func (h *heap) children() (map[NID]node, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs == nil {
		subs, err := h.f.subnodes(h.node.sub)
		var broken *ReadError
		if errors.As(err, &broken) {
			return subs, err // not remembered, because the drive may come back
		}
		h.subs, h.subsErr = subs, err
	}
	return h.subs, h.subsErr
}

func (h *heap) subnode(id NID) (node, error) {
	subs, err := h.children()
	n, ok := subs[id]
	if !ok && err != nil {
		return node{}, err
	}
	if !ok {
		return node{}, fmt.Errorf("%w: value %#x is missing", ErrDamaged, uint32(id))
	}
	return n, nil
}

// each streams a value kept either in the heap or in a child node.
func (h *heap) each(hnid uint32, fn func([]byte) error) error {
	if hnid&0x1f == 0 {
		b, err := h.item(hnid)
		if err != nil || len(b) == 0 {
			return err
		}
		return fn(b)
	}
	n, err := h.subnode(NID(hnid))
	if err != nil {
		return err
	}
	return h.f.eachBlock(n.data, fn)
}

func (h *heap) value(hnid uint32) ([]byte, error) {
	if hnid&0x1f == 0 {
		return h.item(hnid)
	}
	n, err := h.subnode(NID(hnid))
	if err != nil {
		return nil, err
	}
	blocks, err := h.f.blocks(n.data)
	if err != nil && !isPartial(err) {
		return nil, err
	}
	if len(blocks) == 1 {
		return blocks[0], err
	}
	var out []byte
	for _, b := range blocks {
		out = append(out, b...)
	}
	return out, err
}

// tree calls fn for every record of a heap b-tree.
func (h *heap) tree(hid uint32, keySize, dataSize int, fn func(rec []byte)) error {
	head, err := h.item(hid)
	if err != nil {
		return err
	}
	if len(head) < 8 || head[0] != 0xB5 || int(head[1]) != keySize || int(head[2]) != dataSize || head[3] > 8 {
		return fmt.Errorf("%w: property list", ErrDamaged)
	}
	left := 1 << 16 // more entries than any valid list has
	var walk func(hid uint32, level int) error
	walk = func(hid uint32, level int) error {
		if left--; left < 0 {
			return fmt.Errorf("%w: property list loop", ErrDamaged)
		}
		b, err := h.item(hid)
		if err != nil {
			return err
		}
		size := keySize + dataSize
		if level > 0 {
			size = keySize + 4
		}
		for ; len(b) >= size; b = b[size:] {
			if left--; left < 0 {
				return fmt.Errorf("%w: property list loop", ErrDamaged)
			}
			if level == 0 {
				fn(b[:size])
			} else if err := walk(binary.LittleEndian.Uint32(b[keySize:]), level-1); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(binary.LittleEndian.Uint32(head[4:]), int(head[3]))
}

// prop is one property. Short values are held in raw; for others raw says where the value is.
type prop struct {
	tag, typ uint16
	raw      [4]byte
}

// props is the property list of a store, folder, message or attachment.
type props struct {
	*heap
	list   []prop
	page   uint32  // code page for String8 values
	memory []Value // where the values are, for a Stored message
}

func (f *File) props(n node) (*props, error) {
	h, root, err := f.heap(n, 0xBC)
	if err != nil {
		return nil, err
	}
	p := &props{heap: h}
	err = h.tree(root, 2, 6, func(rec []byte) {
		p.list = append(p.list, prop{binary.LittleEndian.Uint16(rec), binary.LittleEndian.Uint16(rec[2:]), [4]byte(rec[4:8])})
	})
	if err != nil {
		return nil, err
	}
	if v, ok := p.int(0x3FFD); ok {
		p.page = uint32(v)
	}
	return p, nil
}

func (f *File) nodeProps(id NID) (*props, error) {
	n, err := f.findNode(id)
	if err != nil {
		return nil, err
	}
	return f.props(n)
}

func (p *props) get(tag uint16) (prop, bool) {
	if p == nil {
		return prop{}, false
	}
	for _, v := range p.list {
		if v.tag == tag {
			return v, true
		}
	}
	return prop{}, false
}

func (v prop) ref() uint32 { return binary.LittleEndian.Uint32(v.raw[:]) }

func (p *props) int(tag uint16) (int64, bool) {
	v, ok := p.get(tag)
	if !ok {
		return 0, false
	}
	switch v.typ {
	case typeInt16:
		return int64(int16(v.ref())), true
	case typeInt32:
		return int64(int32(v.ref())), true
	case typeBool:
		return int64(v.raw[0]), true
	case typeInt64:
		if b, err := p.value(v.ref()); err == nil && len(b) >= 8 {
			return int64(binary.LittleEndian.Uint64(b)), true
		}
	}
	return 0, false
}

func (p *props) time(tag uint16) time.Time {
	if v, ok := p.get(tag); ok && v.typ == typeTime {
		if b, err := p.value(v.ref()); err == nil {
			return fileTime(b)
		}
	}
	return time.Time{}
}

// fileTime reads the date of an email. Dates before 1970 are mistakes there.
func fileTime(b []byte) time.Time {
	if t := anyTime(b); t.Year() >= 1970 {
		return t
	}
	return time.Time{}
}

// anyTime converts 100 ns ticks since 1601.
func anyTime(b []byte) time.Time {
	if len(b) < 8 {
		return time.Time{}
	}
	const epoch = 116444736000000000
	t := binary.LittleEndian.Uint64(b)
	if t == 0 || t > math.MaxInt64 {
		return time.Time{}
	}
	d := int64(t) - epoch
	out := time.Unix(d/1e7, d%1e7*100).UTC()
	if out.Year() >= 4500 {
		return time.Time{} // Outlook writes the year 4501 for "none"
	}
	return out
}

func (p *props) bytes(tag uint16) ([]byte, error) {
	v, ok := p.get(tag)
	if !ok {
		return nil, nil
	}
	switch v.typ {
	case typeString, typeString8, typeBinary, typeObject, typeInt64, typeTime, typeFloat64:
		return p.value(v.ref())
	}
	return v.raw[:], nil
}

// text returns a string property. The error is set when the value exists but is damaged; the
// string then holds what could be read.
func (p *props) text(tag uint16) (string, error) {
	v, ok := p.get(tag)
	if !ok || v.typ != typeString && v.typ != typeString8 {
		return "", nil
	}
	b, err := p.value(v.ref())
	if err != nil && !isPartial(err) {
		return "", err
	}
	return decodeText(v.typ, b, p.page), err
}

func (p *props) str(tag uint16) string {
	s, _ := p.text(tag)
	return s
}

// writeTo streams a value of any size.
func (p *props) writeTo(tag uint16, w io.Writer) error {
	v, ok := p.get(tag)
	if !ok {
		return nil
	}
	return p.each(v.ref(), func(b []byte) error { _, err := w.Write(b); return err })
}

// size returns the length of a value without reading it all.
func (p *props) size(tag uint16) int64 {
	v, ok := p.get(tag)
	if !ok {
		return 0
	}
	if p.memory != nil {
		if int64(v.ref()) < int64(len(p.memory)) {
			return p.memory[v.ref()].Size
		}
		return 0
	}
	if v.ref()&0x1f == 0 {
		b, _ := p.item(v.ref())
		return int64(len(b))
	}
	n, err := p.subnode(NID(v.ref()))
	if err != nil {
		return 0
	}
	return p.f.length(n.data)
}

// length returns how many bytes a node's data has, without reading it all.
func (f *File) length(bid uint64) int64 {
	if bid == 0 {
		return 0
	}
	if !internal(bid) {
		at, _ := f.place(bid)
		return int64(at.full)
	}
	b, err := f.block(bid)
	if err != nil || len(b) < 8 {
		return 0
	}
	return int64(binary.LittleEndian.Uint32(b[4:]))
}

type column struct {
	tag, typ     uint16
	offset, size int
	bit          int
}

// row is one row of a table.
type row struct {
	t    *table
	id   uint32
	data []byte
}

type table struct {
	*heap
	cols     []column
	exist    int // where the "has a value" bits start
	codepage uint32
}

// table reads a table's rows, calling fn for each.
func (f *File) table(n node, codepage uint32, fn func(row)) error {
	h, root, err := f.heap(n, 0x7C)
	if err != nil {
		return err
	}
	return h.rows(root, codepage, fn)
}

func (h *heap) rows(root, codepage uint32, fn func(row)) error {
	info, err := h.item(root)
	if err != nil {
		return err
	}
	bad := fmt.Errorf("%w: table", ErrDamaged)
	if len(info) < 22 || info[0] != 0x7C || len(info) < 22+int(info[1])*8 {
		return bad
	}
	u16 := binary.LittleEndian.Uint16
	t := &table{heap: h, exist: int(u16(info[6:])), codepage: codepage}
	size := int(u16(info[8:]))
	rows := binary.LittleEndian.Uint32(info[14:])
	for i := range int(info[1]) {
		c := info[22+i*8:]
		col := column{typ: u16(c), tag: u16(c[2:]), offset: int(u16(c[4:])), size: int(c[6]), bit: int(c[7])}
		if col.offset+col.size > size || t.exist+col.bit/8 >= size {
			return bad
		}
		t.cols = append(t.cols, col)
	}
	if size < 4 {
		return bad
	}
	if rows == 0 {
		return nil
	}
	return h.each(rows, func(b []byte) error {
		// A row never continues into the next block.
		for ; len(b) >= size; b = b[size:] {
			fn(row{t, binary.LittleEndian.Uint32(b), b[:size]})
		}
		return nil
	})
}

func (r row) cell(tag uint16) ([]byte, uint16, error) {
	for _, c := range r.t.cols {
		if c.tag != tag {
			continue
		}
		if r.data[r.t.exist+c.bit/8]&(0x80>>(c.bit%8)) == 0 {
			return nil, 0, nil
		}
		v := r.data[c.offset : c.offset+c.size]
		switch c.typ {
		case typeInt16, typeInt32, typeFloat32, typeFloat64, typeBool, typeInt64, typeTime:
			return v, c.typ, nil
		}
		if len(v) < 4 {
			return nil, 0, ErrDamaged
		}
		b, err := r.t.value(binary.LittleEndian.Uint32(v))
		return b, c.typ, err
	}
	return nil, 0, nil
}

// stale reports whether a text cell points at the data of another cell. Outlook leaves such cells
// in OST files; the right text is then only in the item itself.
func (r row) stale(tag uint16) bool {
	at := func(c column) uint32 {
		if c.size != 4 || r.data[r.t.exist+c.bit/8]&(0x80>>(c.bit%8)) == 0 {
			return 0
		}
		switch c.typ {
		case typeInt32, typeFloat32:
			return 0
		}
		return binary.LittleEndian.Uint32(r.data[c.offset:])
	}
	for _, c := range r.t.cols {
		if v := at(c); c.tag == tag && v != 0 {
			for _, o := range r.t.cols {
				if o.tag != tag && at(o) == v {
					return true
				}
			}
		}
	}
	return false
}

func (r row) str(tag uint16) string {
	b, typ, err := r.cell(tag)
	if err != nil || typ != typeString && typ != typeString8 {
		return ""
	}
	return decodeText(typ, b, r.t.codepage)
}

func (r row) time(tag uint16) time.Time {
	if b, typ, err := r.cell(tag); err == nil && typ == typeTime {
		return fileTime(b)
	}
	return time.Time{}
}

func (r row) int(tag uint16) int64 {
	b, typ, _ := r.cell(tag)
	switch {
	case typ == typeInt32 && len(b) >= 4:
		return int64(int32(binary.LittleEndian.Uint32(b)))
	case typ == typeInt16 && len(b) >= 2:
		return int64(int16(binary.LittleEndian.Uint16(b)))
	case typ == typeBool && len(b) >= 1:
		return int64(b[0])
	}
	return 0
}
