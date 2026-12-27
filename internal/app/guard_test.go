package app

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vanam-san/openpst/internal/export"
)

// copyOf puts a test file in a folder of its own, with an old date, and returns a check that it is
// still the same.
func copyOf(t *testing.T, name, as string) (path string, check func()) {
	t.Helper()
	b, err := os.ReadFile(files + name)
	if err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(t.TempDir(), as)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2020, 5, 6, 7, 8, 9, 0, time.UTC)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	return path, func() {
		t.Helper()
		now, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(now, b) {
			t.Errorf("%s was changed: %v", as, err)
		}
		if info, err := os.Stat(path); err != nil || !info.ModTime().Equal(old) {
			t.Errorf("%s has a new date: %v", as, err)
		}
	}
}

// TestNeverReplacesSources tries every kind of save on top of the files that are being read.
func TestNeverReplacesSources(t *testing.T) {
	k := start(t, t.TempDir())
	box, boxSame := copyOf(t, "small.pst", "box.pst")
	other, otherSame := copyOf(t, "small.pst", "never added.PST")
	added, addedSame := copyOf(t, "contract-renewal.msg", "added.msg")
	opened, openedSame := copyOf(t, "site-visit-notes.eml", "opened.eml")
	k.index(box, added)
	if _, err := k.s.OpenFile(opened); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "same file.eml")
	if err := os.Link(box, link); err != nil {
		t.Fatal(err)
	}
	gone, _ := copyOf(t, "plain.eml", "gone.eml")
	if bad, err := k.s.AddFiles([]string{gone}); err != nil || len(bad) > 0 {
		t.Fatal(err)
	}
	os.Remove(gone)

	tree, err := k.s.Tree(1)
	if err != nil {
		t.Fatal(err)
	}
	var key string
	for _, f := range tree {
		if f.Path == "Inbox" {
			rows, _ := k.s.Items(1, f.ID, Listing{Filter: "insurance"}, 0, 50)
			for _, r := range rows.Rows {
				if e, err := k.s.OpenItem(1, r.ID); err == nil && len(e.Attachments) > 1 {
					key = e.Key
				}
			}
		}
	}
	if key == "" {
		t.Fatal("no email with attachments")
	}
	e, _ := k.s.view(key)
	saves := map[string]func() (Saved, error){
		"attachment": func() (Saved, error) { return k.s.SaveAttachment(key, e.Attachments[0].Index) },
		"table":      func() (Saved, error) { return k.s.ExportProperties(key) },
		"pdf":        func() (Saved, error) { return k.s.ExportEmail(key, "pdf") },
		"eml":        func() (Saved, error) { return k.s.ExportEmail(key, "eml") },
		"msg":        func() (Saved, error) { return k.s.ExportEmail(key, "msg") },
	}
	for name, save := range saves {
		for path, want := range map[string]error{
			box: errMailbox, box + ".": errMailbox, other: errMailbox, added: errInUse, opened: errInUse, link: errMailbox, gone: errInUse,
			filepath.Join(filepath.Dir(box), ".", "x", "..", "box.pst"): errMailbox,
		} {
			// An email gets the right ending, so only names that have it are the user's choice.
			if (name == "eml" || name == "msg" || name == "pdf") && filepath.Ext(path) != "."+name {
				continue
			}
			k.d.save = path
			if got, err := save(); !errors.Is(err, want) || got.Path != "" {
				t.Errorf("%s over %s: %+v %v", name, filepath.Base(path), got, err)
			}
		}
	}
	// Windows asks about "opened", not about the "opened.eml" it becomes.
	b := filepath.Join(t.TempDir(), "mine")
	os.WriteFile(b+".eml", []byte("mine"), 0o600)
	k.d.save = b
	if _, err := k.s.ExportEmail(key, "eml"); !errors.Is(err, errTaken) {
		t.Error("replaced a file without asking", err)
	}
	// Ordinary saves still work, also over a file the user chose to replace.
	k.d.save = b + ".eml"
	if saved, err := k.s.ExportEmail(key, "eml"); err != nil || saved.Path != b+".eml" {
		t.Error(saved, err)
	}

	k.d.folder = filepath.Dir(box)
	if _, err := k.s.SaveAll(key, true); err != nil {
		t.Error(err)
	}
	o := export.Default()
	for _, o.Format = range []string{export.HTML, export.EML, export.MSG, export.Original} {
		if ok, err := k.s.Export(1, 0, o); !ok || err != nil {
			t.Fatal(ok, err)
		}
		k.s.export.wg.Wait()
	}
	for _, check := range []func(){boxSame, otherSame, addedSame, openedSame} {
		check()
	}
}
