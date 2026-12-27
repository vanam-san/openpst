package mail

import (
	"encoding/base64"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/text/encoding/htmlindex"

	"github.com/vanam-san/openpst/internal/pst"
)

var metaCharset = regexp.MustCompile(`(?i)<meta[^>]+charset\s*=\s*["']?\s*([a-z0-9_-]+)`)

// decodeHTML converts a stored HTML body to UTF-8.
func decodeHTML(b []byte, codepage uint32) string {
	switch {
	case len(b) >= 3 && string(b[:3]) == "\xEF\xBB\xBF":
		return string(b[3:])
	case len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE:
		return pst.Decode(b[2:], 1200)
	}
	if codepage == 0 {
		if m := metaCharset.FindSubmatch(b[:min(len(b), 4096)]); m != nil {
			if enc, err := htmlindex.Get(string(m[1])); err == nil {
				if out, err := enc.NewDecoder().Bytes(b); err == nil {
					return strings.TrimRight(string(out), "\x00")
				}
			}
		}
	}
	return strings.TrimRight(pst.Decode(b, codepage), "\x00")
}

// dropped elements are removed with everything inside them.
var dropped = map[atom.Atom]bool{
	atom.Script: true, atom.Iframe: true, atom.Frame: true, atom.Frameset: true, atom.Object: true, atom.Embed: true,
	atom.Applet: true, atom.Link: true, atom.Meta: true, atom.Base: true, atom.Svg: true, atom.Math: true,
	atom.Audio: true, atom.Video: true, atom.Source: true, atom.Track: true, atom.Template: true, atom.Noscript: true,
	atom.Title: true, atom.Input: true, atom.Button: true, atom.Select: true, atom.Textarea: true, atom.Canvas: true,
}

// allowed elements are kept; any other element is replaced by its contents.
var allowed = map[atom.Atom]bool{}

var allowedAttrs = map[string]bool{
	"align": true, "alt": true, "bgcolor": true, "border": true, "cellpadding": true, "cellspacing": true,
	"class": true, "color": true, "colspan": true, "dir": true, "face": true, "height": true, "id": true,
	"lang": true, "rowspan": true, "size": true, "start": true, "style": true, "title": true, "type": true,
	"valign": true, "width": true, "nowrap": true, "hspace": true, "vspace": true,
}

func init() {
	for _, a := range []atom.Atom{
		atom.A, atom.Abbr, atom.Address, atom.Article, atom.Aside, atom.B, atom.Big, atom.Blockquote, atom.Body, atom.Br,
		atom.Caption, atom.Center, atom.Cite, atom.Code, atom.Col, atom.Colgroup, atom.Dd, atom.Del, atom.Details, atom.Dfn,
		atom.Dir, atom.Div, atom.Dl, atom.Dt, atom.Em, atom.Figcaption, atom.Figure, atom.Font, atom.Footer, atom.H1, atom.H2,
		atom.H3, atom.H4, atom.H5, atom.H6, atom.Header, atom.Hr, atom.I, atom.Img, atom.Ins, atom.Kbd, atom.Li, atom.Main,
		atom.Mark, atom.Menu, atom.Nav, atom.Ol, atom.P, atom.Pre, atom.Q, atom.S, atom.Samp, atom.Section, atom.Small,
		atom.Span, atom.Strike, atom.Strong, atom.Style, atom.Sub, atom.Summary, atom.Sup, atom.Table, atom.Tbody, atom.Td,
		atom.Tfoot, atom.Th, atom.Thead, atom.Time, atom.Tr, atom.Tt, atom.U, atom.Ul, atom.Var, atom.Wbr,
	} {
		allowed[a] = true
	}
}

// SafeBody is an HTML body with everything active or remote taken out.
type SafeBody struct {
	HTML    string
	Blocked int  // remote pictures, scripts, frames and forms that were removed
	Failed  bool // the HTML can't be read, so the text has to do
}

const maxInline = 20 << 20 // total size of pictures put into the body

// SafeHTML returns the message's HTML body in a form that can't run code or contact the internet.
// Links keep their address in data-href, so the app can ask before opening one.
func (m *Message) SafeHTML() SafeBody {
	if strings.TrimSpace(m.HTML) == "" {
		return SafeBody{}
	}
	doc, err := html.Parse(strings.NewReader(m.HTML))
	if err != nil {
		return SafeBody{Failed: true}
	}
	s := &sanitizer{m: m, budget: maxInline}
	s.children(doc, 0)
	var styles, body strings.Builder
	s.collect(doc, &styles, &body)
	out := body.String()
	if styles.Len() > 0 {
		out = "<style>" + styles.String() + "</style>" + out
	}
	return SafeBody{HTML: out, Blocked: s.blocked}
}

type sanitizer struct {
	m       *Message
	blocked int
	budget  int
}

// collect writes the cleaned body, and its style sheets separately.
func (s *sanitizer) collect(n *html.Node, styles, body *strings.Builder) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch {
		case c.DataAtom == atom.Body:
			c.Data, c.DataAtom = "div", atom.Div // keeps the body's colours and margins
			html.Render(body, c)
		case c.DataAtom == atom.Style:
			if c.FirstChild != nil {
				styles.WriteString(c.FirstChild.Data)
			}
		default:
			s.collect(c, styles, body)
		}
	}
}

func (s *sanitizer) children(n *html.Node, depth int) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		switch {
		case c.Type == html.CommentNode || c.Type == html.DoctypeNode:
			n.RemoveChild(c)
		case c.Type != html.ElementNode:
		case c.Namespace != "" || dropped[c.DataAtom]:
			switch c.DataAtom {
			case atom.Meta, atom.Title, atom.Base, atom.Input, atom.Button, atom.Select, atom.Textarea, atom.Noscript:
			default:
				s.blocked++
			}
			n.RemoveChild(c)
		case c.DataAtom == atom.Html || c.DataAtom == atom.Head:
			c.Attr = nil
			s.children(c, depth+1)
		case !allowed[c.DataAtom] || depth > 400 && c.DataAtom != atom.Style:
			// Unknown elements such as Word's <o:p> go, but their text stays. So do elements
			// inside very many others.
			for g := c.FirstChild; g != nil; g = c.FirstChild {
				c.RemoveChild(g)
				n.InsertBefore(g, c)
				if next == c.NextSibling {
					next = g
				}
			}
			n.RemoveChild(c)
		case c.DataAtom == atom.Style:
			c.Attr = nil
			if c.FirstChild != nil {
				c.FirstChild.Data = s.css(c.FirstChild.Data)
			}
		default:
			s.attributes(c)
			if c.DataAtom == atom.Img && !hasAttr(c, "src") && !hasAttr(c, "alt") {
				n.RemoveChild(c)
			} else {
				s.children(c, depth+1)
			}
		}
		c = next
	}
}

func hasAttr(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if a.Key == key && a.Val != "" {
			return true
		}
	}
	return false
}

func (s *sanitizer) attributes(n *html.Node) {
	var keep []html.Attribute
	for _, a := range n.Attr {
		key := strings.ToLower(a.Key)
		switch {
		case a.Namespace != "":
		case key == "style":
			if v := s.css(a.Val); v != "" {
				keep = append(keep, html.Attribute{Key: key, Val: v})
			}
		case key == "background":
			s.blocked++
		case key == "src" && n.DataAtom == atom.Img:
			if v := s.picture(a.Val); v != "" {
				keep = append(keep, html.Attribute{Key: "src", Val: v})
			}
		case key == "href" && n.DataAtom == atom.A:
			if v := safeLink(a.Val); v != "" {
				keep = append(keep, html.Attribute{Key: "data-href", Val: v}, html.Attribute{Key: "tabindex", Val: "0"},
					html.Attribute{Key: "role", Val: "link"}, html.Attribute{Key: "title", Val: v})
			}
		case key == "title" && n.DataAtom == atom.A: // replaced by the real address
		case allowedAttrs[key]:
			keep = append(keep, html.Attribute{Key: key, Val: a.Val})
		}
	}
	n.Attr = keep
}

// picture returns a data URL for a picture inside the message, or "" for one that is elsewhere.
func (s *sanitizer) picture(src string) string {
	src = strings.TrimSpace(src)
	lower := strings.ToLower(src)
	if strings.HasPrefix(lower, "data:image/") && !strings.HasPrefix(lower, "data:image/svg") {
		return src
	}
	if id, ok := strings.CutPrefix(lower, "cid:"); ok {
		id = contentID(id)
		for _, a := range s.m.Attachments {
			if !strings.EqualFold(a.ContentID, id) {
				continue
			}
			mime := PictureType(a.Name, a.MIME)
			if mime == "" || a.Link != "" {
				return ""
			}
			b, err := a.Bytes(s.budget)
			if err != nil {
				return ""
			}
			s.budget -= len(b)
			return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b)
		}
		return ""
	}
	if src != "" {
		s.blocked++
	}
	return ""
}

// PictureType returns the MIME type of a picture that is safe to show, or "".
func PictureType(name, mime string) string {
	name, mime = strings.ToLower(name), strings.ToLower(mime)
	for ext, t := range map[string]string{
		".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".jpe": "image/jpeg", ".gif": "image/gif",
		".bmp": "image/bmp", ".webp": "image/webp",
	} {
		if strings.HasSuffix(name, ext) || mime == t {
			return t
		}
	}
	if mime == "image/jpg" || mime == "image/pjpeg" {
		return "image/jpeg"
	}
	return ""
}

var strayPercent = regexp.MustCompile(`%([^0-9a-fA-F]|[0-9a-fA-F][^0-9a-fA-F]|.?$)`)

func safeLink(href string) string {
	href = strings.TrimSpace(href)
	u, err := url.Parse(href)
	if err != nil {
		// Browsers accept a "%" that stands for itself, as in "50%off".
		for range 2 {
			href = strayPercent.ReplaceAllString(href, "%25$1")
		}
		if u, err = url.Parse(href); err != nil {
			return ""
		}
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "mailto":
		return u.String()
	}
	return ""
}

var (
	cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssImport  = regexp.MustCompile(`(?i)@(import|font-face|namespace|charset)[^;{}]*(;|\{[^}]*\}?)?`)
)

// Words that are taken out of style sheets. The first ones can load a file, the others can run code
// or cover the app.
var (
	cssLoads = []string{"url", "image-set", "image", "src", "expression"}
	cssRules = []string{"behavior", "-moz-binding", "position"}
)

// css removes everything from a style sheet that could load a file or cover the app.
func (s *sanitizer) css(v string) string {
	v = strings.NewReplacer("<!--", "", "-->", "", "<", "", "\x00", "").Replace(cssComment.ReplaceAllString(v, ""))
	// Escapes can spell out a blocked word; real emails don't need them.
	v = strings.ReplaceAll(v, `\`, "")
	// Removing one word can join the letters around it into another, so repeat until nothing
	// changes. Real style sheets need one or two rounds; one made to need many is left out.
	for range 6 {
		before := v
		v = cssImport.ReplaceAllStringFunc(v, func(string) string { s.blocked++; return "" })
		var n int
		v, n = cutWords(v, cssLoads, '(', ")", true)
		s.blocked += n
		if v, _ = cutWords(v, cssRules, ':', ";}", false); v == before {
			return v
		}
	}
	s.blocked++
	return ""
}

// cutWords removes each of the words that is followed by mark, up to one of the stop characters. With
// whole, the stop character goes too. It looks at each mark instead of at each letter, so that a very
// large style sheet can't keep the reader busy.
func cutWords(v string, words []string, mark byte, stop string, whole bool) (string, int) {
	var out strings.Builder
	kept, count := 0, 0 // v up to kept is already in out or removed
	for at := 0; ; {
		i := strings.IndexByte(v[at:], mark)
		if i < 0 {
			break
		}
		i += at
		at = i + 1
		before := strings.TrimRight(v[kept:i], " \t\r\n\f")
		for _, w := range words {
			start := len(before) - len(w)
			if start < 0 || !strings.EqualFold(before[start:], w) {
				continue
			}
			out.WriteString(before[:start])
			end := strings.IndexAny(v[at:], stop)
			switch {
			case end < 0:
				at = len(v)
			case whole:
				at += end + 1
			default:
				at += end
			}
			kept = at
			count++
			break
		}
	}
	if count == 0 {
		return v, 0
	}
	out.WriteString(v[kept:])
	return out.String(), count
}

// HTMLToText returns the readable text of an HTML body.
func HTMLToText(src string) string {
	var out strings.Builder
	z := html.NewTokenizer(strings.NewReader(src))
	skip := 0
	space := func(c byte) {
		if s := out.String(); s != "" && s[len(s)-1] != '\n' && (c == '\n' || s[len(s)-1] != ' ') {
			out.WriteByte(c)
		}
	}
	for {
		switch z.Next() {
		case html.ErrorToken:
			return strings.TrimSpace(out.String())
		case html.TextToken:
			if skip > 0 {
				continue
			}
			text := string(z.Text())
			if text == "" {
				continue
			}
			if r := []rune(text); unicode.IsSpace(r[0]) {
				space(' ')
			}
			out.WriteString(strings.Join(strings.Fields(text), " "))
			if r := []rune(text); unicode.IsSpace(r[len(r)-1]) {
				space(' ')
			}
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			name, _ := z.TagName()
			t := z.Token()
			switch atom.Lookup(name) {
			case atom.Script, atom.Style, atom.Title, atom.Template:
				if t.Type == html.StartTagToken {
					skip++
				} else if skip > 0 {
					skip--
				}
			case atom.Br, atom.P, atom.Div, atom.Tr, atom.Li, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Table, atom.Blockquote:
				space('\n')
			case atom.Td, atom.Th:
				space(' ')
			}
		}
	}
}
