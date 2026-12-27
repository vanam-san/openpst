package msg

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nlink-jp/mailparse/cfb"

	"github.com/vanam-san/openpst/internal/pst"
)

const (
	typeString8 = 0x001E
	listName    = "__properties_version1.0"
	valueName   = "__substg1.0_"
	maxNesting  = 8      // emails attached to emails
	maxParts    = 10_000 // attachments and recipients of one email and of the emails inside it
)

// Is reports whether b starts like a compound file, which every MSG file is.
func Is(b []byte) bool { return bytes.HasPrefix(b, []byte("\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1")) }

// ErrNotMSG means a file is something else, such as an old Word document.
var ErrNotMSG = errors.New("this is not an MSG file")

type reader struct {
	f     *cfb.File
	size  int64
	left  int64 // bytes of values still allowed, against files whose values share their data
	parts int
}

// Read reads a MSG file. Parts that are damaged are listed in the message's problems.
func Read(b []byte) (*pst.Message, error) {
	f, err := cfb.OpenBytes(b, cfb.Limits{MaxSize: int64(len(b)) + 1, MaxEntries: 1 << 20})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotMSG, err)
	}
	if f.Root == nil || f.Root.Child(listName) == nil {
		return nil, ErrNotMSG
	}
	r := &reader{f: f, size: int64(len(b)), left: 4*int64(len(b)) + 1<<20, parts: maxParts}
	names := map[uint16]pst.PropName{}
	if at := f.Root.Child("__nameid_version1.0"); at != nil {
		get := func(name string) []byte {
			b, _ := f.ReadStream(at.Child(valueName + name)) // what is missing has no names
			return b
		}
		names = pst.Names(get("00020102"), get("00030102"), get("00040102"))
	}
	m := r.message(f.Root, 32, 0)
	for _, x := range f.Issues {
		m.Problems = append(m.Problems, errors.New(x.Detail))
	}
	return pst.NewMessage(m, names), nil
}

func (r *reader) message(at *cfb.Entry, head, depth int) pst.Stored {
	var m pst.Stored
	problem := func(what string, err error) {
		if err != nil {
			m.Problems = append(m.Problems, fmt.Errorf("%s: %w", what, err))
		}
	}
	var err error
	m.Props, err = r.values(at, head)
	problem("message", err)
	var people, files []*cfb.Entry
	for _, e := range at.Children {
		switch name := strings.ToLower(e.Name); {
		case e.Type != cfb.TypeStorage:
		case strings.HasPrefix(name, "__recip_version1.0_#"):
			people = append(people, e)
		case strings.HasPrefix(name, "__attach_version1.0_#"):
			files = append(files, e)
		}
	}
	byName := func(a, b *cfb.Entry) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) }
	slices.SortStableFunc(people, byName)
	slices.SortStableFunc(files, byName)
	for i, e := range people {
		if r.parts--; r.parts < 0 {
			problem("recipients", errTooMany)
			break
		}
		list, err := r.values(e, 8)
		problem(fmt.Sprintf("recipient %d", i+1), err)
		m.Recipients = append(m.Recipients, list)
	}
	for i, e := range files {
		if r.parts--; r.parts < 0 {
			problem("attachments", errTooMany)
			break
		}
		what := fmt.Sprintf("attachment %d", i+1)
		list, err := r.values(e, 8)
		problem(what, err)
		file := pst.StoredFile{Props: list}
		if inside := e.Child(valueName + "3701000D"); inside != nil && inside.Type == cfb.TypeStorage && inside.Child(listName) != nil {
			if depth >= maxNesting {
				problem(what, errors.New("emails are nested too deeply"))
			} else {
				inner := r.message(inside, 24, depth+1)
				file.Message = &inner
			}
		}
		m.Files = append(m.Files, file)
	}
	return m
}

var errTooMany = errors.New("the email has too many parts")

// values reads the property list of a message, recipient or attachment.
func (r *reader) values(at *cfb.Entry, head int) ([]pst.Value, error) {
	streams := make(map[string]*cfb.Entry, len(at.Children))
	for _, e := range at.Children {
		if e.Type == cfb.TypeStream {
			if name := strings.ToUpper(e.Name); streams[name] == nil {
				streams[name] = e
			}
		}
	}
	le := binary.LittleEndian
	var out []pst.Value
	seen := map[uint16]bool{}
	list, bad := r.f.ReadStream(streams[strings.ToUpper(listName)])
	if len(list) < head && bad == nil {
		bad = errors.New("the list of properties is cut off")
	}
	note := func(err error) {
		if bad == nil {
			bad = err
		}
	}
	add := func(tag, typ uint16) bool {
		e := streams[strings.ToUpper(fmt.Sprintf("%s%04X%04X", valueName, tag, typ))]
		if e == nil || seen[tag] {
			return false
		}
		v := pst.Value{Tag: tag, Type: typ, Size: min(e.Size, r.size)}
		v.Data = func() ([]byte, error) { return r.stream(e) }
		if typ == multi|typeString || typ == multi|typeString8 || typ == multi|typeBinary {
			v.Data, v.Size = r.several(streams, e, tag, typ)
		}
		if r.left -= v.Size; r.left < 0 {
			note(errors.New("values share the same data"))
			return false
		}
		seen[tag] = true
		out = append(out, v)
		return true
	}
	for list = list[min(head, len(list)):]; len(list) >= 16; list = list[16:] {
		typ, tag := le.Uint16(list), le.Uint16(list[2:])
		size := 0
		switch typ {
		case 0x0002, 0x000B:
			size = 2
		case typeInt32, 0x0004, 0x000A:
			size = 4
		case 0x0005, 0x0006, 0x0007, 0x0014, 0x0040:
			size = 8
		}
		if size == 0 {
			if !add(tag, typ) && !seen[tag] && typ != typeObject && needed[tag] {
				note(fmt.Errorf("the value 0x%04X is missing", tag))
			}
			continue
		}
		if !seen[tag] {
			seen[tag] = true
			b := slices.Clone(list[8 : 8+size])
			out = append(out, pst.Value{Tag: tag, Type: typ, Size: int64(size), Data: func() ([]byte, error) { return b, nil }})
		}
	}
	// A damaged list can leave out values that are still in the file.
	for _, e := range at.Children {
		name, ok := strings.CutPrefix(strings.ToUpper(e.Name), strings.ToUpper(valueName))
		if e.Type != cfb.TypeStream || !ok || len(name) != 8 {
			continue
		}
		if n, err := strconv.ParseUint(name, 16, 32); err == nil {
			add(uint16(n>>16), uint16(n))
		}
	}
	return out, bad
}

// needed are the values an email is not complete without: its texts and the contents of a file.
var needed = map[uint16]bool{0x1000: true, 0x1009: true, 0x1013: true, 0x3701: true}

func (r *reader) stream(e *cfb.Entry) ([]byte, error) {
	b, err := r.f.ReadStream(e)
	if err != nil {
		return b, fmt.Errorf("%w: %w", pst.ErrDamaged, err)
	}
	return b, nil
}

// several returns a list of texts or binary values, each of which has a stream of its own.
func (r *reader) several(streams map[string]*cfb.Entry, sizes *cfb.Entry, tag, typ uint16) (func() ([]byte, error), int64) {
	step := int64(4)
	if typ == multi|typeBinary {
		step = 8
	}
	var parts []*cfb.Entry
	total := int64(4)
	for i := range min(sizes.Size/step, maxParts) {
		e := streams[strings.ToUpper(fmt.Sprintf("%s%04X%04X-%08X", valueName, tag, typ, i))]
		if e == nil {
			break
		}
		parts = append(parts, e)
		total += 4 + min(e.Size, r.size)
	}
	return func() ([]byte, error) {
		var list [][]byte
		var bad error
		for _, e := range parts {
			b, err := r.stream(e)
			if err != nil {
				bad = err
			}
			switch typ {
			case multi | typeString:
				if len(b) >= 2 && b[len(b)-1] == 0 && b[len(b)-2] == 0 {
					b = b[:len(b)-2]
				}
			case multi | typeString8:
				b = bytes.TrimSuffix(b, []byte{0})
			}
			list = append(list, b)
		}
		return pst.Join(list), bad
	}, total
}
