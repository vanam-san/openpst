// Package smime opens signed and encrypted emails (S/MIME). Windows checks the signatures and
// decrypts, with the certificates the user has on this PC. Nothing is fetched from the network.
package smime

import (
	"bytes"
	"errors"
	"mime"
	"strings"

	"github.com/vanam-san/openpst/internal/mail"
)

const maxLayers = 5 // signed inside encrypted inside signed, and so on

var (
	errNoKey     = errors.New("no certificate for this email is on this PC")
	errChanged   = errors.New("the email was changed after it was signed")
	errDamaged   = errors.New("the signed or encrypted part is damaged")
	errElsewhere = errors.New("signatures and encryption work only in the Windows app")
)

// signer is who signed an email. Trust says why Windows does not trust the certificate.
type signer struct{ name, email, trust string }

// Open returns the email that is inside a signed or encrypted one, or m itself for other emails.
// Without decrypt, only what can be read without a key or a check is opened, which is quick.
func Open(m *mail.Message, decrypt bool) *mail.Message {
	kind, data := wrapped(m)
	if kind == "" {
		return m
	}
	sec := &mail.Security{}
	inner, err := unwrap(kind, data, decrypt, sec, 0)
	if sec.Signed && sec.Problem == "" && err == nil && sec.Email != "" && m.From.Email != "" && !strings.EqualFold(sec.Email, m.From.Email) {
		sec.Problem = "The signature belongs to " + sec.Email + ", not to the sender."
	}
	out := *m
	out.Security = sec
	if err != nil {
		if sec.Problem == "" {
			sec.Problem = problem(err)
		}
		return &out
	}
	body, err := mail.Parse(inner)
	if err != nil {
		sec.Problem = "The content of this email can't be read."
		return &out
	}
	return out.WithContent(body)
}

func problem(err error) string {
	switch {
	case errors.Is(err, errNoKey):
		return "This email is encrypted. The certificate that opens it is not on this PC."
	case errors.Is(err, errElsewhere):
		return "Signed and encrypted emails can be checked only in the Windows app."
	case errors.Is(err, errChanged):
		return "The signature is not valid. This email was changed after it was signed."
	case errors.Is(err, errDamaged):
		return "The signed or encrypted part of this email is damaged."
	}
	return "This email can't be opened: " + err.Error() + "."
}

// wrapped finds the signed or encrypted content of an email. The kind is "cms" for a PKCS #7
// message and "mime" for text with a separate signature.
func wrapped(m *mail.Message) (kind string, data []byte) {
	if b := m.SignedSource(); b != nil {
		return "mime", b
	}
	class := strings.ToLower(m.Class)
	if len(m.Attachments) != 1 {
		return "", nil
	}
	a := m.Attachments[0]
	name, kind := strings.ToLower(a.Name), ""
	media, _, _ := mime.ParseMediaType(a.MIME)
	switch {
	case strings.Contains(class, ".smime.multipartsigned") || media == "multipart/signed":
		kind = "mime"
	case media == "application/pkcs7-mime" || media == "application/x-pkcs7-mime" || strings.HasSuffix(name, ".p7m") || strings.Contains(class, ".smime"):
		kind = "cms"
	default:
		return "", nil
	}
	b, err := a.Bytes(mail.MaxFile)
	if err != nil {
		return "", nil
	}
	return kind, b
}

func unwrap(kind string, data []byte, decrypt bool, sec *mail.Security, layer int) ([]byte, error) {
	if layer >= maxLayers {
		return nil, errDamaged
	}
	note := func(who signer, err error) {
		sec.Signed = true
		sec.Signer, sec.Email = who.name, who.email
		if err != nil {
			sec.Problem = problem(err)
		} else if who.trust != "" {
			sec.Problem = who.trust
		}
	}
	var content []byte
	if kind == "mime" {
		text, signature, err := splitSigned(data)
		if err != nil {
			return nil, err
		}
		if decrypt {
			note(verifyDetached(signature, text))
		}
		sec.Signed, content = true, text
	} else {
		what, inside, err := cms(data)
		if err != nil {
			return nil, err
		}
		if what == oidSigned {
			if decrypt {
				note(verify(data))
			}
			sec.Signed, content = true, inside
		} else {
			sec.Encrypted = true
			if !decrypt {
				return nil, errNoKey
			}
			if content, err = open(data); err != nil {
				return nil, err
			}
		}
	}
	// What was inside can be signed or encrypted again.
	head, _, _ := bytes.Cut(content, []byte("\r\n\r\n"))
	media, params, _ := mime.ParseMediaType(field(head, "content-type"))
	switch media {
	case "multipart/signed":
		if strings.Contains(strings.ToLower(params["protocol"]), "pkcs7") {
			return unwrap("mime", content, decrypt, sec, layer+1)
		}
	case "application/pkcs7-mime", "application/x-pkcs7-mime":
		p, err := mail.Parse(content)
		if err == nil && len(p.Attachments) == 1 {
			if b, err := p.Attachments[0].Bytes(mail.MaxFile); err == nil {
				return unwrap("cms", b, decrypt, sec, layer+1)
			}
		}
	}
	return content, nil
}

// field returns a header of a MIME part, with its continued lines joined.
func field(head []byte, name string) string {
	lines := strings.Split(strings.ReplaceAll(string(head[:min(len(head), 64<<10)]), "\r\n", "\n"), "\n")
	for i, line := range lines {
		k, v, ok := strings.Cut(line, ":")
		if line == "" {
			break
		}
		if !ok || !strings.EqualFold(strings.TrimSpace(k), name) {
			continue
		}
		for _, more := range lines[i+1:] {
			if more == "" || more[0] != ' ' && more[0] != '\t' {
				break
			}
			v += " " + strings.TrimSpace(more)
		}
		return strings.TrimSpace(v)
	}
	return ""
}

// splitSigned takes a multipart/signed text apart. The first part is returned exactly as it was
// signed, with the line ends the standard asks for.
func splitSigned(b []byte) (text, signature []byte, err error) {
	b = bytes.ReplaceAll(bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
	head, body, ok := bytes.Cut(b, []byte("\r\n\r\n"))
	_, params, e := mime.ParseMediaType(field(head, "content-type"))
	if !ok || e != nil || params["boundary"] == "" {
		return nil, nil, errDamaged
	}
	mark := []byte("\r\n--" + params["boundary"])
	body = append([]byte("\r\n"), body...)
	from := bytes.Index(body, mark)
	if from < 0 {
		return nil, nil, errDamaged
	}
	next := func() ([]byte, bool) {
		rest := body[from+len(mark):]
		line := bytes.Index(rest, []byte("\r\n"))
		if line < 0 {
			return nil, false
		}
		end := bytes.Index(rest[line:], mark)
		if end < 0 {
			return nil, false
		}
		start := min(line+2, line+end)
		part := rest[start:max(start, line+end)]
		from += len(mark) + line + end
		return part, true
	}
	text, ok = next()
	if !ok {
		return nil, nil, errDamaged
	}
	part, ok := next()
	if !ok {
		return nil, nil, errDamaged
	}
	p, e := mail.Parse(part)
	if e != nil || len(p.Attachments) != 1 {
		return nil, nil, errDamaged
	}
	signature, e = p.Attachments[0].Bytes(1 << 20)
	if e != nil {
		return nil, nil, errDamaged
	}
	return text, signature, nil
}

const oidSigned = "\x2A\x86\x48\x86\xF7\x0D\x01\x07\x02" // 1.2.840.113549.1.7.2

// cms returns the kind of a PKCS #7 message and, for a signed one, its content.
func cms(b []byte) (kind string, content []byte, err error) {
	inside := func(b []byte, tag byte) ([]byte, []byte, error) {
		t, v, rest, err := element(b, 0)
		if err != nil || t != tag {
			return nil, nil, errDamaged
		}
		return v, rest, nil
	}
	seq, _, err := inside(b, 0x30)
	if err != nil {
		return "", nil, err
	}
	oid, rest, err := inside(seq, 0x06)
	if err != nil {
		return "", nil, err
	}
	if string(oid) != oidSigned {
		return string(oid), nil, nil
	}
	for _, tag := range []byte{0xA0, 0x30} {
		if rest, _, err = inside(rest, tag); err != nil {
			return "", nil, err
		}
	}
	for _, tag := range []byte{0x02, 0x31} { // version, digest algorithms
		if _, rest, err = inside(rest, tag); err != nil {
			return "", nil, err
		}
	}
	info, _, err := inside(rest, 0x30)
	if err != nil {
		return "", nil, err
	}
	if _, rest, err = inside(info, 0x06); err != nil {
		return "", nil, err
	}
	if rest, _, err = inside(rest, 0xA0); err != nil {
		return "", nil, err
	}
	content, err = octets(rest, 0)
	return oidSigned, content, err
}

// element reads one BER value. Its length may be left open, ended by two zero bytes.
func element(b []byte, depth int) (tag byte, value, rest []byte, err error) {
	if len(b) < 2 || depth > 32 || b[0]&0x1F == 0x1F {
		return 0, nil, nil, errDamaged
	}
	tag = b[0]
	size, head := int(b[1]), 2
	switch {
	case size == 0x80:
		if tag&0x20 == 0 {
			return 0, nil, nil, errDamaged
		}
		for at := b[2:]; ; {
			if len(at) < 2 {
				return 0, nil, nil, errDamaged
			}
			if at[0] == 0 && at[1] == 0 {
				return tag, b[2 : len(b)-len(at)], at[2:], nil
			}
			if _, _, at, err = element(at, depth+1); err != nil {
				return 0, nil, nil, err
			}
		}
	case size > 0x80:
		n := size & 0x7F
		if n > 4 || len(b) < 2+n {
			return 0, nil, nil, errDamaged
		}
		size, head = 0, 2+n
		for _, c := range b[2:head] {
			size = size<<8 | int(c)
		}
	}
	if size > len(b)-head {
		return 0, nil, nil, errDamaged
	}
	return tag, b[head : head+size], b[head+size:], nil
}

// octets reads a byte string, which may be cut into pieces.
func octets(b []byte, depth int) ([]byte, error) {
	tag, v, _, err := element(b, depth)
	if err != nil {
		return nil, err
	}
	if tag == 0x04 {
		return v, nil
	}
	if tag != 0x24 || depth > 8 {
		return nil, errDamaged
	}
	var out []byte
	for len(v) > 0 {
		part, err := octets(v, depth+1)
		if err != nil {
			return nil, err
		}
		out = append(out, part...)
		if _, _, v, err = element(v, depth); err != nil {
			return nil, err
		}
	}
	return out, nil
}
