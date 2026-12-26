package index

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"strings"
	"sync"
	"unicode"
)

// Query is what the user searches for. Empty fields match everything.
type Query struct {
	Text      string  `json:"text"`      // words in the subject, message or attachment names
	Sender    string  `json:"sender"`    // part of the sender's name or address
	Recipient string  `json:"recipient"` // part of a recipient's name or address
	From      int64   `json:"from"`      // sent at or after, Unix seconds
	Until     int64   `json:"until"`     // sent before, Unix seconds
	Files     bool    `json:"files"`     // only emails with attachments
	Kind      string  `json:"kind"`      // only this kind of item, one of Kinds; empty means every kind
	Sources   []int64 `json:"sources"`   // only these files
	Folders   []int64 `json:"folders"`   // only these folders; empty means every folder
	Oldest    bool    `json:"oldest"`    // oldest first instead of newest first
}

// entry holds what is needed to filter and order an email without reading the database.
type entry struct {
	id, sent       int64
	source, folder int32
	files          bool
	kind           uint8
}

// columns keeps an entry for every searchable email in date order. A million emails take about
// 32 MB, and in return any search can be filtered, counted and sorted in milliseconds.
type columns struct {
	change sync.Mutex // held while reading the database or removing entries, so neither undoes the other
	mu     sync.RWMutex
	loaded bool
	sorted []entry
	max    int64 // highest id
}

func (c *columns) load(db *sql.DB, source int64) error {
	c.change.Lock()
	defer c.change.Unlock()
	where, args := "source IN (SELECT id FROM sources WHERE status IN (?, ?))", []any{Ready, Changed}
	if source != 0 {
		c.mu.RLock()
		loaded := c.loaded
		c.mu.RUnlock()
		if !loaded {
			return nil // the first search loads everything
		}
		where, args = "source = ?", []any{source}
	}
	rows, err := db.Query("SELECT id, sent, source, folder, files, kind FROM emails INDEXED BY emails_by_source WHERE "+where, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	var added []entry
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.id, &e.sent, &e.source, &e.folder, &e.files, &e.kind); err != nil {
			return err
		}
		added = append(added, e)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if source == 0 {
		c.sorted = nil
		c.loaded = true
	}
	// A new slice, because searches may still be reading the old one.
	all := added
	for _, e := range c.sorted {
		if int64(e.source) != source {
			all = append(all, e)
		}
	}
	all = slices.Clip(all)
	slices.SortFunc(all, func(a, b entry) int {
		return cmp.Or(cmp.Compare(a.sent, b.sent), cmp.Compare(a.id, b.id))
	})
	c.max = 0
	for _, e := range all {
		c.max = max(c.max, e.id)
	}
	c.sorted = all
	return nil
}

func (c *columns) drop(source int64) {
	c.change.Lock()
	defer c.change.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	kept := make([]entry, 0, len(c.sorted))
	for _, e := range c.sorted {
		if int64(e.source) != source {
			kept = append(kept, e)
		}
	}
	c.sorted = kept
}

func (x *Index) entries() ([]entry, int64, error) {
	c := &x.columns
	c.mu.RLock()
	if c.loaded {
		defer c.mu.RUnlock()
		return c.sorted, c.max, nil
	}
	c.mu.RUnlock()
	if err := c.load(x.read, 0); err != nil {
		return nil, 0, err
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.sorted, c.max, nil
}

// Load reads what searching needs into memory, so the first search is quick.
func (x *Index) Load() error { _, _, err := x.entries(); return err }

func (x *Index) counts() (map[int64]int, error) {
	entries, _, err := x.entries()
	out := map[int64]int{}
	for _, e := range entries {
		out[int64(e.folder)]++
	}
	return out, err
}

// Search returns the ids of all matching emails, in order.
func (x *Index) Search(ctx context.Context, q Query) ([]int64, error) {
	entries, top, err := x.entries()
	if err != nil {
		return nil, err
	}
	match, nothing := matchExpression(q)
	if nothing {
		return []int64{}, nil
	}
	var hits []uint64 // one bit for each email id
	if match != "" {
		hits = make([]uint64, top/64+1)
		rows, err := x.read.QueryContext(ctx, "SELECT rowid FROM words WHERE words MATCH ?", match)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var id int64
		for rows.Next() {
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			if id <= top {
				hits[id/64] |= 1 << (id % 64)
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	set := func(ids []int64) map[int32]bool {
		if len(ids) == 0 {
			return nil
		}
		m := make(map[int32]bool, len(ids))
		for _, id := range ids {
			m[int32(id)] = true
		}
		return m
	}
	sources, folders := set(q.Sources), set(q.Folders)
	// Entries are in date order, so a date range is one stretch of them.
	if q.From != 0 {
		i, _ := slices.BinarySearchFunc(entries, q.From, func(e entry, t int64) int { return cmp.Compare(e.sent, t) })
		entries = entries[i:]
	}
	if q.Until != 0 {
		i, _ := slices.BinarySearchFunc(entries, q.Until, func(e entry, t int64) int { return cmp.Compare(e.sent, t) })
		entries = entries[:i]
		for len(entries) > 0 && entries[0].sent == 0 {
			entries = entries[1:] // no date
		}
	}
	kind := slices.Index(Kinds, q.Kind) // -1 for every kind
	ids := []int64{}
	for i := range entries {
		e := &entries[i]
		if hits != nil && hits[e.id/64]&(1<<(e.id%64)) == 0 || q.Files && !e.files || kind >= 0 && int(e.kind) != kind ||
			sources != nil && !sources[e.source] || folders != nil && !folders[e.folder] {
			continue
		}
		ids = append(ids, e.id)
	}
	if !q.Oldest {
		slices.Reverse(ids)
	}
	return ids, ctx.Err()
}

// Emails returns the emails with the given ids, in that order. Ids no longer in the index are left out.
func (x *Index) Emails(ids []int64) ([]Email, error) {
	out := make([]Email, 0, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]any, len(ids))
	place := make(map[int64]int, len(ids))
	for i, id := range ids {
		args[i], place[id] = id, i
	}
	rows, err := x.read.Query("SELECT "+emailColumns+" FROM emails WHERE id IN (?"+strings.Repeat(", ?", len(ids)-1)+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		e, err := scanEmail(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b Email) int { return cmp.Compare(place[a.ID], place[b.ID]) })
	return out, rows.Err()
}

// matchExpression turns the user's words into an FTS5 query. nothing is true when the user typed
// something that can't match, such as only a hyphen.
func matchExpression(q Query) (match string, nothing bool) {
	var parts, not []string
	for _, t := range Terms(q.Text) {
		if t.Not {
			not = append(not, t.fts())
		} else {
			parts = append(parts, "{subject body files} : "+t.fts())
		}
	}
	if len(parts) == 0 && strings.TrimSpace(q.Text) != "" {
		return "", true // FTS5 can't answer "everything except"
	}
	for column, text := range map[string]string{"sender": q.Sender, "recipients": q.Recipient} {
		terms := Terms(strings.NewReplacer(`"`, " ", "-", " ").Replace(text))
		if len(terms) == 0 && strings.TrimSpace(text) != "" {
			return "", true
		}
		for _, t := range terms {
			parts = append(parts, column+" : "+t.fts())
		}
	}
	slices.Sort(parts)
	match = strings.Join(parts, " AND ")
	if len(not) > 0 {
		match = "(" + match + ") NOT ({subject body files} : (" + strings.Join(not, " OR ") + "))"
	}
	return match, false
}

// Term is a word or a quoted phrase to look for.
type Term struct {
	Text   string
	Phrase bool // exact words; otherwise the last word may continue
	Not    bool // must not appear
}

// Terms splits what the user typed: words, "exact phrases" and -excluded words.
func Terms(text string) []Term {
	var out []Term
	text = strings.NewReplacer("\u201C", `"`, "\u201D", `"`, "\x00", " ").Replace(text)
	for text = strings.TrimSpace(text); text != ""; text = strings.TrimSpace(text) {
		var t Term
		if strings.HasPrefix(text, "-") {
			t.Not = true
			text = text[1:]
		}
		if rest, ok := strings.CutPrefix(text, `"`); ok {
			t.Phrase = true
			t.Text, text, _ = strings.Cut(rest, `"`)
		} else {
			end := strings.IndexFunc(text, func(r rune) bool { return unicode.IsSpace(r) || r == '"' })
			if end < 0 {
				end = len(text)
			}
			t.Text, text = text[:end], text[end:]
		}
		// Punctuation alone has nothing to look up.
		if strings.ContainsFunc(t.Text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			out = append(out, t)
		}
	}
	return out
}

func (t Term) fts() string {
	s := `"` + strings.ReplaceAll(t.Text, `"`, " ") + `"`
	if last := []rune(t.Text); !t.Phrase && len(last) >= 2 && (unicode.IsLetter(last[len(last)-1]) || unicode.IsDigit(last[len(last)-1])) {
		s += "*"
	}
	return s
}
