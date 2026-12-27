package index

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func fill(t *testing.T, x *Index, path string, status Status, n int) int64 {
	t.Helper()
	id, err := x.AddSource(Source{Path: path, Name: path, Status: Waiting, Unlocked: true})
	if err != nil {
		t.Fatal(err)
	}
	folders, err := x.Start(id, n, []Folder{{Node: 1, Path: "Inbox"}})
	if err != nil {
		t.Fatal(err)
	}
	var emails []Email
	for i := range n {
		emails = append(emails, Email{Folder: folders[1], Node: uint32(i), Subject: fmt.Sprint("word ", i), Sent: int64(i + 1), Kind: Kinds[i%5]})
	}
	if err := x.Add(id, emails, 0, n); err != nil {
		t.Fatal(err)
	}
	if status == Ready {
		err = x.Finish(id)
	} else {
		err = x.SetStatus(id, status, "")
	}
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func count(t *testing.T, x *Index, q Query) int {
	t.Helper()
	ids, err := x.Search(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	return len(ids)
}

// TestOddFolders keeps the index in folders whose names mean something in a web address.
func TestOddFolders(t *testing.T) {
	for _, name := range []string{"50% off", "a#b", "%20", "a&b=c;d", "é 漢"} {
		dir := filepath.Join(t.TempDir(), name)
		x, err := Open(dir)
		if err != nil {
			t.Fatal(name, err)
		}
		fill(t, x, "a", Ready, 5)
		x.Close()
		if _, err := os.Stat(filepath.Join(dir, FileName)); err != nil {
			t.Error(name, err)
		}
		if x, err = Open(dir); err != nil || count(t, x, Query{}) != 5 {
			t.Error(name, err)
		}
		x.Close()
	}
}

func TestKinds(t *testing.T) {
	x, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	id := fill(t, x, "a", Ready, 100)
	if a, b, c := count(t, x, Query{Text: "word"}), count(t, x, Query{Kind: "contact"}), count(t, x, Query{Kind: "email", Text: "word"}); a != 100 || b != 20 || c != 20 {
		t.Error(a, b, c)
	}
	if s, _ := x.Source(id); s.Emails != 20 || s.Others != 80 {
		t.Errorf("%+v", s)
	}
}

// TestUpgrade opens an index made by OpenPST 0.1.0.
func TestClearLeftovers(t *testing.T) {
	x, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	id, err := x.AddSource(Source{Path: "a.pst", Status: Ready})
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []int64{id, 98, 99} { // the last two are not in the list
		folders, err := x.Start(source, 1, []Folder{{Node: 1, Path: "Inbox"}})
		if err != nil {
			t.Fatal(err)
		}
		if err := x.Add(source, []Email{{Folder: folders[1], Subject: "hello"}}, 0, 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := x.ClearLeftovers(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"SELECT count(*) FROM emails", "SELECT count(*) FROM folders", "SELECT count(*) FROM words WHERE words MATCH 'hello'"} {
		var n int
		if err := x.read.QueryRow(q).Scan(&n); err != nil || n != 1 {
			t.Error(q, n, err)
		}
	}
}

func TestUpgrade(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, FileName))+"?_pragma=journal_mode(wal)")
	if err != nil {
		t.Fatal(err)
	}
	old := strings.NewReplacer(" AUTOINCREMENT", "", "\n\tothers INTEGER NOT NULL DEFAULT 0, unlocked INTEGER NOT NULL DEFAULT 0", "",
		"damaged INTEGER NOT NULL DEFAULT 0,", "damaged INTEGER NOT NULL DEFAULT 0", ", kind INTEGER NOT NULL DEFAULT 0", "", ", files, kind)", ", files)").Replace(schema)
	if _, err := db.Exec(old + `PRAGMA user_version = 1;
		INSERT INTO sources (id, path, name, size, mod_time, key, status, total, done, emails) VALUES
			(1, 'a.pst', 'a.pst', 1, 5, '', 'ready', 2, 2, 2), (2, 'b.eml', 'b.eml', 1, 5, '', 'ready', 1, 1, 1),
			(3, 'c.pst', 'c.pst', 1, 5, '', 'locked', 0, 0, 0), (4, 'd.pst', 'd.pst', 1, 5, '', 'waiting', 9, 4, 0), (5, 'E.MSG', 'E.MSG', 1, 5, '', 'ready', 1, 1, 1);
		INSERT INTO emails (source, folder, node, subject, sender, sender_email, recipients, sent, files, damaged, snippet)
			VALUES (1, 1, 1, 'one', '', '', '', 1, 0, 0, ''), (1, 1, 2, 'two', '', '', '', 2, 0, 0, '');
		INSERT INTO words (rowid, subject) VALUES (1, 'one'), (2, 'two');`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	x, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	if n := count(t, x, Query{Text: "two", Kind: "email"}); n != 1 {
		t.Error(n)
	}
	list, err := x.Sources()
	if err != nil || len(list) != 5 {
		t.Fatal(list, err)
	}
	if list[4].Status != Changed || list[4].Error == "" {
		t.Errorf("%+v", list[4])
	}
	if err := x.SetStatus(5, Ready, ""); err != nil {
		t.Fatal(err)
	}
	if again, err := Open(dir); err != nil {
		t.Error(err)
	} else {
		if s, _ := again.Source(5); s.Status != Ready {
			t.Error("MSG files are marked each time")
		}
		again.Close()
	}
	if list[0].Status != Changed || list[0].Error == "" || list[1].Status != Ready || !list[1].Unlocked || list[2].Unlocked || list[3].ModTime != 0 {
		t.Errorf("%+v", list)
	}
}

// TestLoadWhileRemoving searches for the first time while files come and go.
func TestLoadWhileRemoving(t *testing.T) {
	for range 20 {
		x, err := Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		keep, gone := fill(t, x, "keep", Ready, 50), fill(t, x, "gone", Ready, 50)
		var wg sync.WaitGroup
		wg.Go(func() { x.Load() })
		wg.Go(func() { x.SetStatus(gone, Removing, ""); x.Clear(context.Background(), gone, true) })
		wg.Wait()
		if n := count(t, x, Query{}); n != 50 {
			t.Fatalf("%d emails are left of file %d", n, keep)
		}
		x.Close()
	}
}

// TestClear removes one file of several, and then the last one.
func TestClear(t *testing.T) {
	x, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	a, b := fill(t, x, "a.pst", Ready, 25_000), fill(t, x, "b.pst", Ready, 3000)
	count := func(table string) (n int) {
		if err := x.read.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	pages := count("words_data")
	if err := x.Clear(context.Background(), a, true); err != nil {
		t.Fatal(err)
	}
	if count("emails") != 3000 || count("words") != 3000 || count("words_data") > pages/2 {
		t.Error(count("emails"), count("words"), count("words_data"), pages)
	}
	if log, err := os.Stat(filepath.Join(x.Dir(), "openpst-index.db-wal")); err != nil || log.Size() > 0 {
		t.Error("the log still holds the removed emails", log.Size(), err)
	}
	if err := x.Clear(context.Background(), b, false); err != nil {
		t.Fatal(err)
	}
	if count("emails") != 0 || count("words") != 0 || count("words_data") > 5 {
		t.Error(count("emails"), count("words"), count("words_data"))
	}
	if s, err := x.Source(b); err != nil || s.Emails != 0 {
		t.Error(s, err)
	}
	c := fill(t, x, "c.pst", Ready, 10)
	if r, err := x.Search(context.Background(), Query{Sources: []int64{c}}); err != nil || len(r) != 10 {
		t.Error(r, err)
	}
}
