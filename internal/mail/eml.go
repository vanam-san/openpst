package mail

import (
	"bufio"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"net/mail"
	"strings"
	"time"
)

// WriteEML writes the email as an EML file with all its attachments. If some attachments can't be
// read, the rest is still written and the error is a *PartialError.
func (m *Message) WriteEML(out io.Writer) error {
	w := bufio.NewWriter(out)
	var partial PartialError
	// failed notes an attachment that could not be read. It returns an error only when the file
	// that is being written has the problem.
	failed := func(name string, err error) error {
		if err == nil {
			return nil
		}
		if bad := w.Flush(); bad != nil {
			return bad
		}
		partial.add(name, err)
		return nil
	}
	header := func(name, value string) {
		if value = strings.Join(strings.Fields(value), " "); value != "" {
			fmt.Fprintf(w, "%s: %s\r\n", name, value)
		}
	}
	list := func(name string, addresses []Address) {
		var parts []string
		for _, a := range addresses {
			parts = append(parts, headerAddress(a))
		}
		if len(parts) > 0 {
			fmt.Fprintf(w, "%s: %s\r\n", name, strings.Join(parts, ",\r\n "))
		}
	}
	if m.From != (Address{}) {
		list("From", []Address{m.From})
	}
	list("To", m.To)
	list("Cc", m.Cc)
	list("Bcc", m.Bcc)
	fmt.Fprintf(w, "Subject: %s\r\n", encodeWords(m.Subject))
	if !m.Date.IsZero() {
		header("Date", m.Date.Format(time.RFC1123Z))
	}
	header("Message-ID", m.MessageID)
	header("MIME-Version", "1.0")

	// The same email always gives the same file, so the separators come from its contents.
	sum := sha256.Sum256([]byte(m.Subject + "\x00" + m.Text + "\x00" + m.HTML))
	mixed, alternative := fmt.Sprintf("openpst-m-%x", sum[:12]), fmt.Sprintf("openpst-a-%x", sum[:12])
	fmt.Fprintf(w, "Content-Type: multipart/mixed; boundary=%q\r\n\r\n--%s\r\n", mixed, mixed)
	fmt.Fprintf(w, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", alternative)
	text := func(kind, body string) error {
		fmt.Fprintf(w, "--%s\r\nContent-Type: %s; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n", alternative, kind)
		return encode(w, func(e io.Writer) error { _, err := io.WriteString(e, body); return err })
	}
	plain := m.Text
	if len(m.Details) > 0 {
		plain = m.DetailText() + "\r\n" + plain
	}
	if plain != "" || m.HTML == "" {
		if err := text("text/plain", plain); err != nil {
			return err
		}
	}
	if m.HTML != "" {
		if err := text("text/html", m.HTML); err != nil {
			return err
		}
	}
	fmt.Fprintf(w, "--%s--\r\n", alternative)
	for _, a := range m.Attachments {
		kind := a.MIME
		if _, _, err := mime.ParseMediaType(kind); err != nil || strings.HasPrefix(kind, "multipart/") {
			kind = "application/octet-stream"
		}
		fmt.Fprintf(w, "--%s\r\n", mixed)
		if kind == "message/rfc822" {
			// The standard does not allow an attached email to be encoded.
			fmt.Fprintf(w, "Content-Type: message/rfc822\r\nContent-Disposition: %s\r\n\r\n", mime.FormatMediaType("attachment", map[string]string{"filename": a.Name}))
			if err := failed(a.Name, a.Save(w)); err != nil {
				return err
			}
			fmt.Fprint(w, "\r\n")
			continue
		}
		if a.Link != "" {
			fmt.Fprintf(w, "Content-Type: text/plain; charset=utf-8\r\nContent-Disposition: %s\r\n\r\n%s is not in this email. It is at %s\r\n",
				mime.FormatMediaType("attachment", map[string]string{"filename": a.Name + ".txt"}), a.Name, strings.Join(strings.Fields(a.Link), " "))
			continue
		}
		how := "attachment"
		if a.Inline {
			how = "inline"
		}
		fmt.Fprintf(w, "Content-Type: %s\r\nContent-Disposition: %s\r\n", kind, mime.FormatMediaType(how, map[string]string{"filename": a.Name}))
		if a.ContentID != "" {
			header("Content-ID", "<"+a.ContentID+">")
		}
		fmt.Fprint(w, "Content-Transfer-Encoding: base64\r\n\r\n")
		err := encode(w, func(e io.Writer) error { return failed(a.Name, a.Save(e)) })
		if err != nil {
			return err
		}
	}
	fmt.Fprintf(w, "--%s--\r\n", mixed)
	if err := w.Flush(); err != nil {
		return err
	}
	if len(partial.Names) > 0 {
		return &partial
	}
	return nil
}

func headerAddress(a Address) string {
	email := strings.Join(strings.Fields(a.Email), "")
	if !strings.Contains(email, "@") {
		// Not an internet address, such as an Exchange path: keep it as readable text.
		return mime.QEncoding.Encode("utf-8", strings.Join(strings.Fields(first(a.Name, a.Email)), " ")) + " <>"
	}
	return (&mail.Address{Name: a.Name, Address: email}).String()
}

func encodeWords(s string) string {
	return mime.QEncoding.Encode("utf-8", strings.Join(strings.Fields(s), " "))
}

// encode writes base64 in lines of 76 characters.
func encode(w io.Writer, fn func(io.Writer) error) error {
	lines := &lineWriter{w: w}
	e := base64.NewEncoder(base64.StdEncoding, lines)
	if err := fn(e); err != nil {
		return err
	}
	if err := e.Close(); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\r\n")
	return err
}

type lineWriter struct {
	w   io.Writer
	col int
}

func (l *lineWriter) Write(p []byte) (int, error) {
	total := len(p)
	for len(p) > 0 {
		if l.col == 76 {
			if _, err := io.WriteString(l.w, "\r\n"); err != nil {
				return 0, err
			}
			l.col = 0
		}
		n := min(76-l.col, len(p))
		if _, err := l.w.Write(p[:n]); err != nil {
			return 0, err
		}
		l.col += n
		p = p[n:]
	}
	return total, nil
}
