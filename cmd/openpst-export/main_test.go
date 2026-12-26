package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func try(t *testing.T, input string, args ...string) (string, error) {
	t.Helper()
	in, err := os.Create(filepath.Join(t.TempDir(), "in"))
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	io.WriteString(in, input)
	in.Seek(0, io.SeekStart)
	var out bytes.Buffer
	err = run(args, in, &out, io.Discard)
	return out.String(), err
}

func TestRun(t *testing.T) {
	const small, protected = "../../testdata/files/small.pst", "../../testdata/files/protected.pst"
	dir := t.TempDir()
	if out, err := try(t, "", "folders", small); err != nil || !strings.Contains(out, "Inbox") {
		t.Error(out, err)
	}
	if out, err := try(t, "", "-folder", "inbox", "-only", "-to", dir, "-format", "msg", "emails", small); err != nil || !strings.Contains(out, "files saved in") {
		t.Error(out, err)
	}
	if list, _ := filepath.Glob(filepath.Join(dir, "Inbox", "*.msg")); len(list) == 0 {
		t.Error("nothing was saved")
	}
	for _, bad := range [][]string{{"emails"}, {"-format", "doc", "emails", small}, {"-folder", "nowhere", "emails", small}, {"emails", "none.pst"}, {"steal", small}} {
		if _, err := try(t, "", bad...); err == nil {
			t.Error(bad, "worked")
		}
	}
	for _, password := range []string{"", "wrong\n"} {
		if _, err := try(t, password, "folders", protected); err == nil {
			t.Error("opened without the password")
		}
	}
	if out, err := try(t, "harbour-test-42\r\n", "folders", protected); err != nil || !strings.Contains(out, "Inbox") {
		t.Error(out, err)
	}
}
