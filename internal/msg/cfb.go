// Package msg writes Outlook message files (MSG) as described in [MS-OXMSG]. They are kept in a
// compound file, which [MS-CFB] describes.
package msg

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"io"
	"slices"
	"unicode/utf16"
)

const (
	sector     = 512
	miniSector = 64
	miniLimit  = 4096 // smaller streams share sectors

	endOfChain = 0xFFFFFFFE
	freeSector = 0xFFFFFFFF
	fatSector  = 0xFFFFFFFD
	difSector  = 0xFFFFFFFC
)

// ErrTooLarge means the file would pass the 2 GB that this format can hold.
var ErrTooLarge = errors.New("the email is too large for a MSG file")

// entry is a stream, or a storage (a folder inside the file) when write is nil.
type entry struct {
	name     string
	clsid    [16]byte
	children []*entry
	size     int64
	write    func(io.Writer) error

	id, left, right, child uint32
	red                    bool
	start                  uint32
}

func (e *entry) storage(name string) *entry {
	s := &entry{name: name}
	e.children = append(e.children, s)
	return s
}

func (e *entry) bytes(name string, b []byte) {
	e.stream(name, int64(len(b)), func(w io.Writer) error { _, err := w.Write(b); return err })
}

func (e *entry) stream(name string, size int64, write func(io.Writer) error) {
	e.children = append(e.children, &entry{name: name, size: size, write: write})
}

func less(a, b *entry) int {
	x, y := utf16.Encode([]rune(a.name)), utf16.Encode([]rune(b.name))
	return cmp.Or(cmp.Compare(len(x), len(y)), slices.Compare(x, y)) // names here have no lower case that matters
}

// tree arranges the entries of a storage as the balanced search tree the format asks for.
func tree(list []*entry, depth, full int) uint32 {
	if len(list) == 0 {
		return freeSector
	}
	mid := len(list) / 2
	e := list[mid]
	e.left, e.right = tree(list[:mid], depth+1, full), tree(list[mid+1:], depth+1, full)
	e.red = depth >= full // only the last, unfinished row
	return e.id
}

// writeCompound writes a compound file with the given root.
func writeCompound(out io.Writer, root *entry) error {
	var all []*entry
	var number func(e *entry)
	number = func(e *entry) {
		e.id = uint32(len(all))
		all = append(all, e)
		for _, c := range e.children {
			number(c)
		}
	}
	number(root)
	root.left, root.right = freeSector, freeSector
	for _, e := range all {
		e.child = freeSector
		if e.write != nil {
			continue
		}
		slices.SortFunc(e.children, less)
		full := 0
		for 1<<(full+1)-1 <= len(e.children) {
			full++
		}
		e.child = tree(e.children, 0, full)
	}

	// Plan where everything goes: large streams, small streams, their table, the directory, then
	// the tables that say which sectors belong together.
	var fat, mini []uint32
	chain := func(table *[]uint32, n int64) uint32 {
		if n == 0 {
			return endOfChain
		}
		start := uint32(len(*table))
		for i := int64(1); i < n; i++ {
			*table = append(*table, uint32(len(*table)+1))
		}
		*table = append(*table, endOfChain)
		return start
	}
	total := int64(0)
	for _, e := range all {
		if total += e.size; total > 2<<30-64<<20 {
			return ErrTooLarge
		}
	}
	up := func(n, unit int64) int64 { return (n + unit - 1) / unit }
	for _, e := range all {
		if e.write != nil && e.size >= miniLimit {
			e.start = chain(&fat, up(e.size, sector))
		}
	}
	for _, e := range all {
		if e.write != nil && e.size < miniLimit {
			e.start = chain(&mini, up(e.size, miniSector))
		}
	}
	root.size = int64(len(mini)) * miniSector
	root.start = chain(&fat, up(root.size, sector))
	miniTable := chain(&fat, up(int64(len(mini))*4, sector))
	miniTables := up(int64(len(mini))*4, sector)
	directory := chain(&fat, up(int64(len(all))*128, sector))
	used := int64(len(fat))
	fats, difs := int64(0), int64(0)
	for {
		f := up((used+fats+difs)*4, sector)
		d := int64(0)
		if f > 109 {
			d = up(f-109, 127)
		}
		if f == fats && d == difs {
			break
		}
		fats, difs = f, d
	}
	for range fats {
		fat = append(fat, fatSector)
	}
	for range difs {
		fat = append(fat, difSector)
	}

	w := &counter{w: bufio.NewWriterSize(out, 64<<10)}
	le := binary.LittleEndian
	head := make([]byte, sector)
	copy(head, "\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1")
	le.PutUint16(head[24:], 0x3E)
	le.PutUint16(head[26:], 3)
	le.PutUint16(head[28:], 0xFFFE)
	le.PutUint16(head[30:], 9)
	le.PutUint16(head[32:], 6)
	le.PutUint32(head[44:], uint32(fats))
	le.PutUint32(head[48:], directory)
	le.PutUint32(head[56:], miniLimit)
	le.PutUint32(head[60:], miniTable)
	le.PutUint32(head[64:], uint32(miniTables))
	le.PutUint32(head[68:], endOfChain)
	if difs > 0 {
		le.PutUint32(head[68:], uint32(used+fats))
	}
	le.PutUint32(head[72:], uint32(difs))
	for i := range int64(109) {
		v := uint32(freeSector)
		if i < fats {
			v = uint32(used + i)
		}
		le.PutUint32(head[76+i*4:], v)
	}
	w.Write(head)

	var broken error
	data := func(e *entry, unit int64) error {
		from := w.n
		limited := &capped{w: w, left: e.size}
		if err := e.write(limited); err != nil && broken == nil {
			broken = err
		}
		if w.err != nil {
			return w.err
		}
		// A stream that turned out shorter than announced still fills its place.
		w.pad(from + up(e.size, unit)*unit)
		return w.err
	}
	for _, e := range all {
		if e.write != nil && e.size >= miniLimit {
			if err := data(e, sector); err != nil {
				return err
			}
		}
	}
	for _, e := range all {
		if e.write != nil && e.size < miniLimit {
			if err := data(e, miniSector); err != nil {
				return err
			}
		}
	}
	w.align(0)
	table := func(list []uint32) {
		var b [4]byte
		for _, v := range list {
			le.PutUint32(b[:], v)
			w.Write(b[:])
		}
	}
	table(mini)
	w.align(0xFF)
	for _, e := range all {
		w.Write(e.record())
	}
	for w.n%sector != 0 {
		w.Write((&entry{left: freeSector, right: freeSector, child: freeSector}).record())
	}
	table(fat)
	w.align(0xFF)
	for i := range difs {
		for j := range int64(127) {
			v := uint32(freeSector)
			if n := 109 + i*127 + j; n < fats {
				v = uint32(used + n)
			}
			table([]uint32{v})
		}
		next := uint32(endOfChain)
		if i+1 < difs {
			next = uint32(used + fats + i + 1)
		}
		table([]uint32{next})
	}
	if w.err == nil {
		w.err = w.w.Flush()
	}
	if w.err != nil {
		return w.err
	}
	return broken
}

func (e *entry) record() []byte {
	b := make([]byte, 128)
	le := binary.LittleEndian
	name := utf16.Encode([]rune(e.name))
	for i, c := range name[:min(31, len(name))] {
		le.PutUint16(b[i*2:], c)
	}
	if e.name != "" {
		le.PutUint16(b[64:], uint16(len(name)*2+2))
		b[66] = 1 // storage
		if e.write != nil {
			b[66] = 2
		} else if e.id == 0 {
			b[66] = 5
		}
	}
	if !e.red {
		b[67] = 1
	}
	le.PutUint32(b[68:], e.left)
	le.PutUint32(b[72:], e.right)
	le.PutUint32(b[76:], e.child)
	copy(b[80:], e.clsid[:])
	le.PutUint32(b[116:], e.start)
	le.PutUint32(b[120:], uint32(e.size))
	return b
}

// counter writes until the first error and knows how far it is.
type counter struct {
	w   *bufio.Writer
	n   int64
	err error
}

func (c *counter) Write(b []byte) (int, error) {
	if c.err != nil {
		return 0, c.err
	}
	n, err := c.w.Write(b)
	c.n, c.err = c.n+int64(n), err
	return n, err
}

var nothing [4096]byte

func (c *counter) pad(to int64) {
	for c.n < to && c.err == nil {
		c.Write(nothing[:min(int64(len(nothing)), to-c.n)])
	}
}

func (c *counter) align(fill byte) {
	if rest := c.n % sector; rest != 0 {
		c.Write(bytes.Repeat([]byte{fill}, int(sector-rest)))
	}
}

// capped drops what goes past a stream's announced size.
type capped struct {
	w    io.Writer
	left int64
}

func (c *capped) Write(b []byte) (int, error) {
	n := min(int64(len(b)), c.left)
	c.left -= n
	if _, err := c.w.Write(b[:n]); err != nil {
		return 0, err
	}
	return len(b), nil
}
