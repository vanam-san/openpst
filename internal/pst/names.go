package pst

import (
	"encoding/binary"
	"strings"
	"sync"
)

// Set is a group of named properties, such as those of calendar items.
type Set string

// Property sets from [MS-OXPROPS] 1.3.2, in the byte order they are stored in.
const (
	SetMAPI        Set = "\x28\x03\x02\x00\x00\x00\x00\x00\xC0\x00\x00\x00\x00\x00\x00\x46"
	SetStrings     Set = "\x29\x03\x02\x00\x00\x00\x00\x00\xC0\x00\x00\x00\x00\x00\x00\x46"
	SetCommon      Set = "\x08\x20\x06\x00\x00\x00\x00\x00\xC0\x00\x00\x00\x00\x00\x00\x46"
	SetAddress     Set = "\x04\x20\x06\x00\x00\x00\x00\x00\xC0\x00\x00\x00\x00\x00\x00\x46"
	SetAppointment Set = "\x02\x20\x06\x00\x00\x00\x00\x00\xC0\x00\x00\x00\x00\x00\x00\x46"
	SetTask        Set = "\x03\x20\x06\x00\x00\x00\x00\x00\xC0\x00\x00\x00\x00\x00\x00\x46"
	SetLog         Set = "\x0A\x20\x06\x00\x00\x00\x00\x00\xC0\x00\x00\x00\x00\x00\x00\x46"
)

// PropName is the real name of a property whose number is chosen by each file. It has either a
// number or a text.
type PropName struct {
	Set  Set
	ID   uint32
	Text string
}

type lazyNames struct {
	mu   sync.Mutex
	done bool
	tags map[PropName]uint16
	back map[uint16]PropName
}

// load reads the file's list of named properties. A file with a damaged list just has no names.
func (l *lazyNames) load(f *File) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.done {
		return
	}
	l.done = true
	l.tags = map[PropName]uint16{}
	p, err := f.nodeProps(nidNames)
	if err != nil {
		return
	}
	sets, _ := p.bytes(0x0002)
	entries, _ := p.bytes(0x0003)
	texts, _ := p.bytes(0x0004)
	l.back = Names(sets, entries, texts)
	for tag, n := range l.back {
		key := PropName{n.Set, n.ID, strings.ToLower(n.Text)}
		if have, ok := l.tags[key]; !ok || tag > have {
			l.tags[key] = tag // a later entry replaces an earlier one
		}
	}
}

// Names reads a list of named properties: their sets, the list itself, and the texts it points to.
// Outlook data files and MSG files keep it in the same form.
func Names(sets, entries, texts []byte) map[uint16]PropName {
	out := map[uint16]PropName{}
	le := binary.LittleEndian
	for ; len(entries) >= 8; entries = entries[8:] {
		id, kind, index := le.Uint32(entries), le.Uint16(entries[4:]), le.Uint16(entries[6:])
		if index >= 0x8000 {
			continue
		}
		var n PropName
		switch at := int(kind>>1) - 3; {
		case at >= 0 && at*16+16 <= len(sets):
			n.Set = Set(sets[at*16 : at*16+16])
		case kind>>1 == 1:
			n.Set = SetMAPI
		case kind>>1 == 2:
			n.Set = SetStrings
		default:
			continue
		}
		if kind&1 == 0 {
			n.ID = id
		} else {
			if int64(id)+4 > int64(len(texts)) {
				continue
			}
			size := int64(le.Uint32(texts[id:]))
			if size > 1024 || int64(id)+4+size > int64(len(texts)) {
				continue
			}
			n.Text = utf16le(texts[int64(id)+4 : int64(id)+4+size])
		}
		out[0x8000+index] = n
	}
	return out
}

// tag returns the number this file uses for a named property, or 0.
func (f *File) tag(n PropName) uint16 {
	f.names.load(f)
	n.Text = strings.ToLower(n.Text)
	return f.names.tags[n]
}

// name returns what a property number of 0x8000 or more stands for.
func (f *File) name(tag uint16) (PropName, bool) {
	f.names.load(f)
	n, ok := f.names.back[tag]
	return n, ok
}
