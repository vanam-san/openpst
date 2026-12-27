package mail

import (
	"bufio"
	"encoding/base64"
	"encoding/csv"
	"errors"
	"html"
	"io"
	"slices"
	"strings"
)

// PageOptions say what a page shows besides the email itself.
type PageOptions struct {
	Headers    bool // the internet headers
	Properties bool // everything stored with the email, with explanations
	Embed      bool // put the attached files into the page
	Hidden     bool // also attachments that Outlook does not list
}

const maxEmbed = 200 << 20 // bytes of attached files in one page

// printStyle makes all of an email reach the paper. On screen a part can scroll, but a printer cuts
// off what doesn't fit. Parts that an email hides by giving them no height stay hidden.
const printStyle = `@media print{[style*="max-height:0" i],[style*="max-height: 0" i]{display:none!important}` +
	`html,body,div,section,article,main,center,blockquote,table,tbody,tr,td,th,pre,p,ul,ol{overflow:visible!important;max-height:none!important;height:auto!important}` +
	`body *{max-width:100%!important;min-width:0!important;overflow-wrap:break-word;text-wrap-mode:wrap!important}pre,code,samp{overflow-wrap:anywhere!important}.openpst-fields th{text-wrap-mode:nowrap!important}` +
	`img{height:auto!important}tr,img{break-inside:avoid}thead{display:table-header-group}}`

// WritePage writes the email as one web page that needs nothing else, for printing and for
// reading in any browser. Its policy stops it from loading anything. If some attachments can't be
// read, the error is a *PartialError.
func (m *Message) WritePage(out io.Writer, o PageOptions) error {
	w := bufio.NewWriter(out)
	esc := html.EscapeString
	put := func(parts ...string) {
		for _, p := range parts {
			w.WriteString(p) // the writer remembers the first error for Flush
		}
	}
	put(`<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'"><title>`,
		esc(m.Subject), `</title><style>@page{margin:16mm}body{font:11pt "Segoe UI",sans-serif;color:#16222b;background:#fff;margin:0}h1{font-size:16pt;margin:0 0 8pt}@media screen{body{margin:24px}}`,
		`.openpst-fields{border-collapse:collapse;margin:0 0 12pt;padding:0;width:100%;border-bottom:1px solid #a9b5bd}`,
		`.openpst-fields th{text-align:left;vertical-align:top;font-weight:600;padding:1pt 12pt 1pt 0;white-space:nowrap;width:1%}.openpst-fields td{padding:1pt 0;overflow-wrap:anywhere}.openpst-fields tr:last-child>*{padding-bottom:8pt}`,
		`.openpst-more{border-top:1px solid #a9b5bd;margin-top:16pt;padding-top:8pt}.openpst-more h2{font-size:12pt;margin:0 0 6pt}.openpst-more pre{white-space:pre-wrap;overflow-wrap:anywhere;font-size:9pt}.openpst-more small{color:#51616d;display:block}`,
		`.openpst-text{white-space:pre-wrap;overflow-wrap:anywhere}img{max-width:100%}`, printStyle, `</style></head><body><h1>`, esc(m.Subject), `</h1><table class="openpst-fields">`)
	row := func(name, value string) {
		if value != "" {
			put("<tr><th>", esc(name), "</th><td>", esc(value), "</td></tr>")
		}
	}
	for _, f := range m.summary() {
		row(f.Name, f.Value)
	}
	var files []*Attachment
	var names []string
	for _, a := range m.Files() {
		if !a.Hidden || o.Hidden {
			files, names = append(files, a), append(names, a.Name)
		}
	}
	row("Attachments", strings.Join(names, "; "))
	put("</table>")
	if body := m.SafeHTML(); body.HTML != "" {
		put(body.HTML)
	} else {
		put(`<div class="openpst-text">`, esc(m.PlainText()), "</div>")
	}
	var partial PartialError
	if o.Embed && len(files) > 0 {
		put(`<div class="openpst-more"><h2>Attachments</h2>`)
		room := int64(maxEmbed)
		for _, a := range files {
			if a.Link != "" {
				put("<p>", esc(a.Name), " <small>Not in the email. It is at ", esc(a.Link), "</small></p>")
				continue
			}
			if a.Size > room {
				put("<p>", esc(a.Name), " <small>Too large to include in this page.</small></p>")
				continue
			}
			room -= a.Size
			put(`<p><a download="`, esc(a.Name), `" href="data:application/octet-stream;base64,`)
			e := base64.NewEncoder(base64.StdEncoding, w)
			n := counting{w: e}
			err := a.Save(&n)
			e.Close()
			if n.failed {
				return err
			}
			if err != nil {
				partial.add(a.Name, err)
			}
			put(`">`, esc(a.Name), "</a></p>")
		}
		put("</div>")
	}
	if o.Headers && m.Headers != "" {
		put(`<div class="openpst-more"><h2>Internet headers</h2><pre>`, esc(m.Headers), "</pre></div>")
	}
	if o.Properties {
		put(`<div class="openpst-more"><h2>Properties</h2><table class="openpst-fields">`)
		for _, p := range m.AllProperties() {
			put("<tr><th>", esc(first(p.Name, p.Tag)), "</th><td>", esc(p.Value))
			if p.About != "" {
				put("<small>", esc(p.About), "</small>")
			}
			put("</td></tr>")
		}
		put("</table></div>")
	}
	put("</body></html>")
	if err := w.Flush(); err != nil {
		return err
	}
	if len(partial.Names) > 0 {
		return &partial
	}
	return nil
}

func (e *PartialError) add(name string, err error) {
	var inside *PartialError
	if errors.As(err, &inside) {
		e.Names = append(e.Names, inside.Names...)
	} else {
		e.Names = append(e.Names, name)
	}
}

// AllProperties returns everything stored with the item, with long texts in full.
func (m *Message) AllProperties() []Property {
	if m.raw == nil {
		return m.Properties
	}
	return properties(m.raw.Export())
}

// WriteProperties adds lines to a CSV file. from is put in the first columns of each.
func WriteProperties(w *csv.Writer, from []string, list []Property) error {
	for _, p := range list {
		line := append(slices.Clone(from), p.Tag, p.Name, p.Group, p.Value, p.About)
		for i, cell := range line {
			// Excel would run a text that starts like a formula.
			if cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
				line[i] = "'" + cell
			}
		}
		if err := w.Write(line); err != nil {
			return err
		}
	}
	return nil
}
