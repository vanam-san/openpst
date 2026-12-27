package mail

import (
	"bufio"
	"io"
	"strings"
)

// WriteText writes the email as plain text: who it is from and for, its details, the names of its
// attachments, and then the message.
func (m *Message) WriteText(out io.Writer) error {
	w := bufio.NewWriter(out)
	w.WriteString("\uFEFF") // says the text is UTF-8
	line := func(name, value string) {
		if value = strings.Join(strings.Fields(value), " "); value != "" {
			w.WriteString(name + ": " + value + "\r\n")
		}
	}
	line("Subject", m.Subject)
	for _, f := range m.summary() {
		line(f.Name, f.Value)
	}
	var names []string
	for _, a := range m.Files() {
		if !a.Hidden {
			names = append(names, a.Name)
		}
	}
	line("Attachments", strings.Join(names, "; "))
	text := strings.ReplaceAll(strings.ReplaceAll(m.PlainText(), "\r\n", "\n"), "\r", "\n")
	w.WriteString("\r\n" + strings.ReplaceAll(strings.TrimRight(text, "\n"), "\n", "\r\n") + "\r\n")
	return w.Flush() // the writer remembers the first error
}

// summary lists who an email is from and for, and what other items hold besides their text.
func (m *Message) summary() []Field {
	var out []Field
	add := func(name, value string) {
		if value != "" {
			out = append(out, Field{name, value})
		}
	}
	join := func(list []Address) string {
		var out []string
		for _, a := range list {
			out = append(out, a.String())
		}
		return strings.Join(out, "; ")
	}
	if m.Kind == "email" || m.Kind == "" {
		add("From", m.From.String())
		add("To", join(m.To))
		add("Cc", join(m.Cc))
		add("Bcc", join(m.Bcc))
		if !m.Date.IsZero() {
			add("Date", m.Date.Local().Format("2 January 2006, 15:04"))
		}
	}
	return append(out, m.Details...)
}
