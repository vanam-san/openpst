// Command variants makes protected.pst and damaged.pst from small.pst.
// Usage: go run ./testdata/variants testdata/files
package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"log"
	"os"
	"path/filepath"
	"unicode/utf16"
)

// Password opens protected.pst. It exists only for this made-up test file.
const Password = "harbour-test-42"

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: variants <folder with small.pst>")
	}
	dir := os.Args[1]
	small, err := os.ReadFile(filepath.Join(dir, "small.pst"))
	if err != nil {
		log.Fatal(err)
	}

	protected := bytes.Clone(small)
	// The password property: id 0x67FF, type 32-bit number, value zero.
	at := only(protected, []byte{0xFF, 0x67, 0x03, 0x00, 0, 0, 0, 0})
	binary.LittleEndian.PutUint32(protected[at+4:], checksum([]byte(Password)))
	if err := repair(protected, at); err != nil {
		log.Fatal(err)
	}

	damaged := bytes.Clone(small)
	var text []byte
	for _, c := range utf16.Encode([]rune("token000052x")) {
		text = binary.LittleEndian.AppendUint16(text, c)
	}
	damaged[only(damaged, text)] ^= 0xFF // the block's checksum no longer matches

	for name, data := range map[string][]byte{"protected.pst": protected, "damaged.pst": damaged} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

func only(data, want []byte) int {
	if n := bytes.Count(data, want); n != 1 {
		log.Fatalf("expected one match for % x, found %d", want, n)
	}
	return bytes.Index(data, want)
}

func checksum(b []byte) uint32 { return ^crc32.Update(0xffffffff, crc32.IEEETable, b) }

// repair writes a new checksum for the block around the changed byte at off.
func repair(data []byte, off int) error {
	for start := off &^ 63; start >= max(0, off-8192); start -= 64 {
		for end := (off + 64) &^ 63; end <= start+8192; end += 64 {
			t := data[end-16:]
			size := int(binary.LittleEndian.Uint16(t))
			if (size+16+63)&^63 == end-start && size > off-start && binary.LittleEndian.Uint64(t[8:]) != 0 &&
				binary.LittleEndian.Uint16(t[2:]) == signature(uint64(start), binary.LittleEndian.Uint64(t[8:])) {
				binary.LittleEndian.PutUint32(t[4:], checksum(data[start:start+size]))
				return nil
			}
		}
	}
	return errors.New("no block found around the change")
}

// signature is the check value a block trailer keeps of its own position and id.
func signature(ib, bid uint64) uint16 {
	x := uint32(ib) ^ uint32(bid)
	return uint16(x>>16) ^ uint16(x)
}
