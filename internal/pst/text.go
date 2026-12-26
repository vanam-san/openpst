package pst

import (
	"encoding/binary"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/htmlindex"
)

var codepages = map[uint32]string{
	437: "ibm866", 866: "ibm866", 874: "windows-874", 932: "shift_jis", 936: "gbk", 949: "euc-kr", 950: "big5",
	1250: "windows-1250", 1251: "windows-1251", 1252: "windows-1252", 1253: "windows-1253", 1254: "windows-1254",
	1255: "windows-1255", 1256: "windows-1256", 1257: "windows-1257", 1258: "windows-1258",
	10000: "macintosh", 20127: "windows-1252", 20866: "koi8-r", 20932: "euc-jp", 21866: "koi8-u",
	28591: "windows-1252", 28592: "iso-8859-2", 28593: "iso-8859-3", 28594: "iso-8859-4", 28595: "iso-8859-5",
	28596: "iso-8859-6", 28597: "iso-8859-7", 28598: "iso-8859-8", 28599: "windows-1254", 28603: "iso-8859-13",
	28605: "iso-8859-15", 38598: "iso-8859-8-i", 50220: "iso-2022-jp", 50221: "iso-2022-jp", 50222: "iso-2022-jp",
	51932: "euc-jp", 51936: "gbk", 51949: "euc-kr", 52936: "gbk", 54936: "gb18030",
}

// Decode converts text stored in a Windows code page to UTF-8. Text that is already valid UTF-8
// and is not marked as something else is kept.
func Decode(b []byte, codepage uint32) string {
	if codepage == 0 || codepage == 65001 {
		if mostlyUTF8(b) {
			return strings.ToValidUTF8(string(b), "\uFFFD")
		}
	}
	if codepage == 1200 {
		return utf16le(b)
	}
	var enc encoding.Encoding = charmap.Windows1252
	if codepage == 437 {
		enc = charmap.CodePage437
	} else if codepage == 850 {
		enc = charmap.CodePage850
	} else if name := codepages[codepage]; name != "" {
		if e, err := htmlindex.Get(name); err == nil {
			enc = e
		}
	}
	out, err := enc.NewDecoder().Bytes(b)
	if err != nil {
		return strings.ToValidUTF8(string(b), "\uFFFD")
	}
	return string(out)
}

// mostlyUTF8 reports whether text is UTF-8, perhaps with a few damaged letters. Text in another
// code page almost never has valid letters of more than one byte.
func mostlyUTF8(b []byte) bool {
	if utf8.Valid(b) {
		return true
	}
	good, bad := 0, 0
	for len(b) > 0 && utf8.FullRune(b) { // a letter cut off at the end says nothing
		r, size := utf8.DecodeRune(b)
		if r == utf8.RuneError && size == 1 {
			bad++
		} else if size > 1 {
			good++
		}
		b = b[size:]
	}
	return good > bad
}

// UTF16 returns text in the form Outlook files keep it.
func UTF16(s string) []byte {
	var out []byte
	for _, c := range utf16.Encode([]rune(s)) {
		out = append(out, byte(c), byte(c>>8))
	}
	return out
}

func utf16le(b []byte) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[i*2:])
	}
	return string(utf16.Decode(u))
}

func decodeText(typ uint16, b []byte, codepage uint32) string {
	s := ""
	if typ == typeString {
		s = utf16le(b)
	} else {
		s = Decode(b, codepage)
	}
	return strings.TrimRight(s, "\x00")
}
