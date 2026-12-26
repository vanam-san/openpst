// Package pst reads Outlook data files as described in [MS-PST]. It never writes to them. PST files
// and the offline copies Outlook keeps (OST) share one format. Outlook 2013 and later use a variant
// with larger pages and compressed blocks for OST files, which libpff's format notes describe.
//
// ndb.go is the lower layer: the header, the two page trees that locate nodes and blocks, and
// the blocks themselves. ltp.go reads properties and tables from those, and store.go turns them
// into folders and messages.
package pst

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
)

var (
	ErrNotPST  = errors.New("this is not an Outlook data file")
	ErrVersion = errors.New("this version of the Outlook data file format is not supported")
	ErrDamaged = errors.New("damaged data")
	errMissing = errors.New("not found")
)

// ReadError reports that the drive could not be read, as opposed to a file with damaged contents.
type ReadError struct {
	Offset int64
	Err    error
}

func (e *ReadError) Error() string { return fmt.Sprintf("read at %d: %v", e.Offset, e.Err) }
func (e *ReadError) Unwrap() error { return e.Err }

// partial marks data that was returned although its checksum is wrong. Most of it is usually fine.
type partial struct{ error }

func (p partial) Unwrap() error { return p.error }

func isPartial(err error) bool {
	var p partial
	return errors.As(err, &p)
}

const (
	pageSize  = 512
	largePage = 4096 // in files with large pages
	ptypeBBT  = 0x80
	ptypeNBT  = 0x81
	maxLevels = 12        // deeper than any valid page tree
	maxNode   = 256 << 20 // largest value held in memory at once; attachments are streamed instead
)

// NID identifies a node. Its low five bits are the kind of node.
type NID uint32

const (
	nidStore      NID = 0x21
	nidNames      NID = 0x61
	nidRootFolder NID = 0x122
	nidAttachTbl  NID = 0x671
	nidRecipTbl   NID = 0x692

	kindFolder  = 0x02
	kindMessage = 0x04
	kindAttach  = 0x05

	kindHierarchy = 0x0D
	kindContents  = 0x0E
)

func (n NID) kind() uint32 { return uint32(n) & 0x1f }

// node is the location of a node's data and of its private child nodes.
type node struct {
	data, sub uint64
}

// File is an open PST or OST. Its methods are safe for concurrent use.
type File struct {
	cache    *cache
	closer   io.Closer
	unicode  bool // the format used since Outlook 2003; false for the older 32-bit one
	large    bool // the OST format used since Outlook 2013
	offline  bool // an OST
	crypt    byte
	nbt, bbt int64
	store    *props
	names    lazyNames
}

// Open opens a PST for reading.
func Open(path string) (*File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil {
		var p *File
		if p, err = OpenReader(f, info.Size()); err == nil {
			p.closer = f
			return p, nil
		}
	}
	f.Close()
	return nil, err
}

// OpenReader reads a PST from r.
func OpenReader(r io.ReaderAt, size int64) (*File, error) {
	f := &File{cache: newCache(r, size)}
	h, err := f.cache.view(0, int(min(size, 564)))
	if err != nil {
		return nil, err
	}
	if len(h) < 12 || string(h[:4]) != "!BDN" {
		return nil, ErrNotPST
	}
	f.offline = string(h[8:10]) == "SO"
	if !f.offline && string(h[8:10]) != "SM" {
		return nil, ErrNotPST
	}
	if len(h) < 564 {
		return nil, fmt.Errorf("%w: the file ends inside its header", ErrDamaged)
	}
	switch ver := binary.LittleEndian.Uint16(h[10:]); {
	case ver == 14 || ver == 15:
		f.nbt = int64(binary.LittleEndian.Uint32(h[188:]))
		f.bbt = int64(binary.LittleEndian.Uint32(h[196:]))
		f.crypt = h[461]
	case ver >= 20 && ver <= 36:
		f.unicode, f.large = true, ver == 36
		f.nbt = int64(binary.LittleEndian.Uint64(h[224:]))
		f.bbt = int64(binary.LittleEndian.Uint64(h[240:]))
		f.crypt = h[513]
	default:
		return nil, fmt.Errorf("%w (version %d)", ErrVersion, ver)
	}
	if f.crypt > cryptCyclic {
		return nil, fmt.Errorf("%w (encryption %d)", ErrVersion, f.crypt)
	}
	if f.store, err = f.nodeProps(nidStore); err != nil {
		return nil, fmt.Errorf("message store: %w", err)
	}
	return f, nil
}

func (f *File) Close() error {
	if f.closer == nil {
		return nil
	}
	return f.closer.Close()
}

// Format names the file format for display.
func (f *File) Format() string {
	switch {
	case f.large:
		return "Unicode, large pages"
	case f.unicode:
		return "Unicode"
	}
	return "ANSI"
}

// Offline reports whether the file is an OST, the copy Outlook keeps of a mailbox on a server.
func (f *File) Offline() bool { return f.offline }

// Encoding names the block encoding for display.
func (f *File) Encoding() string { return [...]string{"none", "compressible", "high"}[f.crypt] }

func (f *File) id(b []byte) uint64 {
	if f.unicode {
		return binary.LittleEndian.Uint64(b)
	}
	return uint64(binary.LittleEndian.Uint32(b))
}

// width is the size of a block id or file offset.
func (f *File) width() int {
	if f.unicode {
		return 8
	}
	return 4
}

func checksum(b []byte) uint32 { return ^crc32.Update(0xffffffff, crc32.IEEETable, b) }

// page reads one page of a tree and returns its entries.
func (f *File) page(off int64, kind byte) (entries []byte, size, level int, err error) {
	whole, meta, trailer := pageSize, 488, 496
	if f.large {
		whole, meta, trailer = largePage, 4056, 4072
	} else if !f.unicode {
		meta, trailer = 496, 500
	}
	p, err := f.cache.view(off, whole)
	if err != nil {
		return nil, 0, 0, err
	}
	crc := binary.LittleEndian.Uint32(p[trailer+4:])
	if !f.unicode {
		crc = binary.LittleEndian.Uint32(p[trailer+8:])
	}
	if p[trailer] != kind || p[trailer+1] != kind || crc != checksum(p[:trailer]) {
		return nil, 0, 0, fmt.Errorf("%w: index page at %d", ErrDamaged, off)
	}
	count, size, level := int(p[meta]), int(p[meta+2]), int(p[meta+3])
	if f.large {
		count, size, level = int(binary.LittleEndian.Uint16(p[meta:])), int(p[meta+4]), int(p[meta+5])
	}
	least := 3 * f.width()
	if level == 0 && kind == ptypeNBT {
		least = 3*f.width() + 4
	} else if level == 0 {
		least = 2*f.width() + 4
	}
	if size < least || count*size > meta {
		return nil, 0, 0, fmt.Errorf("%w: index page at %d", ErrDamaged, off)
	}
	return p[:count*size], size, level, nil
}

// find returns the entry for key in the tree at root.
func (f *File) find(root int64, kind byte, key uint64) ([]byte, error) {
	off, above := root, maxLevels
	for {
		entries, size, level, err := f.page(off, kind)
		if err != nil {
			return nil, err
		}
		if level >= above {
			return nil, fmt.Errorf("%w: index loop at %d", ErrDamaged, off)
		}
		above = level
		// The last entry whose key is not greater than the wanted one.
		lo, hi := 0, len(entries)/size
		for lo < hi {
			mid := (lo + hi) / 2
			if f.id(entries[mid*size:]) <= key {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		if lo == 0 {
			return nil, errMissing
		}
		e := entries[(lo-1)*size:]
		if level == 0 {
			if f.id(e) != key {
				return nil, errMissing
			}
			return e[:size], nil
		}
		off = int64(f.id(e[2*f.width():]))
	}
}

func (f *File) findNode(id NID) (node, error) {
	e, err := f.find(f.nbt, ptypeNBT, uint64(id))
	if err != nil {
		return node{}, fmt.Errorf("node %#x: %w", uint32(id), err)
	}
	w := f.width()
	return node{f.id(e[w:]), f.id(e[2*w:])}, nil
}

// walkNodes calls fn for every node in the file, in id order. A damaged page is passed to
// damaged and skipped, so one bad page does not hide the rest.
func (f *File) walkNodes(fn func(id, parent NID, n node), damaged func(error)) {
	left := f.cache.size/pageSize + 1 // a valid tree has fewer pages than the file
	var walk func(off int64, above int)
	walk = func(off int64, above int) {
		entries, size, level, err := f.page(off, ptypeNBT)
		if left--; err == nil && (level >= above || left < 0) {
			err = fmt.Errorf("%w: index loop at %d", ErrDamaged, off)
		}
		if err != nil {
			damaged(err)
			return
		}
		w := f.width()
		for ; len(entries) >= size && left >= 0; entries = entries[size:] {
			if level > 0 {
				walk(int64(f.id(entries[2*w:])), level)
				continue
			}
			fn(NID(f.id(entries)), NID(binary.LittleEndian.Uint32(entries[3*w:])), node{f.id(entries[w:]), f.id(entries[2*w:])})
		}
	}
	walk(f.nbt, maxLevels)
}

// place is where a block is stored. Full is its size after unpacking.
type place struct {
	offset     int64
	size, full int
}

func (f *File) place(bid uint64) (place, error) {
	e, err := f.find(f.bbt, ptypeBBT, bid&^1)
	if err != nil {
		return place{}, fmt.Errorf("block %#x: %w", bid, err)
	}
	w := f.width()
	p := place{offset: int64(f.id(e[w:])), size: int(binary.LittleEndian.Uint16(e[2*w:]))}
	if p.full = p.size; f.large {
		p.full = int(binary.LittleEndian.Uint16(e[2*w+2:]))
	}
	return p, nil
}

// unpack decompresses a block of a file with large pages.
func unpack(b []byte, size int) ([]byte, error) {
	z, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	out := make([]byte, size)
	_, err = io.ReadFull(z, out)
	return out, err
}

// block reads, checks and decodes one block. The caller owns the result. When only the checksum of
// a data block is wrong, it returns the data together with a partial error.
func (f *File) block(bid uint64) ([]byte, error) {
	at, err := f.place(bid)
	if err != nil {
		return nil, err
	}
	off, size := at.offset, at.size
	trailer, total := 16, 0
	if f.large {
		trailer = 24
		total = (size + trailer + 511) &^ 511
	} else {
		if !f.unicode {
			trailer = 12
		}
		total = (size + trailer + 63) &^ 63
	}
	raw, err := f.cache.view(off, total)
	if err != nil {
		return nil, err
	}
	t := raw[total-trailer:]
	crc, id := binary.LittleEndian.Uint32(t[4:]), uint64(0)
	if f.unicode {
		id = binary.LittleEndian.Uint64(t[8:])
	} else {
		id, crc = uint64(crc), binary.LittleEndian.Uint32(t[8:])
	}
	if int(binary.LittleEndian.Uint16(t)) != size || id&^1 != bid&^1 {
		return nil, fmt.Errorf("%w: block at %d", ErrDamaged, off)
	}
	if crc != checksum(raw[:size]) {
		err = fmt.Errorf("%w: block at %d", ErrDamaged, off)
		if internal(bid) {
			return nil, err
		}
		err = partial{err}
	}
	var data []byte
	if at.full != size {
		var bad error
		if data, bad = unpack(raw[:size], at.full); bad != nil {
			return nil, fmt.Errorf("%w: block at %d", ErrDamaged, off)
		}
	} else {
		data = append(make([]byte, 0, size), raw[:size]...)
	}
	if !internal(bid) {
		decode(f.crypt, data, bid)
	}
	return data, err
}

// internal reports whether a block holds the ids of other blocks instead of data.
func internal(bid uint64) bool { return bid&2 != 0 }

// eachBlock calls fn with each piece of a node's data, in order. Pieces with a wrong checksum are
// passed on too, and a partial error is returned at the end.
func (f *File) eachBlock(bid uint64, fn func([]byte) error) error {
	left := f.cache.size
	if f.large {
		left = max(64<<20, left*16) // packed data can be longer than the file
	}
	return f.dataTree(bid, 3, func(b []byte) error {
		if left -= int64(len(b)); left < 0 {
			return fmt.Errorf("%w: data list loop", ErrDamaged)
		}
		return fn(b)
	})
}

func (f *File) dataTree(bid uint64, above int, fn func([]byte) error) error {
	if bid == 0 {
		return nil
	}
	b, err := f.block(bid)
	if err != nil && !isPartial(err) {
		return err
	}
	if !internal(bid) {
		if stop := fn(b); stop != nil {
			return stop
		}
		return err
	}
	if len(b) < 8 || b[0] != 1 || int(b[1]) >= above || b[1] == 0 {
		return fmt.Errorf("%w: data list %#x", ErrDamaged, bid)
	}
	level, count, w := int(b[1]), int(binary.LittleEndian.Uint16(b[2:])), f.width()
	if 8+count*w > len(b) {
		return fmt.Errorf("%w: data list %#x", ErrDamaged, bid)
	}
	for i := range count {
		child := f.id(b[8+i*w:])
		if level == 1 && internal(child) {
			return fmt.Errorf("%w: data list %#x", ErrDamaged, bid)
		}
		if e := f.dataTree(child, level, fn); isPartial(e) {
			err = e
		} else if e != nil {
			return e
		}
	}
	return err
}

// blocks reads all of a node's data into memory. With a partial error the data is still returned.
func (f *File) blocks(bid uint64) ([][]byte, error) {
	var out [][]byte
	total := 0
	err := f.eachBlock(bid, func(b []byte) error {
		if total += len(b); total > maxNode {
			return fmt.Errorf("%w: value is too large", ErrDamaged)
		}
		out = append(out, b)
		return nil
	})
	return out, err
}

// subnodes lists a node's private child nodes.
func (f *File) subnodes(bid uint64) (map[NID]node, error) {
	out := map[NID]node{}
	return out, f.subnodeTree(bid, 2, out)
}

func (f *File) subnodeTree(bid uint64, above int, out map[NID]node) error {
	if bid == 0 {
		return nil
	}
	b, err := f.block(bid)
	if err != nil {
		return err
	}
	w, head := f.width(), f.width()
	if len(b) < head || b[0] != 2 || int(b[1]) >= above {
		return fmt.Errorf("%w: child list %#x", ErrDamaged, bid)
	}
	level, count, size := int(b[1]), int(binary.LittleEndian.Uint16(b[2:])), 3*w
	if level == 1 {
		size = 2 * w
	}
	if head+count*size > len(b) {
		return fmt.Errorf("%w: child list %#x", ErrDamaged, bid)
	}
	for e := b[head : head+count*size]; len(e) > 0; e = e[size:] {
		if level == 1 {
			if err := f.subnodeTree(f.id(e[w:]), 1, out); err != nil {
				return err
			}
			continue
		}
		out[NID(f.id(e))] = node{f.id(e[w:]), f.id(e[2*w:])}
	}
	return nil
}
