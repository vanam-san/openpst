package pst

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const files = "../../testdata/files/"

type manifest struct {
	Emails, Attachments int
	Folders             map[string]int
	Messages            []struct {
		Folder, Subject, From string
		Sent                  time.Time
		Html                  bool
		Attachments           []struct {
			Name   string
			Size   int64
			Sha256 string
		}
	}
}

func open(t testing.TB, path string) *File {
	t.Helper()
	f, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

// checkSmall compares every email in a copy of small.pst with the generator's own record.
func checkSmall(t *testing.T, f *File) {
	t.Helper()
	raw, err := os.ReadFile(files + "small.json")
	if err != nil {
		t.Fatal(err)
	}
	var want manifest
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	c := f.Contents()
	if len(c.Problems) > 0 {
		t.Fatal(c.Problems)
	}
	if len(c.Messages) != want.Emails {
		t.Fatalf("found %d emails, want %d", len(c.Messages), want.Emails)
	}
	paths := map[NID]string{}
	for _, folder := range c.Folders {
		paths[folder.ID] = folder.Path
	}
	got, folders := map[string]*Message{}, map[string]string{}
	for _, ref := range c.Messages {
		m, err := f.Read(ref)
		if err != nil {
			t.Fatal(err)
		}
		if len(m.Problems) > 0 {
			t.Fatal(m.Problems)
		}
		got[m.Subject], folders[m.Subject] = m, paths[ref.Folder]
	}
	for i, w := range want.Messages {
		m := got[w.Subject]
		if m == nil {
			t.Fatalf("email %q is missing", w.Subject)
		}
		if folders[w.Subject] != w.Folder || m.SenderEmail != w.From || !m.Sent.Equal(w.Sent) || len(m.HTML) > 0 != w.Html {
			t.Errorf("%q: folder %q, from %q, sent %v, html %v", w.Subject, folders[w.Subject], m.SenderEmail, m.Sent, len(m.HTML) > 0)
		}
		if len(m.Recipients) != map[bool]int{true: 2, false: 1}[i%5 == 0] || !strings.Contains(m.Recipients[0].Email, "@") {
			t.Errorf("%q: recipients %+v", w.Subject, m.Recipients)
		}
		if !strings.Contains(m.Text, "Reference token") {
			t.Errorf("%q: body %q", w.Subject, m.Text)
		}
		if len(m.Attachments) != len(w.Attachments) {
			t.Fatalf("%q: %d attachments, want %d", w.Subject, len(m.Attachments), len(w.Attachments))
		}
		for j, a := range w.Attachments {
			var b bytes.Buffer
			if err := m.Attachments[j].Save(&b); err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(b.Bytes())
			if m.Attachments[j].Name != a.Name || m.Attachments[j].Size != a.Size || hex.EncodeToString(sum[:]) != a.Sha256 {
				t.Errorf("%q: attachment %q (%d bytes) differs from %q", w.Subject, m.Attachments[j].Name, b.Len(), a.Name)
			}
		}
	}
}

func TestSmall(t *testing.T) { checkSmall(t, open(t, files+"small.pst")) }

// TestEncodings rewrites small.pst with each block encoding and reads it back.
func TestEncodings(t *testing.T) {
	plain, err := os.ReadFile(files + "small.pst")
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []byte{cryptPermute, cryptCyclic} {
		data := bytes.Clone(plain)
		f := open(t, files+"small.pst")
		var walk func(off int64)
		walk = func(off int64) {
			entries, size, level, err := f.page(off, ptypeBBT)
			if err != nil {
				t.Fatal(err)
			}
			for ; len(entries) > 0; entries = entries[size:] {
				if level > 0 {
					walk(int64(f.id(entries[16:])))
					continue
				}
				bid, at, n := f.id(entries), int(f.id(entries[8:])), int(binary.LittleEndian.Uint16(entries[16:]))
				if internal(bid) {
					continue
				}
				block := data[at : at+n]
				if method == cryptCyclic {
					cyclic(block, uint32(bid)) // the same steps encode and decode
				} else {
					for i, b := range block {
						block[i] = mpbbCrypt[b]
					}
				}
				binary.LittleEndian.PutUint32(data[at+(n+16+63)&^63-12:], checksum(block))
			}
		}
		walk(f.bbt)
		data[513] = method
		encoded, err := OpenReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		t.Run(encoded.Encoding(), func(t *testing.T) { checkSmall(t, encoded) })
	}
}

func TestCyclicIsSymmetric(t *testing.T) {
	want := []byte("The same steps encode and decode this text, for any block id.")
	got := bytes.Clone(want)
	cyclic(got, 0x12345678)
	if bytes.Equal(got, want) {
		t.Fatal("text was not encoded")
	}
	cyclic(got, 0x12345678)
	if !bytes.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}

// TestANSI reads a real file from an Outlook version before 2003.
func TestANSI(t *testing.T) {
	f := open(t, "../../testdata/samples/ansi.pst")
	if f.Format() != "ANSI" || f.Encoding() != "compressible" {
		t.Fatal(f.Format(), f.Encoding())
	}
	c := f.Contents()
	if len(c.Messages) != 1 || len(c.Problems) > 0 {
		t.Fatal(len(c.Messages), c.Problems)
	}
	m, err := f.Read(c.Messages[0])
	if err != nil || len(m.Problems) > 0 {
		t.Fatal(err, m.Problems)
	}
	if m.Class != "IPM.Appointment" || m.Subject == "" {
		t.Fatalf("class %q, subject %q", m.Class, m.Subject)
	}
}

func TestPassword(t *testing.T) {
	f := open(t, files+"protected.pst")
	if !f.Protected() {
		t.Fatal("not reported as protected")
	}
	if f.CheckPassword("") || f.CheckPassword("Harbour-test-42") {
		t.Fatal("wrong password accepted")
	}
	if !f.CheckPassword("harbour-test-42") { // recorded in testdata/variants/main.go
		t.Fatal("right password refused")
	}
	checkSmall(t, f)

	if f := open(t, files+"small.pst"); f.Protected() || !f.CheckPassword("anything") {
		t.Fatal("a file without a password asked for one")
	}
	// A file protected by Outlook itself.
	if f := open(t, "../../testdata/samples/outlook-password.pst"); !f.Protected() || f.CheckPassword("wrong") {
		t.Fatal("real protected file was not recognised")
	}
}

func TestDamagedEmail(t *testing.T) {
	f := open(t, files+"damaged.pst")
	c := f.Contents()
	var damaged []*Message
	for _, ref := range c.Messages {
		m, err := f.Read(ref)
		if err != nil {
			t.Fatal(err)
		}
		if len(m.Problems) > 0 {
			damaged = append(damaged, m)
		}
	}
	if len(c.Messages) != 200 || len(damaged) != 1 {
		t.Fatalf("%d emails, %d damaged", len(c.Messages), len(damaged))
	}
	if !errors.Is(damaged[0].Problems[0], ErrDamaged) || !strings.HasSuffix(damaged[0].Subject, "000052") ||
		!strings.Contains(damaged[0].Text, "Reference ") || damaged[0].SenderEmail == "" {
		t.Fatalf("%q: %v", damaged[0].Subject, damaged[0].Problems)
	}
}

func TestRefusedFiles(t *testing.T) {
	small, err := os.ReadFile(files + "small.pst")
	if err != nil {
		t.Fatal(err)
	}
	change := func(at int, b ...byte) []byte { out := bytes.Clone(small); copy(out[at:], b); return out }
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"empty":       {nil, ErrNotPST},
		"text":        {[]byte("just some text, nothing like a mailbox"), ErrNotPST},
		"new version": {change(10, 40, 0), ErrVersion},
		"header only": {small[:100], ErrDamaged},
		"cut short":   {small[:3000], ErrDamaged},
	} {
		if _, err := OpenReader(bytes.NewReader(c.data), int64(len(c.data))); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
}

// TestSourceUnchanged proves that reading leaves the file alone.
func TestSourceUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "copy.pst")
	before, _ := os.ReadFile(files + "small.pst")
	if err := os.WriteFile(path, before, 0o400); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	checkSmall(t, open(t, path))
	after, _ := os.ReadFile(path)
	if now, _ := os.Stat(path); !bytes.Equal(before, after) || !now.ModTime().Equal(info.ModTime()) {
		t.Fatal("the file changed")
	}
}

// readAll touches everything reachable, for fuzzing.
func readAll(f *File) {
	f.Name()
	f.CheckPassword("x")
	for _, ref := range f.Contents().Messages {
		if m, err := f.Read(ref); err == nil {
			m.Properties()
			for _, a := range m.Attachments {
				if a.Message == nil {
					_ = a.Save(discard{})
				}
			}
		}
	}
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

// FuzzDamage changes bytes of a real file and repairs the checksums around them, so the
// damage reaches the code behind the checks.
func FuzzDamage(f *testing.F) {
	small, err := os.ReadFile("../../testdata/samples/ansi.pst")
	if err != nil {
		f.Fatal(err)
	}
	// Where every block and index page is, to repair their checksums.
	clean, err := OpenReader(bytes.NewReader(small), int64(len(small)))
	if err != nil {
		f.Fatal(err)
	}
	type span struct{ at, size, crc int }
	var spans []span
	var walk func(off int64, kind byte)
	walk = func(off int64, kind byte) {
		entries, size, level, err := clean.page(off, kind)
		if err != nil {
			f.Fatal(err)
		}
		spans = append(spans, span{int(off), 500, int(off) + 508})
		for ; len(entries) > 0; entries = entries[size:] {
			if level > 0 {
				walk(int64(clean.id(entries[8:])), kind)
			} else if kind == ptypeBBT {
				at, n := int(clean.id(entries[4:])), int(binary.LittleEndian.Uint16(entries[8:]))
				spans = append(spans, span{at, n, at + (n+12+63)&^63 - 4})
			}
		}
	}
	walk(clean.nbt, ptypeNBT)
	walk(clean.bbt, ptypeBBT)
	for _, s := range spans {
		f.Add(uint32(s.at), []byte{1})
	}
	f.Fuzz(func(t *testing.T, at uint32, change []byte) {
		data := bytes.Clone(small)
		copy(data[int(at)%len(data):], change)
		for _, s := range spans {
			binary.LittleEndian.PutUint32(data[s.crc:], checksum(data[s.at:s.at+s.size]))
		}
		slow := time.AfterFunc(5*time.Second, func() { panic("reading took too long") })
		defer slow.Stop()
		if p, err := OpenReader(bytes.NewReader(data), int64(len(data))); err == nil {
			readAll(p)
		}
	})
}

// FuzzHeap feeds damaged property lists and tables straight to their parsers.
func FuzzHeap(f *testing.F) {
	p := open(f, files+"small.pst")
	for _, id := range []NID{nidStore, 0x61, 0x60F, 0x12D} {
		if n, err := p.findNode(id); err == nil {
			if b, err := p.blocks(n.data); err == nil {
				f.Add(b[0])
			}
		}
	}
	f.Fuzz(func(t *testing.T, block []byte) {
		small := &File{unicode: true, cache: newCache(bytes.NewReader(nil), 0)}
		h := &heap{f: small, blocks: [][]byte{block}, subs: map[NID]node{}}
		if len(block) < 12 {
			return
		}
		root := binary.LittleEndian.Uint32(block[4:])
		list := &props{heap: h}
		_ = h.tree(root, 2, 6, func(rec []byte) {
			list.list = append(list.list, prop{binary.LittleEndian.Uint16(rec), binary.LittleEndian.Uint16(rec[2:]), [4]byte(rec[4:8])})
		})
		for _, v := range list.list {
			small.describe(v.tag, v.typ, v.raw[:], 0, 9)
		}
		_ = h.rows(root, 1252, func(r row) {
			for _, c := range r.t.cols {
				r.str(c.tag)
				r.stale(c.tag)
				r.int(c.tag)
			}
		})
	})
}

// tiny writes just enough of a PST to test how strange files are read.
type tiny struct {
	buf    []byte
	blocks [][3]uint64
}

func newTiny() *tiny { return &tiny{buf: make([]byte, 1024)} }

func (w *tiny) block(bid uint64, d []byte) {
	le := binary.LittleEndian
	b := make([]byte, (len(d)+16+63)&^63)
	copy(b, d)
	t := b[len(b)-16:]
	le.PutUint16(t, uint16(len(d)))
	le.PutUint32(t[4:], checksum(d))
	le.PutUint64(t[8:], bid)
	w.blocks = append(w.blocks, [3]uint64{bid, uint64(len(w.buf)), uint64(len(d))})
	w.buf = append(w.buf, b...)
}

func (w *tiny) tree(kind byte, size int, entries [][]byte) int64 {
	for level := byte(0); ; level++ {
		var up [][]byte
		most := 488 / size
		for i := 0; i < len(entries); i += most {
			for len(w.buf)%pageSize != 0 {
				w.buf = append(w.buf, 0)
			}
			p := make([]byte, pageSize)
			some := entries[i:min(i+most, len(entries))]
			for j, e := range some {
				copy(p[j*size:], e)
			}
			p[488], p[490], p[491], p[496], p[497] = byte(len(some)), byte(size), level, kind, kind
			binary.LittleEndian.PutUint32(p[500:], checksum(p[:496]))
			e := make([]byte, 24)
			copy(e, some[0][:8])
			binary.LittleEndian.PutUint64(e[16:], uint64(len(w.buf)))
			w.buf = append(w.buf, p...)
			up = append(up, e)
		}
		if len(up) == 1 {
			return int64(len(w.buf) - pageSize)
		}
		entries, size = up, 24
	}
}

// file finishes the PST. Each node is its id, data block, child list and parent.
func (w *tiny) file(nodes ...[4]uint64) *File {
	le := binary.LittleEndian
	var n, b [][]byte
	for _, x := range nodes {
		e := make([]byte, 32)
		le.PutUint64(e, x[0])
		le.PutUint64(e[8:], x[1])
		le.PutUint64(e[16:], x[2])
		le.PutUint32(e[24:], uint32(x[3]))
		n = append(n, e)
	}
	for _, x := range w.blocks {
		e := make([]byte, 24)
		le.PutUint64(e, x[0])
		le.PutUint64(e[8:], x[1])
		le.PutUint16(e[16:], uint16(x[2]))
		b = append(b, e)
	}
	f := &File{unicode: true}
	f.nbt, f.bbt = w.tree(ptypeNBT, 32, n), w.tree(ptypeBBT, 24, b)
	f.cache = newCache(bytes.NewReader(w.buf), int64(len(w.buf)))
	f.store = &props{heap: &heap{f: f}}
	return f
}

// list makes a property list. Values longer than four bytes are items, numbered 0x60, 0x80 and so on.
func list(entries []byte, items ...[]byte) []byte {
	le := binary.LittleEndian
	head := []byte{0xB5, 2, 6, 0, 0x40, 0, 0, 0}
	if len(entries) == 0 {
		head[4] = 0
	}
	b := make([]byte, 12)
	b[2], b[3] = 0xEC, 0xBC
	le.PutUint32(b[4:], 0x20)
	var at []uint16
	all := append([][]byte{head, entries}, items...)
	for _, i := range all {
		at = append(at, uint16(len(b)))
		b = append(b, i...)
	}
	at = append(at, uint16(len(b)))
	if len(b)%2 == 1 {
		b = append(b, 0)
	}
	le.PutUint16(b, uint16(len(b)))
	b = le.AppendUint32(b, uint32(len(all)))
	for _, o := range at {
		b = le.AppendUint16(b, o)
	}
	return b
}

func children(entries ...[3]uint64) []byte {
	b := []byte{2, 0, byte(len(entries)), 0, 0, 0, 0, 0}
	for _, e := range entries {
		for _, v := range e {
			b = binary.LittleEndian.AppendUint64(b, v)
		}
	}
	return b
}

// TestEmailInsideItself reads a small file whose email is attached to itself many times over.
func TestEmailInsideItself(t *testing.T) {
	for name, bodies := range map[string]int{"same email": 1, "copies": 9} {
		w := newTiny()
		attached := []byte{0x01, 0x37, 0x0D, 0, 0x60, 0, 0, 0, 0x05, 0x37, 3, 0, 5, 0, 0, 0}
		w.block(8, list(attached, []byte{0x24, 0, 0, 0, 1, 0, 0, 0}))
		for i := range uint64(bodies) {
			w.block(100+i*4, list(nil))
		}
		for i := range uint64(bodies) {
			var many [][3]uint64
			for a := range uint64(40) {
				many = append(many, [3]uint64{0x8005 + a*32, 8, 602 + i*4})
			}
			w.block(302+i*4, children(many...))
		}
		for i := range uint64(bodies) {
			next := (i + 1) % uint64(bodies)
			w.block(602+i*4, children([3]uint64{0x24, 100 + next*4, 302 + next*4}))
		}
		f := w.file([4]uint64{0x200004, 100, 302, 0x8022})
		start := time.Now()
		m, err := f.Find(0x200004)
		if err != nil || len(m.Problems) == 0 {
			t.Fatal(name, err, m)
		}
		if took := time.Since(start); took > 3*time.Second {
			t.Errorf("%s: reading took %v", name, took)
		}
	}
}

// TestLongFolderNames checks that nested folders with long names don't multiply into huge paths.
func TestLongFolderNames(t *testing.T) {
	w := newTiny()
	w.block(4, list([]byte{0x01, 0x30, 0x1F, 0, 0x60, 0, 0, 0}, bytes.Repeat([]byte{'n', 0}, 3500)))
	var nodes [][4]uint64
	for i := range uint64(1500) {
		parent := uint64(0x8022)
		if i%100 > 0 {
			parent += (i - 1) * 32
		}
		nodes = append(nodes, [4]uint64{0x8022 + i*32, 4, 0, parent})
	}
	f, size := w.file(nodes...), 0
	c := f.Contents()
	for _, folder := range c.Folders {
		size += len(folder.Path)
	}
	if len(c.Folders) != 1500 || size > 4<<20 {
		t.Errorf("%d folders have %d bytes of paths", len(c.Folders), size)
	}
}

// TestObjectsAndLinks reads an embedded object and a file that is only linked to.
func TestObjectsAndLinks(t *testing.T) {
	w := newTiny()
	w.block(4, list(nil))
	w.block(8, list([]byte{0x01, 0x37, 0x0D, 0, 0x60, 0, 0, 0, 0x05, 0x37, 3, 0, 6, 0, 0, 0}, []byte{0x3F, 0x80, 0, 0, 0x88, 0x13, 0, 0}))
	w.block(12, list([]byte{0x05, 0x37, 3, 0, 7, 0, 0, 0, 0x0D, 0x37, 0x1F, 0, 0x60, 0, 0, 0}, []byte("h\x00:\x00/\x00/\x00x\x00")))
	w.block(16, bytes.Repeat([]byte("x"), 5000))
	w.block(22, children([3]uint64{0x803F, 16, 0}))
	w.block(26, children([3]uint64{0x8005, 8, 22}, [3]uint64{0x8025, 12, 0}))
	m, err := w.file([4]uint64{0x200004, 4, 26, 0x8022}).Find(0x200004)
	if err != nil || len(m.Attachments) != 2 || len(m.Problems) > 0 {
		t.Fatal(err, m)
	}
	var b bytes.Buffer
	if err := m.Attachments[0].Save(&b); err != nil || b.Len() != 5000 || m.Attachments[0].Size != 5000 {
		t.Errorf("object: %v, %d bytes, listed as %d", err, b.Len(), m.Attachments[0].Size)
	}
	if a := m.Attachments[1]; a.Link != "h://x" || !errors.Is(a.Save(&b), ErrLinked) {
		t.Errorf("link %q", a.Link)
	}
}

func TestDecodeDamagedText(t *testing.T) {
	for name, c := range map[string]struct {
		in   string
		page uint32
		want string
	}{
		"one bad byte": {"caf\xC3\xA9 \xFF na\xC3\xAFve", 65001, "café \uFFFD naïve"},
		"cut letter":   {"caf\xC3\xA9 \xC3", 0, "café \uFFFD"},
		"windows-1252": {"caf\xE9", 0, "café"}, "marked wrongly": {"caf\xE9", 65001, "café"},
	} {
		if got := Decode([]byte(c.in), c.page); got != c.want {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

// TestFolderLists compares the quick folder and item lists with reading everything.
func TestFolderLists(t *testing.T) {
	for _, path := range []string{files + "small.pst", "../../testdata/samples/ansi.pst", "../../testdata/samples/outlook-password.pst"} {
		f := open(t, path)
		c := f.Contents()
		if got := f.Folders(); len(got) == 0 || len(got) > len(c.Folders) {
			t.Errorf("%s: %d folders, want %d", path, len(got), len(c.Folders))
		} else {
			for _, folder := range got {
				if !slices.Contains(c.Folders, folder) {
					t.Errorf("%s: folder %+v differs", path, folder)
				}
			}
		}
		for _, folder := range c.Folders {
			want := map[NID]bool{}
			for _, ref := range c.Messages {
				if ref.Folder == folder.ID {
					want[ref.ID] = true
				}
			}
			rows, err := f.List(folder.ID)
			if err != nil || len(rows) != len(want) {
				t.Fatalf("%s %s: %d items, want %d, %v", path, folder.Path, len(rows), len(want), err)
			}
			for _, r := range rows {
				m, err := f.Find(r.ID)
				if err != nil || !want[r.ID] {
					t.Fatal(r.ID, err)
				}
				if r.Subject != m.Subject || !r.Date.Equal(m.Sent) && !r.Date.Equal(m.Received) || r.Class != m.Class || r.Files != (len(m.Attachments) > 0) {
					t.Fatalf("%s: row %+v differs from %q %v %q", path, r, m.Subject, m.Sent, m.Class)
				}
			}
		}
	}
}

// TestOST reads a file made by Outlook 2013. It is not part of the project; see testdata/README.md.
func TestOST(t *testing.T) {
	path := os.Getenv("OPENPST_OST")
	if path == "" {
		t.Skip("OPENPST_OST is not set")
	}
	f := open(t, path)
	c := f.Contents()
	if !f.Offline() || !f.large || f.Protected() || len(c.Problems) > 0 || len(c.Messages) == 0 {
		t.Fatal(f.Format(), c.Problems, len(c.Messages))
	}
	for _, ref := range c.Messages {
		if m, err := f.Read(ref); err != nil || len(m.Problems) > 0 || m.Subject == "" || m.Text == "" && len(m.HTML) == 0 {
			t.Fatal(err, m)
		}
	}
	paths := map[string]Folder{}
	for _, folder := range f.Folders() {
		paths[folder.Path] = folder
	}
	inbox := paths["Inbox"]
	rows, err := f.List(inbox.ID)
	if err != nil || len(rows) != inbox.Count || rows[0].Subject == "" || rows[0].Date.IsZero() || inbox.Hidden {
		t.Fatal(rows, err, paths)
	}
	for _, r := range rows {
		m, err := f.Find(r.ID)
		if err != nil {
			t.Fatal(err)
		}
		if r.Subject != m.Subject || r.From != first(m.Str(0x0042), m.Str(0x0C1A)) {
			t.Errorf("the list shows %q from %q, the item %q from %q: %v", r.Subject, r.From, m.Subject, m.Str(0x0042), err)
		}
	}
}

// TestLargePages turns small.pst into the format of newer OST files and reads it back.
func TestLargePages(t *testing.T) {
	data := enlarge(t, open(t, files+"small.pst"))
	f, err := OpenReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	checkSmall(t, f)
}

// enlarge writes a file again with large pages and compressed blocks. References between heap
// blocks differ in that format, but small.pst keeps every property list in a single block.
func enlarge(t testing.TB, f *File) []byte {
	le := binary.LittleEndian
	out := make([]byte, 4096)
	head, _ := f.cache.view(0, 564)
	copy(out, head)
	copy(out[8:], "SO")
	le.PutUint16(out[10:], 36)
	var blocks, nodes [][]byte
	var walk func(off int64, kind byte)
	walk = func(off int64, kind byte) {
		entries, size, level, err := f.page(off, kind)
		if err != nil {
			t.Fatal(err)
		}
		for ; len(entries) > 0; entries = entries[size:] {
			if level > 0 {
				walk(int64(f.id(entries[16:])), kind)
				continue
			}
			e := bytes.Clone(entries[:size])
			if kind == ptypeNBT {
				nodes = append(nodes, e)
				continue
			}
			bid := f.id(e)
			d, err := f.block(bid)
			if err != nil {
				t.Fatal(err)
			}
			full := len(d)
			var z bytes.Buffer
			c := zlib.NewWriter(&z)
			c.Write(d)
			c.Close()
			if z.Len() < full {
				d = z.Bytes()
			}
			b := make([]byte, (len(d)+24+511)&^511)
			copy(b, d)
			tail := b[len(b)-24:]
			le.PutUint16(tail, uint16(len(d)))
			le.PutUint32(tail[4:], checksum(d))
			le.PutUint64(tail[8:], bid)
			le.PutUint64(e[8:], uint64(len(out)))
			le.PutUint16(e[16:], uint16(len(d)))
			le.PutUint16(e[18:], uint16(full))
			out = append(out, b...)
			blocks = append(blocks, e)
		}
	}
	walk(f.bbt, ptypeBBT)
	walk(f.nbt, ptypeNBT)
	tree := func(kind byte, size int, entries [][]byte) uint64 {
		for level := byte(0); ; level++ {
			var up [][]byte
			for most := 4056 / size; len(entries) > 0; entries = entries[min(most, len(entries)):] {
				for len(out)%4096 != 0 {
					out = append(out, 0)
				}
				p, some := make([]byte, 4096), entries[:min(most, len(entries))]
				for i, e := range some {
					copy(p[i*size:], e)
				}
				le.PutUint16(p[4056:], uint16(len(some)))
				p[4060], p[4061], p[4072], p[4073] = byte(size), level, kind, kind
				le.PutUint32(p[4076:], checksum(p[:4072]))
				e := make([]byte, 24)
				copy(e, some[0][:8])
				le.PutUint64(e[16:], uint64(len(out)))
				out, up = append(out, p...), append(up, e)
			}
			if len(up) == 1 {
				return uint64(len(out) - 4096)
			}
			entries, size = up, 24
		}
	}
	le.PutUint64(out[224:], tree(ptypeNBT, 32, nodes))
	le.PutUint64(out[240:], tree(ptypeBBT, 24, blocks))
	return out
}
