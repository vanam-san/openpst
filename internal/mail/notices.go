package mail

import (
	"mime"
	"net/mail"
	"strings"

	"github.com/vanam-san/openpst/internal/pst"
)

const maxNamed = 3 // senders named in a notice

// manySenders explains an email with more than one From line. Apps differ in which one they show.
func manySenders(shown Address, others []Address) string {
	var names []string
	for _, a := range others {
		if len(names) == maxNamed {
			names = append(names, "others")
			break
		}
		names = append(names, a.String())
	}
	if len(names) == 0 {
		return "This email has more than one From line. " + shown.String() + " is shown."
	}
	return "This email has more than one From line. " + shown.String() + " is shown. It also names " + strings.Join(names, ", ") + "."
}

// senderNotices compares the sender Outlook stored with the From line of the internet headers. It
// says nothing when either of the people the email is from matches, such as someone who sent it
// for another person, or when an address is not an internet address.
func senderNotices(m *Message, raw *pst.Message) []string {
	if m.Kind != "email" || raw.Headers == "" {
		return nil
	}
	var from []Address
	for _, line := range headerLines(raw.Headers, "From") {
		list, err := (&mail.AddressParser{WordDecoder: new(mime.WordDecoder)}).ParseList(line)
		if err != nil {
			return nil // a line that can't be read proves nothing
		}
		for _, a := range list {
			from = append(from, Address{a.Name, a.Address})
		}
	}
	if len(from) == 0 {
		return nil
	}
	var stored []string
	for _, tag := range []uint16{0x5D01, 0x0C1F, 0x5D02, 0x0065} {
		if s := raw.Str(tag); strings.Contains(s, "@") {
			stored = append(stored, strings.TrimSpace(s))
		}
	}
	for _, s := range stored {
		for _, a := range from {
			if strings.EqualFold(s, a.Email) {
				return nil
			}
		}
	}
	if len(stored) == 0 {
		return nil
	}
	return []string{"The sender shown is " + m.From.String() + ", but the internet headers say the email is from " + from[0].String() + "."}
}

// headerLines returns the values of a header, with lines that continue it joined.
func headerLines(headers, name string) []string {
	var out []string
	open := false
	for line := range strings.Lines(headers) {
		line = strings.TrimRight(line, "\r\n")
		if line != "" && (line[0] == ' ' || line[0] == '\t') {
			if open {
				out[len(out)-1] += " " + strings.TrimSpace(line)
			}
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if open = ok && strings.EqualFold(strings.TrimSpace(key), name); open {
			out = append(out, strings.TrimSpace(value))
		}
	}
	return out
}
