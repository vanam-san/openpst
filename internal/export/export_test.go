package export

import (
	"context"
	"encoding/csv"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vanam-san/openpst/internal/mail"
	"github.com/vanam-san/openpst/internal/pst"
)

func open(t *testing.T, path string) *pst.File {
	t.Helper()
	f, err := pst.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func count(t *testing.T, dir string) map[string]int {
	out := map[string]int{}
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		if !d.IsDir() {
			out[filepath.Ext(path)]++
			if info, _ := d.Info(); info.Size() == 0 {
				t.Error(path, "is empty")
			}
		}
		return nil
	})
	return out
}

func TestWholeFile(t *testing.T) {
	f := open(t, "../../testdata/files/small.pst")
	for _, format := range []string{HTML, EML, MSG, Text, Original} {
		dir := t.TempDir()
		o := Default()
		o.Format = format
		calls := 0
		r, err := Folder(context.Background(), f, 0, dir, o, func(done, total int) { calls++ })
		if err != nil || r.Saved != 200 || r.Failed != 0 || calls != 201 {
			t.Fatalf("%s: %+v %v %d", format, r, err, calls)
		}
		n := 0
		for _, c := range count(t, dir) {
			n += c
		}
		if n != 200 {
			t.Error(format, n)
		}
		if _, err := os.Stat(filepath.Join(dir, "Inbox")); err != nil {
			t.Error(err)
		}
	}
}

func TestOneFolder(t *testing.T) {
	f := open(t, "../../testdata/files/small.pst")
	var inbox pst.Folder
	for _, x := range f.Folders() {
		if x.Path == "Inbox" {
			inbox = x
		}
	}
	dir := t.TempDir()
	o := Options{What: Emails, Format: EML, Name: "same", Files: true}
	r, err := Folder(context.Background(), f, inbox.ID, dir, o, func(int, int) {})
	if err != nil || r.Failed != 0 {
		t.Fatal(r, err)
	}
	if list, _ := filepath.Glob(filepath.Join(dir, "same*.eml")); len(list) != inbox.Count {
		t.Errorf("%d emails, want %d", len(list), inbox.Count)
	}
	files := r.Saved - inbox.Count
	dir = t.TempDir()
	if r, err = Folder(context.Background(), f, inbox.ID, dir, Options{What: Attachments}, func(int, int) {}); err != nil || r.Saved != files || files == 0 {
		t.Errorf("%d attachments, want %d, %v", r.Saved, files, err)
	}
	dir = t.TempDir()
	if r, err = Folder(context.Background(), f, inbox.ID, dir, Options{What: Properties}, func(int, int) {}); err != nil || r.Saved != 1 {
		t.Fatal(r, err)
	}
	b, _ := os.ReadFile(r.Path)
	lines, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(b), "\uFEFF"))).ReadAll()
	if err != nil || len(lines) < inbox.Count*10 || lines[1][0] != "Inbox" {
		t.Error(len(lines), err)
	}
}

func TestDamagedAndStopped(t *testing.T) {
	f := open(t, "../../testdata/files/damaged.pst")
	dir := t.TempDir()
	r, err := Folder(context.Background(), f, 0, dir, Options{What: Emails, Format: EML}, func(int, int) {})
	if err != nil || r.Saved != 200 || r.Failed != 1 {
		t.Errorf("%+v %v", r, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	r, err = Folder(ctx, f, 0, t.TempDir(), Options{Format: MSG}, func(done, _ int) {
		if done == 5 {
			cancel()
		}
	})
	if err != context.Canceled || r.Saved != 6 {
		t.Errorf("%+v %v", r, err)
	}
}

func TestName(t *testing.T) {
	m := &mail.Message{Subject: "Re: A/B \r\n test?", From: mail.Address{Name: "Zoë"}, Date: time.Date(2024, 3, 5, 9, 8, 7, 0, time.Local)}
	for pattern, want := range map[string]string{
		"{date} {time} {subject}": "2024-03-05 09.08.07 Re_ A_B test_", "{from}-{folder}-{number}": "Zoë-Sub-000007", "../../{subject}": ".._.._Re_ A_B test_",
		"{to}": "Email 7", "CON": "_CON", "{nothing}": "{nothing}",
	} {
		if got := Name(pattern, m, "Inbox/Sub", 7); got != want {
			t.Errorf("%s: got %q, want %q", pattern, got, want)
		}
	}
	m.Subject = strings.Repeat("long ", 100)
	if got := Name("{subject}{subject}", m, "", 1); len(got) > 120 {
		t.Error(len(got))
	}
}
