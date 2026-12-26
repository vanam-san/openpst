package office

import (
	"archive/zip"
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/vanam-san/openpst/internal/mail"
	"github.com/vanam-san/openpst/internal/pst"
)

// attachment returns the first attachment with a name from small.pst.
func attachment(t *testing.T, name string) []byte {
	t.Helper()
	f, err := pst.Open("../../testdata/files/small.pst")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, ref := range f.Contents().Messages {
		m, err := f.Read(ref)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range mail.FromPST(m).Attachments {
			if a.Name == name {
				b, err := a.Bytes(1 << 20)
				if err != nil {
					t.Fatal(err)
				}
				return b
			}
		}
	}
	t.Fatal("no attachment", name)
	return nil
}

func TestWorkbook(t *testing.T) {
	got, err := Workbook(attachment(t, "Cost comparison.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Sheet{{Name: "Costs", Rows: [][]string{{"Item", "2021", "2022"}, {"Support", "1200", "1350"}, {"Licence", "800", "820.5"}}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestDocument(t *testing.T) {
	got, more, err := Document(attachment(t, "Meeting notes.docx"))
	if err != nil || more {
		t.Fatal(err, more)
	}
	want := []Block{
		{Style: "h1", Runs: []Run{{Text: "Meeting notes"}}},
		{Style: "p", Runs: []Run{{Text: "We agreed the "}, {Text: "delivery date", Bold: true}, {Text: " for the harbour office."}}},
		{Style: "table", Rows: [][]string{{"Task", "Owner"}, {"Send terms", "Priya"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func pack2(parts map[string]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, text := range parts {
		w, _ := z.Create(name)
		w.Write([]byte(text))
	}
	z.Close()
	return b.Bytes()
}

func TestCells(t *testing.T) {
	got, err := Workbook(pack2(map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="r"><sheets><sheet name="A" sheetId="7" r:id="x"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<R><Relationship Id="x" Target="/xl/s.xml"/></R>`,
		"xl/sharedStrings.xml":       `<sst><si><t>one</t></si><si><r><t>t</t></r><r><t>wo</t></r><rPh><t>no</t></rPh></si></sst>`,
		"xl/styles.xml":              `<s><numFmts><numFmt numFmtId="164" formatCode="dd/mm/yyyy"/><numFmt numFmtId="165" formatCode="0.0&quot;days&quot;"/></numFmts><cellStyleXfs><xf numFmtId="14"/></cellStyleXfs><cellXfs><xf numFmtId="0"/><xf numFmtId="164"/><xf numFmtId="165"/></cellXfs></s>`,
		"xl/s.xml":                   `<w><row r="2"><c r="A2" t="s"><v>1</v></c><c r="C2" s="1"><v>44634</v></c><c r="D2" s="2"><v>0.1</v></c><c r="E2" t="b"><v>1</v></c><c r="F2"><f>1+1</f><v>2</v></c></row></w>`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{}, {"two", "", "14 Mar 2022", "0.1", "TRUE", "2"}}; !reflect.DeepEqual(got[0].Rows, want) {
		t.Errorf("got %q", got[0].Rows)
	}
}

func TestNotOffice(t *testing.T) {
	if _, err := Workbook([]byte("no")); !errors.Is(err, ErrFormat) {
		t.Error(err)
	}
	if _, _, err := Document(pack2(map[string]string{"a": "b"})); !errors.Is(err, ErrFormat) {
		t.Error(err)
	}
}

func FuzzOffice(f *testing.F) {
	f.Add(`<w><p><r><t>x</t></r></p><tbl><tr><tc><p/></tc></tr></tbl></w>`)
	f.Add(`<w><row r="999999999"><c r="ZZZZ1"><v>1</v></c></row></w>`)
	f.Fuzz(func(t *testing.T, part string) {
		_, _, _ = Document(pack2(map[string]string{"word/document.xml": part}))
		_, _ = Workbook(pack2(map[string]string{
			"xl/workbook.xml": `<w xmlns:r="r"><sheet name="A" r:id="x"/></w>`, "xl/_rels/workbook.xml.rels": `<R><Relationship Id="x" Target="s.xml"/></R>`,
			"xl/s.xml": part, "xl/styles.xml": part, "xl/sharedStrings.xml": part,
		}))
	})
}

func workbook(styles, shared, sheet string) []byte {
	return pack2(map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="r"><sheets><sheet name="A" sheetId="1" r:id="r1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="r1" Target="s.xml"/></Relationships>`,
		"xl/styles.xml":              `<styleSheet><numFmts><numFmt numFmtId="170" formatCode="` + styles + `"/></numFmts><cellXfs><xf numFmtId="170"/></cellXfs></styleSheet>`,
		"xl/sharedStrings.xml":       `<sst><si><t>` + shared + `</t></si></sst>`,
		"xl/s.xml":                   `<worksheet><sheetData>` + sheet + `</sheetData></worksheet>`,
	})
}

func TestNumberFormats(t *testing.T) {
	for _, c := range [][3]string{
		{"[h]:mm", "1.5625", "37:30"}, {"[mm]:ss", "0.5", "12:00"}, {`#,##0.00\ \d`, "5", "5"}, {"#,##0.00_);[Red](#,##0.00)", "5", "5"},
		{"0.00E+00", "5", "5"}, {`General\ \h`, "5", "5"}, {"0;[h]", "5", "5"}, {"_d0", "5", "5"}, {"dd/mm/yyyy", "2958465", "31 Dec 9999"},
		{"yyyy", "109575", "1 Jan 2200"}, {"[$-409]d mmm", "1", "1 Jan 1900"}, {"d mmm", "61", "1 Mar 1900"}, {"[Red]d mmm h:mm", "44197.5", "1 Jan 2021 12:00"},
	} {
		s, err := Workbook(workbook(c[0], "", `<row><c s="0"><v>`+c[1]+`</v></c></row>`))
		if err != nil || len(s[0].Rows) != 1 || s[0].Rows[0][0] != c[2] {
			t.Errorf("%s as %s: got %v %v, want %s", c[1], c[0], s, err, c[2])
		}
	}
}

// TestRepeatedText opens a small workbook that shows one long text very many times.
func TestRepeatedText(t *testing.T) {
	row := `<row>` + strings.Repeat(`<c t="s"><v>0</v></c>`, 100) + `</row>`
	s, err := Workbook(workbook("0", strings.Repeat("x", 1<<20), strings.Repeat(row, 1000)))
	size := 0
	for _, r := range s[0].Rows {
		for _, c := range r {
			size += len(c)
		}
	}
	if err != nil || size > maxText || !s[0].More {
		t.Errorf("%d bytes, more %v, %v", size, s[0].More, err)
	}
}

func TestTextBoxes(t *testing.T) {
	box := `<w:txbxContent><w:p><w:r><w:t>In box</w:t></w:r></w:p></w:txbxContent>`
	doc := func(body string) []Block {
		b, _, err := Document(pack2(map[string]string{"word/document.xml": `<w:document xmlns:w="w" xmlns:mc="mc"><w:body>` + body + `</w:body></w:document>`}))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	got := doc(`<w:p><w:pPr><w:tabs><w:tab w:val="left"/></w:tabs></w:pPr><w:r><w:t>Before, </w:t></w:r><w:r><mc:AlternateContent><mc:Choice>` + box +
		`</mc:Choice><mc:Fallback>` + box + `</mc:Fallback></mc:AlternateContent></w:r><w:r><w:t>after</w:t><w:tab/></w:r></w:p>`)
	want := []Block{{Style: "p", Runs: []Run{{Text: "In box"}}}, {Style: "p", Runs: []Run{{Text: "Before, after\t"}}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}
