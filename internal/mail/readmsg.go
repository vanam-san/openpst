package mail

import (
	"strings"

	"github.com/nlink-jp/mailparse"

	"github.com/vanam-san/openpst/internal/msg"
)

// parseMSG reads a MSG file with everything stored in it. It returns nil when b is something else,
// or too damaged for that.
func parseMSG(b []byte) *Message {
	if !msg.Is(b) {
		return nil
	}
	raw, err := msg.Read(b)
	if err != nil {
		return nil
	}
	m := FromPST(raw)
	if m.Kind == "" {
		m.Kind = "email" // settings are hidden in a mailbox, but someone chose to open this file
	}
	m.Size, m.Unread, m.Properties = int64(len(b)), false, Properties(raw)
	if m.HTML == "" && m.Text == "" && len(raw.RTF) > 0 && m.RichText() == nil {
		m.Problems = append(m.Problems, errRTF.Error())
	}
	m.fromHeaders(raw.Headers)
	nameless := func(a *Address) {
		if strings.EqualFold(a.Name, a.Email) {
			a.Name = "" // MSG files repeat the address when there is no name
		}
	}
	nameless(&m.From)
	for _, list := range [][]Address{m.To, m.Cc, m.Bcc} {
		for i := range list {
			nameless(&list[i])
		}
	}
	return m
}

// fromHeaders fills in what Outlook did not store, or knew only as a name inside one company.
func (m *Message) fromHeaders(headers string) {
	if strings.TrimSpace(headers) == "" {
		return
	}
	p, err := mailparse.Parse(strings.NewReader(strings.TrimSpace(headers)+"\r\n\r\n"), mailparse.Options{AssumeEML: true})
	if err != nil {
		return
	}
	h := fromParsed(p)
	if !strings.Contains(m.From.Email, "@") && strings.Contains(h.From.Email, "@") {
		m.From = Address{first(m.From.Name, h.From.Name), h.From.Email}
	}
	for _, list := range []struct {
		stored *[]Address
		header []Address
	}{{&m.To, h.To}, {&m.Cc, h.Cc}} {
		if len(*list.stored) != 0 && len(*list.stored) != len(list.header) {
			continue
		}
		complete := len(*list.stored) > 0
		for _, a := range *list.stored {
			complete = complete && strings.Contains(a.Email, "@")
		}
		if !complete {
			*list.stored = list.header
		}
	}
	m.Subject, m.MessageID = first(m.Subject, h.Subject), first(m.MessageID, h.MessageID)
	if m.Date.IsZero() {
		m.Date = h.Date
	}
}
