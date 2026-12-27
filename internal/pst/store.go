package pst

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"slices"
	"strings"
	"sync"
	"time"
)

// Name returns the mailbox name stored in the file.
func (f *File) Name() string { return f.store.str(0x3001) }

// Lock returns the checksum of the file's password, or 0 when it has none. OST files hold a
// value there too, but Outlook has no passwords for them.
func (f *File) Lock() uint32 {
	if f.offline {
		return 0
	}
	v, _ := f.store.int(0x67FF)
	return uint32(v)
}

// Protected reports whether Outlook asks for a password before opening the file.
func (f *File) Protected() bool { return f.Lock() != 0 }

// CheckPassword reports whether password opens the file. The file keeps only a checksum of its
// password, and its contents are not encrypted with it.
func (f *File) CheckPassword(password string) bool {
	v := f.Lock()
	if v == 0 {
		return true
	}
	// Outlook hashes the password in the code page of the computer that set it.
	candidates := [][]byte{[]byte(password)}
	if b, ok := windows1252(password); ok {
		candidates = append(candidates, b)
	}
	return slices.ContainsFunc(candidates, func(b []byte) bool { return checksum(b) == v })
}

func windows1252(s string) ([]byte, bool) {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r > 0xff {
			return nil, false
		}
		out = append(out, byte(r))
	}
	return out, true
}

// Folder is a mail folder. Path uses "/" between names and leaves out the hidden top folders,
// whose own path is empty.
type Folder struct {
	ID, Parent    NID
	Name, Path    string
	Class         string // what the folder is for, such as "IPF.Contact"
	Count, Unread int    // items according to the folder itself
	Hidden        bool   // Outlook does not show it
}

// MessageRef locates a message. Offset is where its data starts in the file.
type MessageRef struct {
	ID, Folder NID
	node       node
	Offset     int64
}

// Contents lists what a PST holds.
type Contents struct {
	Folders  []Folder
	Messages []MessageRef // in the order they are stored, so that reading them moves forward
	Problems []error
}

// Contents reads the file's folders and finds its messages.
func (f *File) Contents() Contents {
	var c Contents
	folders := map[NID]*Folder{}
	f.walkNodes(func(id, parent NID, n node) {
		switch id.kind() {
		case kindFolder:
			folder, err := f.folder(id, parent, n)
			if err != nil {
				c.Problems = append(c.Problems, err)
			}
			folders[id] = folder
		case kindMessage:
			ref := MessageRef{ID: id, Folder: parent, node: n, Offset: math.MaxInt64}
			if at, err := f.place(n.data); err == nil {
				ref.Offset = at.offset
			}
			c.Messages = append(c.Messages, ref)
		}
	}, func(err error) { c.Problems = append(c.Problems, err) })

	c.Folders = f.arrange(folders)
	slices.SortStableFunc(c.Messages, func(a, b MessageRef) int {
		switch {
		case a.Offset < b.Offset:
			return -1
		case a.Offset > b.Offset:
			return 1
		}
		return 0
	})
	return c
}

const maxName = 255 // characters of a folder name, the most Outlook allows

func (f *File) folder(id, parent NID, n node) (*Folder, error) {
	folder := &Folder{ID: id, Parent: parent}
	p, err := f.props(n)
	if err != nil {
		return folder, fmt.Errorf("folder %#x: %w", uint32(id), err)
	}
	folder.Name = p.str(0x3001)
	if r := []rune(folder.Name); len(r) > maxName {
		folder.Name = string(r[:maxName])
	}
	folder.Class = p.str(0x3613)
	count, _ := p.int(0x3602)
	unread, _ := p.int(0x3603)
	folder.Count, folder.Unread = int(count), int(unread)
	return folder, nil
}

// arrange works out the paths of folders, and which ones Outlook shows.
func (f *File) arrange(folders map[NID]*Folder) []Folder {
	// The user's folders are inside one folder, which the store names. OST files leave that out.
	top := map[NID]bool{}
	if entry, err := f.store.bytes(0x35E0); err == nil && len(entry) >= 24 {
		top[NID(binary.LittleEndian.Uint32(entry[20:]))] = true
	}
	if f.offline {
		for id, folder := range folders {
			if folder.Name == "IPM_SUBTREE" {
				top[id] = true
			}
		}
	}
	const longest = 1000 // a damaged file could otherwise make every path huge
	out := make([]Folder, 0, len(folders))
	for id, folder := range folders {
		if id == nidRootFolder || top[id] {
			folder.Hidden = true
			out = append(out, *folder)
			continue
		}
		var names []string
		size, at := 0, folder
		for n := 0; at != nil && at.ID != nidRootFolder && !top[at.ID] && n < 100; at, n = folders[at.Parent], n+1 {
			if size > longest {
				continue
			}
			name := strings.ReplaceAll(at.Name, "/", "∕") // "/" separates folders in a path
			if name == "" {
				name = fmt.Sprintf("Unnamed folder %x", uint32(at.ID))
			}
			if size += len(name) + 1; size > longest && len(names) > 0 {
				name = "…"
			}
			names = append(names, name)
		}
		folder.Hidden = len(top) > 0 && at != nil && at.ID == nidRootFolder
		slices.Reverse(names)
		folder.Path = strings.Join(names, "/")
		out = append(out, *folder)
	}
	slices.SortFunc(out, func(a, b Folder) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// Folders lists the folders without looking at every item in the file, so it is quick even for a
// very large one. The top folders come first in the hierarchy; their Path is empty.
func (f *File) Folders() []Folder {
	n, err := f.findNode(nidRootFolder)
	if err != nil {
		return f.Contents().Folders
	}
	folders := map[NID]*Folder{}
	root, _ := f.folder(nidRootFolder, nidRootFolder, n)
	folders[nidRootFolder] = root
	for next := []NID{nidRootFolder}; len(next) > 0; next = next[1:] {
		id := next[0]
		var inside []NID
		list, err := f.findNode(id&^0x1f | kindHierarchy)
		if err == nil {
			err = f.table(list, 0, func(r row) { inside = append(inside, NID(r.id)) })
		}
		if err != nil && !errors.Is(err, errMissing) {
			return f.Contents().Folders
		}
		for _, child := range inside {
			if child.kind() != kindFolder || folders[child] != nil {
				continue
			}
			n, err := f.findNode(child)
			if err != nil {
				continue
			}
			folders[child], _ = f.folder(child, id, n)
			next = append(next, child)
		}
	}
	return f.arrange(folders)
}

// Row is what a list shows about an item.
type Row struct {
	ID                           NID
	Class, Subject, From, To, Cc string
	Date                         time.Time
	Size                         int64
	Unread, Files                bool
	Importance                   int // 0 low, 1 normal, 2 high
}

// List returns the items of a folder from its table of contents, without opening each one.
func (f *File) List(folder NID) ([]Row, error) {
	var out []Row
	var stale []int
	have := map[uint16]bool{}
	n, err := f.findNode(folder&^0x1f | kindContents)
	if err == nil {
		err = f.table(n, 0, func(r row) {
			if len(out) == 0 {
				for _, c := range r.t.cols {
					have[c.tag] = true
				}
			}
			if NID(r.id).kind() != kindMessage {
				return
			}
			flags := r.int(0x0E07)
			importance := 1
			if b, _, err := r.cell(0x0017); err == nil && len(b) >= 4 {
				importance = int(r.int(0x0017))
			}
			e := Row{
				ID: NID(r.id), Class: r.str(0x001A), Subject: cleanSubject(r.str(0x0037)), From: first(r.str(0x0042), r.str(0x0C1A)),
				To: r.str(0x0E04), Cc: r.str(0x0E03), Size: r.int(0x0E08), Unread: flags&1 == 0, Files: flags&0x10 != 0, Importance: importance,
			}
			if e.Date = r.time(0x0039); e.Date.IsZero() {
				e.Date = r.time(0x0E06)
			}
			if f.offline && (r.stale(0x0042) || r.stale(0x0037) || r.stale(0x0E04) || r.stale(0x0E03)) {
				stale = append(stale, len(out))
			}
			out = append(out, e)
		})
	}
	if err != nil && !isPartial(err) {
		// Without a usable table, find the folder's items one by one.
		var broken *ReadError
		if errors.As(err, &broken) {
			return nil, err
		}
		out = nil
		f.walkNodes(func(id, parent NID, _ node) {
			if id.kind() == kindMessage && parent == folder {
				out = append(out, Row{ID: id})
			}
		}, func(error) {})
		have = map[uint16]bool{}
	}
	if have[0x0037] && have[0x0E03] && have[0x0E07] && have[0x001A] && (have[0x0E06] || have[0x0039]) {
		f.fillAll(out, len(stale), func(i int) int { return stale[i] })
		return out, nil
	}
	// Newer OST files leave most of it out of the table.
	f.fillAll(out, len(out), func(i int) int { return i })
	return out, nil
}

// fillAll reads some of the rows from the items themselves.
func (f *File) fillAll(rows []Row, n int, which func(int) int) {
	const workers = 4
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			for i := w; i < n; i += workers {
				f.fill(&rows[which(i)])
			}
		})
	}
	wg.Wait()
}

// fill reads what a list shows from the item itself.
func (f *File) fill(r *Row) {
	p, err := f.nodeProps(r.ID)
	if err != nil {
		if r.Subject == "" {
			r.Subject = "This item can't be read"
		}
		return
	}
	r.Class, r.Subject = p.str(0x001A), cleanSubject(p.str(0x0037))
	r.From, r.To, r.Cc = first(p.str(0x0042), p.str(0x0C1A)), p.str(0x0E04), p.str(0x0E03)
	if r.Date = p.time(0x0039); r.Date.IsZero() {
		r.Date = p.time(0x0E06)
	}
	if n, ok := p.int(0x0E08); ok {
		r.Size = n
	}
	flags, _ := p.int(0x0E07)
	r.Unread, r.Files, r.Importance = flags&1 == 0, flags&0x10 != 0, 1
	if n, ok := p.int(0x0017); ok {
		r.Importance = int(n)
	}
}

// Recipient kinds.
const (
	To  = 1
	Cc  = 2
	Bcc = 3
)

type Recipient struct {
	Kind        int
	Name, Email string

	row row
	p   *props // instead of row, for a Stored message
}

// Message is an email as stored, before its body is made ready for display.
type Message struct {
	Class, Subject, SenderName, SenderEmail string
	MessageID, Headers                      string
	Sent, Received                          time.Time
	Size                                    int64
	Flags                                   int64
	Recipients                              []Recipient
	Text                                    string
	HTML                                    []byte
	RTF                                     []byte // compressed
	HTMLCodepage                            uint32
	Attachments                             []*Attachment
	Problems                                []error // parts that could not be read

	p *props
}

// Attachment is a file attached to a message. Its contents are read on request.
type Attachment struct {
	Name, MIME, ContentID string
	Size                  int64
	Hidden                bool      // used inside the message, not listed by Outlook
	Message               *Message  // set when an email is attached instead of a file
	Link                  string    // where the file is, when the message holds only a link to it
	Modified              time.Time // when the file was last changed, if that was stored

	p       *props
	object  bool  // the data is in a child node of its own
	missing error // why there is no data
	data    node
}

// ErrLinked means the file was never stored in the message.
var ErrLinked = errors.New("this file is not in the email, which only has a link to it")

// Save writes the attached file to w.
func (a *Attachment) Save(w io.Writer) error {
	switch {
	case a.p == nil:
		return fmt.Errorf("%w: attachment", ErrDamaged)
	case a.Link != "":
		return ErrLinked
	case a.missing != nil:
		return a.missing
	case a.object:
		return a.p.f.eachBlock(a.data.data, func(b []byte) error { _, err := w.Write(b); return err })
	}
	return a.p.writeTo(0x3701, w)
}

// Find reads the message with the given id.
func (f *File) Find(id NID) (*Message, error) {
	n, err := f.findNode(id)
	if err != nil {
		return nil, err
	}
	return f.message(n, newBudget())
}

// Parent returns the folder an item is in.
func (f *File) Parent(id NID) (NID, error) {
	e, err := f.find(f.nbt, ptypeNBT, uint64(id))
	if err != nil {
		return 0, err
	}
	at := 24
	if !f.unicode {
		at = 12
	}
	return NID(binary.LittleEndian.Uint32(e[at:])), nil
}

// Read reads a message found by Contents.
func (f *File) Read(ref MessageRef) (*Message, error) { return f.message(ref.node, newBudget()) }

const (
	maxNesting = 8      // emails attached to emails
	maxInside  = 1000   // emails anywhere inside one email
	maxParts   = 10_000 // attachments and recipients of one email and of the emails inside it
)

// budget limits how much one email can hold, against damaged files where emails contain themselves.
type budget struct {
	inside, parts, bytes int
	above                []uint64 // the emails around this one
}

func newBudget() *budget { return &budget{inside: maxInside, parts: maxParts, bytes: 2 * maxNode} }

var errTooMany = fmt.Errorf("%w: the email has too many parts", ErrDamaged)

func (f *File) message(n node, left *budget) (*Message, error) {
	if slices.Contains(left.above, n.data) {
		return nil, fmt.Errorf("%w: an email contains itself", ErrDamaged)
	}
	left.above = append(left.above, n.data)
	defer func() { left.above = left.above[:len(left.above)-1] }()
	p, err := f.props(n)
	if err != nil {
		return nil, err
	}
	m := &Message{p: p}
	m.fill()
	keep := m.keep

	if left.bytes -= len(m.Text) + len(m.HTML) + len(m.RTF); left.bytes < 0 {
		return nil, errTooMany
	}

	if n.sub == 0 {
		return m, nil
	}
	subs, err := p.children()
	keep("message parts", err)
	if t, ok := subs[nidRecipTbl]; ok {
		keep("recipients", f.table(t, p.page, func(r row) {
			if left.parts--; left.parts < 0 {
				return
			}
			m.Recipients = append(m.Recipients, Recipient{
				Kind: int(r.int(0x0C15) & 0xf), Name: first(r.str(0x3001), r.str(0x5FF6)),
				Email: smtp(r.str(0x39FE), r.str(0x3003)), row: r,
			})
		}))
	}
	var ids []NID
	for id := range subs {
		if id.kind() == kindAttach {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for i, id := range ids {
		if left.parts--; left.parts < 0 {
			keep("attachments", errTooMany)
			break
		}
		a, err := f.attachment(subs[id], p.page, left)
		if err != nil {
			keep(fmt.Sprintf("attachment %d", i+1), err)
			a = &Attachment{Name: fmt.Sprintf("Unreadable attachment %d", i+1)}
		}
		m.Attachments = append(m.Attachments, a)
	}
	return m, nil
}

// keep notes a part that could not be read.
func (m *Message) keep(what string, err error) {
	if err != nil && !errors.Is(err, errMissing) {
		m.Problems = append(m.Problems, fmt.Errorf("%s: %w", what, err))
	}
}

// fill reads everything about a message except its recipients and attachments.
func (m *Message) fill() {
	p := m.p
	text := func(what string, tag uint16) string {
		s, err := p.text(tag)
		m.keep(what, err)
		return s
	}
	m.keep("message", p.damage)
	m.Class = p.str(0x001A)
	m.Subject = cleanSubject(text("subject", 0x0037))
	m.SenderName = first(p.str(0x0C1A), p.str(0x0042))
	m.SenderEmail = smtp(p.str(0x5D01), p.str(0x0C1F), p.str(0x5D02), p.str(0x0065))
	m.Headers = p.str(0x007D)
	m.MessageID = p.str(0x1035)
	m.Sent, m.Received = p.time(0x0039), p.time(0x0E06)
	m.Size, _ = p.int(0x0E08)
	m.Flags, _ = p.int(0x0E07)
	if v, ok := p.int(0x3FDE); ok {
		m.HTMLCodepage = uint32(v)
	}
	m.Text = text("text body", 0x1000)
	if v, ok := p.get(0x1013); ok {
		b, err := p.value(v.ref())
		m.keep("HTML body", err)
		switch v.typ {
		case typeString:
			b, m.HTMLCodepage = []byte(utf16le(b)), 65001
		case typeString8:
			m.HTMLCodepage = p.page
		}
		m.HTML = b
	}
	var err error
	m.RTF, err = p.bytes(0x1009)
	m.keep("RTF body", err)
}

func (f *File) attachment(n node, codepage uint32, left *budget) (*Attachment, error) {
	p, err := f.props(n)
	if err != nil {
		return nil, err
	}
	if p.page == 0 {
		p.page = codepage
	}
	a := newAttachment(p)
	method, _ := p.int(0x3705)
	v, stored := p.get(0x3701)
	if method == 5 || v.typ == typeObject {
		// The value says which child node holds the email or the embedded object.
		b, err := p.item(v.ref())
		if err != nil || len(b) < 4 {
			return nil, fmt.Errorf("%w: attached item", ErrDamaged)
		}
		if a.data, err = p.subnode(NID(binary.LittleEndian.Uint32(b))); err != nil {
			return nil, err
		}
		if method != 5 {
			a.object, a.Size = true, f.length(a.data.data)
			return a, nil
		}
		if left.inside--; left.inside < 0 {
			return nil, errTooMany
		}
		if len(left.above) > maxNesting {
			return nil, errors.New("emails are nested too deeply")
		}
		if a.Message, err = f.message(a.data, left); err != nil {
			return nil, err
		}
		a.Size, _ = p.int(0x0E20)
		return a, nil
	}
	if !stored && a.linked(method) {
		return a, nil
	}
	a.Size = p.size(0x3701)
	return a, nil
}

func newAttachment(p *props) *Attachment {
	a := &Attachment{p: p, MIME: p.str(0x370E), ContentID: strings.Trim(p.str(0x3712), "<>")}
	a.Name = first(p.str(0x3707), p.str(0x3704), p.str(0x3001))
	a.Modified = p.time(0x3008)
	hidden, _ := p.int(0x7FFE)
	a.Hidden = hidden != 0
	return a
}

// linked finds out where a file is that was never stored in the message.
func (a *Attachment) linked(method int64) bool {
	if method != 2 && method != 3 && method != 4 && method != 7 {
		return false
	}
	p := a.p
	a.Link = first(p.str(0x370D), p.str(0x3708), p.str(p.f.tag(PropName{SetStrings, 0, "AttachmentProviderEndpointUrl"})), "an unknown place")
	return true
}

// cleanSubject removes the marker Outlook stores in front of a subject to record its "RE:" length.
func cleanSubject(s string) string {
	if r := []rune(s); len(r) >= 2 && r[0] == 1 {
		return string(r[2:])
	}
	return s
}

func first(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// smtp prefers a value that is an internet address over an Exchange directory path.
func smtp(values ...string) string {
	for _, v := range values {
		if strings.Contains(v, "@") {
			return strings.TrimSpace(v)
		}
	}
	return first(values...)
}

// PasswordChecksum returns the value a PST stores for a password. Test files are made with it.
func PasswordChecksum(password string) uint32 {
	return ^crc32.Update(0xffffffff, crc32.IEEETable, []byte(password))
}

// Key returns the id Outlook gave this mailbox when it was created. A moved or renamed copy keeps it.
func (f *File) Key() string {
	b, _ := f.store.bytes(0x0FF9)
	return fmt.Sprintf("%x", b)
}
