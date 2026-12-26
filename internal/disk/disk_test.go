package disk

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSaver(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("old"), 0o600)
	var s Saver
	for i, want := range []string{"a (2).txt", "a (3).txt", "a (4).txt"} {
		path, err := s.New(dir, "a.txt", func(f *os.File) error { _, err := f.WriteString("new"); return err })
		if err != nil || filepath.Base(path) != want {
			t.Error(i, path, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "old" {
		t.Error("a file was replaced")
	}
	if _, err := s.New(dir, "b.txt", func(*os.File) error { return errors.New("full") }); err == nil {
		t.Error("no error")
	}
	if list, _ := os.ReadDir(dir); len(list) != 4 {
		t.Error("a failed file was left behind", list)
	}
}

func TestProgram(t *testing.T) {
	for name, want := range map[string]bool{"a.exe": true, "A.JS": true, "a.pdf.lnk": true, "a.exe. ": true, "a.pdf": false, "a": false, "a.docx": false} {
		if Program(name) != want {
			t.Error(name)
		}
	}
}
