// Package office reads the text and tables of Word and Excel files for previewing. It reads the
// document's content only: macros, embedded objects and links to other files are never opened.
package office

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	maxPart  = 64 << 20 // unpacked size of one part, against files made to exhaust memory
	maxRows  = 2000
	maxCols  = 100
	maxBlock = 5000
	maxSheet = 50
	maxText  = 16 << 20 // bytes of text shown from one document
)

// ErrFormat means the file is not a Word or Excel document this package can read.
var ErrFormat = errors.New("this document can't be previewed")

// Sheet is one worksheet of a workbook.
type Sheet struct {
	Name string     `json:"name"`
	Rows [][]string `json:"rows"`
	More bool       `json:"more"` // rows or columns were left out
}

// Block is a paragraph or a table of a Word document.
type Block struct {
	Style string     `json:"style"` // "h1" to "h4", "li", "p" or "table"
	Runs  []Run      `json:"runs"`
	Rows  [][]string `json:"rows"`
}

// Run is text with one appearance.
type Run struct {
	Text      string `json:"text"`
	Bold      bool   `json:"bold"`
	Italic    bool   `json:"italic"`
	Underline bool   `json:"underline"`
}

type pack struct{ files map[string]*zip.File }

func unpack(b []byte) (*pack, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, ErrFormat
	}
	p := &pack{map[string]*zip.File{}}
	for _, f := range z.File {
		p.files[strings.TrimPrefix(f.Name, "/")] = f
	}
	return p, nil
}

// open returns a decoder for a part, or nil when there is no such part.
func (p *pack) open(name string) (*xml.Decoder, io.Closer, error) {
	f := p.files[name]
	if f == nil {
		return nil, nil, nil
	}
	r, err := f.Open()
	if err != nil {
		return nil, nil, ErrFormat
	}
	return xml.NewDecoder(io.LimitReader(r, maxPart)), r, nil
}

// each calls fn for every start tag, end tag and text of a part.
func (p *pack) each(name string, fn func(xml.Token) (more bool)) error {
	d, c, err := p.open(name)
	if err != nil || d == nil {
		return err
	}
	defer c.Close()
	for {
		t, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: %s is damaged", ErrFormat, name)
		}
		if !fn(t) {
			return nil
		}
	}
}

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// Workbook reads the cells of an Excel file.
func Workbook(b []byte) ([]Sheet, error) {
	p, err := unpack(b)
	if err != nil {
		return nil, err
	}
	if p.files["xl/workbook.xml"] == nil {
		return nil, ErrFormat
	}
	targets := map[string]string{}
	if err := p.each("xl/_rels/workbook.xml.rels", func(t xml.Token) bool {
		if e, ok := t.(xml.StartElement); ok && e.Name.Local == "Relationship" {
			target := attr(e, "Target")
			if !strings.HasPrefix(target, "/") {
				target = path.Join("xl", target)
			}
			targets[attr(e, "Id")] = strings.TrimPrefix(target, "/")
		}
		return true
	}); err != nil {
		return nil, err
	}
	var sheets []Sheet
	var parts []string
	date1904 := false
	if err := p.each("xl/workbook.xml", func(t xml.Token) bool {
		e, ok := t.(xml.StartElement)
		if !ok {
			return true
		}
		switch e.Name.Local {
		case "workbookPr":
			v := attr(e, "date1904")
			date1904 = v == "1" || v == "true"
		case "sheet":
			sheets = append(sheets, Sheet{Name: attr(e, "name")})
			parts = append(parts, targets[relID(e)])
		}
		return len(sheets) < maxSheet
	}); err != nil {
		return nil, err
	}
	shared, err := p.sharedStrings()
	if err != nil {
		return nil, err
	}
	dates, err := p.dateStyles()
	if err != nil {
		return nil, err
	}
	left := maxText
	for i := range sheets {
		if err := p.sheet(parts[i], shared, dates, date1904, &left, &sheets[i]); err != nil {
			return nil, err
		}
	}
	return sheets, nil
}

// relID returns the r:id attribute, which must not be confused with sheetId.
func relID(e xml.StartElement) string {
	for _, a := range e.Attr {
		if a.Name.Local == "id" && a.Name.Space != "" {
			return a.Value
		}
	}
	return ""
}

func (p *pack) sharedStrings() ([]string, error) {
	var out []string
	var b strings.Builder
	text, phonetic := false, false
	size := 0
	err := p.each("xl/sharedStrings.xml", func(t xml.Token) bool {
		switch e := t.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "si":
				b.Reset()
			case "t":
				text = true
			case "rPh": // pronunciation notes in Japanese files
				phonetic = true
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "si":
				out = append(out, b.String())
				size += b.Len()
			case "t":
				text = false
			case "rPh":
				phonetic = false
			}
		case xml.CharData:
			if text && !phonetic {
				b.Write(e)
			}
		}
		return size < maxPart
	})
	return out, err
}

// moment says how a cell style shows a number.
type moment int

const (
	plain    moment = iota
	date            // a day, a time or both
	duration        // hours that go on past 24
)

// dateStyles tells which cell styles show a number as a date or a duration.
func (p *pack) dateStyles() ([]moment, error) {
	custom := map[string]moment{}
	var out []moment
	inCells := false
	err := p.each("xl/styles.xml", func(t xml.Token) bool {
		switch e := t.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "numFmt":
				custom[attr(e, "numFmtId")] = momentFormat(attr(e, "formatCode"))
			case "cellXfs":
				inCells = true
			case "xf":
				if inCells {
					id := attr(e, "numFmtId")
					n, _ := strconv.Atoi(id)
					kind := custom[id]
					if n >= 14 && n <= 22 || n == 45 || n == 47 {
						kind = date
					} else if n == 46 {
						kind = duration
					}
					out = append(out, kind)
				}
			}
		case xml.EndElement:
			if e.Name.Local == "cellXfs" {
				return false
			}
		}
		return true
	})
	return out, err
}

func momentFormat(code string) moment {
	quoted, literal := false, false
	bracket := -1
	code = strings.ToLower(code)
	for i, r := range code {
		switch {
		case literal:
			literal = false
		case quoted:
			quoted = r != '"'
		case bracket >= 0:
			if r == ']' {
				if in := code[bracket+1 : i]; in != "" && strings.Trim(in, in[:1]) == "" && strings.Contains("hms", in[:1]) {
					return duration
				}
				bracket = -1
			}
		case r == '"':
			quoted = true
		case r == '\\', r == '_', r == '*': // the next letter stands for itself or for a space
			literal = true
		case r == '[':
			bracket = i
		case r == ';': // the rest is for negative numbers and text
			return plain
		case strings.ContainsRune("ymdhs", r):
			return date
		}
	}
	return plain
}

// sheet reads one worksheet. left is how much more text may be read from the workbook, because a
// small file can repeat one long text in every cell.
func (p *pack) sheet(part string, shared []string, dates []moment, date1904 bool, left *int, out *Sheet) error {
	out.Rows = [][]string{}
	var value strings.Builder
	var kind string
	var style, col, row int
	reading := false
	err := p.each(part, func(t xml.Token) bool {
		switch e := t.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "row":
				row++
				if n, err := strconv.Atoi(attr(e, "r")); err == nil && n >= row {
					row = n
				}
				col = 0
				if row > maxRows {
					out.More = true
					return false
				}
			case "c":
				col++
				if n := columnNumber(attr(e, "r")); n > 0 {
					col = n
				}
				kind = attr(e, "t")
				style, _ = strconv.Atoi(attr(e, "s"))
				value.Reset()
			case "v", "t":
				reading = true
			}
		case xml.CharData:
			if reading {
				value.Write(e)
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "v", "t":
				reading = false
			case "c":
				text := cell(value.String(), kind, style, shared, dates, date1904)
				if text == "" || row < 1 {
					return true
				}
				if col > maxCols {
					out.More = true
					return true
				}
				if *left -= len(text); *left < 0 {
					out.More = true
					return false
				}
				for len(out.Rows) < row {
					out.Rows = append(out.Rows, []string{})
				}
				r := out.Rows[row-1]
				for len(r) < col {
					r = append(r, "")
				}
				r[col-1] = text
				out.Rows[row-1] = r
			}
		}
		return true
	})
	return err
}

func cell(v, kind string, style int, shared []string, dates []moment, date1904 bool) string {
	switch kind {
	case "s":
		if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(shared) {
			return shared[i]
		}
		return ""
	case "b":
		if v == "1" {
			return "TRUE"
		}
		return "FALSE"
	case "str", "inlineStr", "e", "d":
		return v
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return v
	}
	how := plain
	if style >= 0 && style < len(dates) && n >= 0 && n < 2958466 {
		how = dates[style]
	}
	seconds := int64(n*86400 + 0.5)
	switch how {
	case duration:
		if seconds%60 == 0 {
			return fmt.Sprintf("%d:%02d", seconds/3600, seconds/60%60)
		}
		return fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
	case date:
		base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
		if date1904 {
			base = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
		} else if n >= 1 && n < 60 {
			base = base.AddDate(0, 0, 1) // Excel counts a 29 February 1900 that never was
		}
		d := base.AddDate(0, 0, int(seconds/86400)).Add(time.Duration(seconds%86400) * time.Second)
		switch {
		case n < 1:
			return d.Format("15:04")
		case d.Hour() == 0 && d.Minute() == 0:
			return d.Format("2 Jan 2006")
		}
		return d.Format("2 Jan 2006 15:04")
	}
	// Excel stores 15 significant digits; more would show 0.1 as 0.10000000000000001.
	n, _ = strconv.ParseFloat(strconv.FormatFloat(n, 'g', 15, 64), 64)
	return strconv.FormatFloat(n, 'f', -1, 64)
}

// columnNumber turns "C7" into 3.
func columnNumber(ref string) int {
	n := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' || n > 1<<20 {
			break
		}
		n = n*26 + int(r-'A') + 1
	}
	return n
}

// Document reads the paragraphs and tables of a Word file. more is true when the end was left out.
func Document(b []byte) (blocks []Block, more bool, err error) {
	p, err := unpack(b)
	if err != nil {
		return nil, false, err
	}
	if p.files["word/document.xml"] == nil {
		return nil, false, ErrFormat
	}
	blocks = []Block{}
	// A text box is a document of its own in the middle of a paragraph.
	type place struct {
		tables              int // depth
		current             Block
		run                 Run
		cell                []byte
		row                 []string
		rows                [][]string
		inRunProp, inLayout bool
	}
	var (
		at      place
		outside []place // the paragraphs around text boxes
		text    bool
		deleted int
		copies  int // inside a second version of something, for older apps
		left    = maxText
	)
	on := func(e xml.StartElement) bool {
		v := attr(e, "val")
		return !slices.Contains([]string{"0", "false", "none", "off"}, v)
	}
	add := func(s string) {
		if left -= len(s); left < 0 {
			return
		}
		if at.tables > 0 {
			at.cell = append(at.cell, s...)
			return
		}
		r := at.run
		r.Text = s
		if n := len(at.current.Runs); n > 0 {
			last := &at.current.Runs[n-1]
			if last.Bold == r.Bold && last.Italic == r.Italic && last.Underline == r.Underline {
				last.Text += s
				return
			}
		}
		at.current.Runs = append(at.current.Runs, r)
	}
	err = p.each("word/document.xml", func(t xml.Token) bool {
		switch e := t.(type) {
		case xml.StartElement:
			if copies > 0 {
				copies++
				return true
			}
			switch e.Name.Local {
			case "Fallback": // the same content again, for older apps
				copies = 1
			case "txbxContent":
				outside = append(outside, at)
				at = place{}
			case "pPr":
				at.inLayout = true
			case "tbl":
				if at.tables++; at.tables == 1 {
					at.rows = nil
				}
			case "tr":
				if at.tables == 1 {
					at.row = []string{}
				}
			case "tc":
				if at.tables == 1 {
					at.cell = nil
				}
			case "p":
				if at.tables == 0 {
					at.current = Block{Style: "p"}
				} else if len(at.cell) > 0 {
					at.cell = append(at.cell, 0x0A)
				}
			case "pStyle":
				at.current.Style = paragraphStyle(attr(e, "val"), at.current.Style)
			case "numPr":
				if at.current.Style == "p" {
					at.current.Style = "li"
				}
			case "r":
				at.run = Run{}
			case "rPr":
				at.inRunProp = true
			case "b":
				at.run.Bold = at.inRunProp && on(e)
			case "i":
				at.run.Italic = at.inRunProp && on(e)
			case "u":
				at.run.Underline = at.inRunProp && on(e)
			case "t":
				text = true
			case "tab":
				if !at.inRunProp && !at.inLayout && deleted == 0 {
					add("\t")
				}
			case "br", "cr":
				add("\n")
			case "del", "moveFrom":
				deleted++
			}
		case xml.CharData:
			if text && deleted == 0 && copies == 0 {
				add(string(e))
			}
		case xml.EndElement:
			if copies > 0 {
				copies--
				return true
			}
			switch e.Name.Local {
			case "txbxContent":
				if n := len(outside); n > 0 {
					at, outside = outside[n-1], outside[:n-1]
				}
			case "pPr":
				at.inLayout = false
			case "t":
				text = false
			case "rPr":
				at.inRunProp = false
			case "del", "moveFrom":
				deleted--
			case "tc":
				if at.tables == 1 {
					at.row = append(at.row, string(at.cell))
				}
			case "tr":
				if at.tables == 1 && len(at.rows) < maxRows {
					at.rows = append(at.rows, at.row)
				}
			case "tbl":
				if at.tables--; at.tables == 0 {
					blocks = append(blocks, Block{Style: "table", Rows: at.rows})
				}
			case "p":
				if at.tables == 0 && len(at.current.Runs) > 0 {
					blocks = append(blocks, at.current)
				}
			}
		}
		more = len(blocks) >= maxBlock || left < 0
		return !more
	})
	return blocks, more, err
}

func paragraphStyle(id, old string) string {
	id = strings.ToLower(id)
	switch {
	case id == "title":
		return "h1"
	case strings.HasPrefix(id, "heading") && len(id) == 8 && id[7] >= '1' && id[7] <= '9':
		return "h" + strconv.Itoa(min(4, int(id[7]-'0')))
	case strings.HasPrefix(id, "list"):
		return "li"
	}
	return old
}
