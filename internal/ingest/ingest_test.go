package ingest

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vanam-san/openpst/internal/index"
	"github.com/vanam-san/openpst/internal/pst"
)

const files = "../../testdata/files/"

type app struct {
	*testing.T
	dir string
	x   *index.Index
	q   *Queue
}

func start(t *testing.T, dir string) *app {
	t.Helper()
	x, err := index.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := &app{t, dir, x, nil}
	a.q = New(x, func() {})
	t.Cleanup(func() { a.q.Pause(); x.Close() })
	return a
}

func (a *app) add(path string) index.Source {
	a.Helper()
	s, err := a.q.Add(path)
	if err != nil {
		a.Fatal(err)
	}
	return s
}

func (a *app) wait(id int64, want index.Status) index.Source {
	a.Helper()
	for range 1200 {
		s, err := a.x.Source(id)
		if err != nil {
			a.Fatal(err)
		}
		if s.Status == want {
			return s
		}
		if s.Status == index.Failed {
			a.Fatal(s.Error)
		}
		time.Sleep(25 * time.Millisecond)
	}
	a.Fatalf("file %d did not become %s", id, want)
	return index.Source{}
}

func (a *app) search(q index.Query) []index.Email {
	a.Helper()
	ids, err := a.x.Search(context.Background(), q)
	if err != nil {
		a.Fatal(err)
	}
	out, err := a.x.Emails(ids)
	if err != nil {
		a.Fatal(err)
	}
	return out
}

func copyFile(t *testing.T, from, to string) string {
	t.Helper()
	in, err := os.Open(from)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return to
}

func TestSearch(t *testing.T) {
	a := start(t, t.TempDir())
	s := a.add(files + "small.pst")
	a.q.Start()
	if s = a.wait(s.ID, index.Ready); s.Emails != 200 || s.Damaged != 0 {
		t.Fatalf("%+v", s)
	}
	count := func(want int, q index.Query) []index.Email {
		t.Helper()
		got := a.search(q)
		if len(got) != want {
			t.Errorf("%+v found %d emails, want %d", q, len(got), want)
		}
		return got
	}
	all := count(200, index.Query{})
	if !slices.IsSortedFunc(all, func(a, b index.Email) int { return int(b.Sent - a.Sent) }) {
		t.Error("not newest first")
	}
	if old := count(200, index.Query{Oldest: true}); old[0].ID != all[199].ID {
		t.Error("not oldest first")
	}
	if one := count(1, index.Query{Text: "token000123x"}); len(one) == 1 && !strings.HasSuffix(one[0].Subject, "000123") {
		t.Errorf("wrong email %q", one[0].Subject)
	}
	count(1, index.Query{Text: "TOKEN000123X"})
	count(99, index.Query{Text: "token0000"})          // the start of a word
	count(0, index.Query{Text: `"token0000"`})         // quotes mean the whole word
	count(1, index.Query{Text: "ubersicht zoe cafe"})  // accents don't matter
	count(1, index.Query{Text: "日本語"})                 //
	count(20, index.Query{Text: "meeting notes docx"}) // words in an attachment name
	count(1, index.Query{Text: `"Renewal terms 1"`})   // whole phrase
	count(20, index.Query{Text: `"cost comparison"`})  //
	count(180, index.Query{Text: "token -comparison"}) // without a word
	count(0, index.Query{Text: "-token"})              //
	count(0, index.Query{Text: "- *"})                 //
	count(0, index.Query{Text: `subject:x OR (`})      // search syntax is just text
	count(200, index.Query{Text: `"reference`})        // an unfinished quote
	count(200, index.Query{Text: "token", Sources: []int64{s.ID}, From: 1, Until: 1 << 40})
}

func TestFilters(t *testing.T) {
	a := start(t, t.TempDir())
	s := a.add(files + "small.pst")
	a.q.Start()
	a.wait(s.ID, index.Ready)
	folders, err := a.x.Folders()
	if err != nil || len(folders) != 7 {
		t.Fatal(folders, err)
	}
	for _, f := range folders {
		if got := a.search(index.Query{Folders: []int64{f.ID}}); len(got) != f.Emails || got[0].Folder != f.ID {
			t.Errorf("%s: %d emails, want %d", f.Path, len(got), f.Emails)
		}
	}
	byHand := func(keep func(index.Email) bool) (n int) {
		for _, e := range a.search(index.Query{}) {
			if keep(e) {
				n++
			}
		}
		return n
	}
	day := time.Date(2020, 6, 1, 0, 0, 0, 0, time.UTC).Unix()
	for name, c := range map[string]struct {
		q    index.Query
		keep func(index.Email) bool
	}{
		"sender name":    {index.Query{Sender: "priya"}, func(e index.Email) bool { return e.Sender == "Priya Nair" }},
		"sender address": {index.Query{Sender: "tom@harrow.example"}, func(e index.Email) bool { return e.SenderEmail == "tom@harrow.example" }},
		"part of name":   {index.Query{Sender: "Fis"}, func(e index.Email) bool { return e.Sender == "Lena Fischer" }},
		"recipient":      {index.Query{Recipient: "sousa"}, func(e index.Email) bool { return strings.Contains(e.Recipients, "Sousa") }},
		"files":          {index.Query{Files: true}, func(e index.Email) bool { return e.Files }},
		"from":           {index.Query{From: day}, func(e index.Email) bool { return e.Sent >= day }},
		"until":          {index.Query{Until: day}, func(e index.Email) bool { return e.Sent < day }},
		"all together": {index.Query{Sender: "priya", Files: true, From: day, Text: "token"}, func(e index.Email) bool {
			return e.Sender == "Priya Nair" && e.Files && e.Sent >= day
		}},
		"other source": {index.Query{Sources: []int64{99}}, func(index.Email) bool { return false }},
	} {
		if got, want := len(a.search(c.q)), byHand(c.keep); got != want {
			t.Errorf("%s: %d emails, want %d", name, got, want)
		}
	}
}

func TestProtected(t *testing.T) {
	a := start(t, t.TempDir())
	s := a.add(files + "protected.pst")
	a.q.Start()
	if s.Status != index.Locked {
		t.Fatal(s.Status)
	}
	if ok, err := a.q.Unlock(s.ID, "wrong"); ok || err != nil {
		t.Fatal(ok, err)
	}
	if err := a.q.Skip(s.ID); err != nil {
		t.Fatal(err)
	}
	if got := a.search(index.Query{}); len(got) != 0 {
		t.Fatal("a skipped file is searchable")
	}
	if ok, err := a.q.Unlock(s.ID, "harbour-test-42"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if s = a.wait(s.ID, index.Ready); s.Emails != 200 {
		t.Fatal(s.Emails)
	}
	// The password must not be written anywhere.
	a.x.Close()
	entries, _ := os.ReadDir(a.dir)
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(a.dir, e.Name()))
		if strings.Contains(string(b), "harbour-test-42") {
			t.Errorf("%s holds the password", e.Name())
		}
	}
}

func TestDamaged(t *testing.T) {
	a := start(t, t.TempDir())
	s := a.add(files + "damaged.pst")
	a.q.Start()
	if s = a.wait(s.ID, index.Ready); s.Emails != 200 || s.Damaged != 1 {
		t.Fatalf("%d emails, %d damaged", s.Emails, s.Damaged)
	}
}

func TestOtherItems(t *testing.T) {
	a := start(t, t.TempDir())
	s := a.add("../../testdata/samples/ansi.pst") // holds one appointment
	a.q.Start()
	if s = a.wait(s.ID, index.Ready); s.Emails != 0 || s.Others != 1 || s.Total != 1 {
		t.Fatalf("%+v", s)
	}
	if got := a.search(index.Query{Kind: "event", Text: "olympus"}); len(got) != 1 || got[0].Kind != "event" {
		t.Errorf("%+v", got)
	}
	if got := a.search(index.Query{Kind: "email"}); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

// TestNoWayAroundThePassword tries everything that puts a file in the queue.
func TestNoWayAroundThePassword(t *testing.T) {
	a := start(t, t.TempDir())
	dir := t.TempDir()
	path := copyFile(t, files+"protected.pst", filepath.Join(dir, "a.pst"))
	s := a.add(path)
	a.q.Start()
	blocked := func(step string) {
		t.Helper()
		a.q.Pause()
		a.q.Start()
		time.Sleep(50 * time.Millisecond)
		if s, _ := a.x.Source(s.ID); s.Total != 0 || s.Status == index.Waiting || s.Status == index.Ready || s.Status == index.Indexing {
			t.Fatalf("after %s the file is %s with %d items", step, s.Status, s.Total)
		}
	}
	for _, status := range []index.Status{index.Locked, index.Skipped, index.Failed} {
		a.x.SetStatus(s.ID, status, "")
		if err := a.q.Retry(s.ID); !errors.Is(err, ErrLocked) {
			t.Error(status, err)
		}
		if err := a.q.Update(s.ID); !errors.Is(err, ErrLocked) {
			t.Error(status, err)
		}
		blocked("trying again")
	}
	a.x.SetStatus(s.ID, index.Missing, "")
	a.q.Check()
	blocked("finding the file again")
	os.Rename(path, filepath.Join(dir, "b.pst"))
	if err := a.q.Locate(s.ID, filepath.Join(dir, "b.pst")); err != nil {
		t.Error(err)
	}
	blocked("moving the file")
	a.x.SetStatus(s.ID, index.Waiting, "")
	a.q.Start()
	a.wait(s.ID, index.Locked)
	blocked("a damaged status")
}

// TestLocate finds a file under a new name while other files take the old one.
func TestLocate(t *testing.T) {
	a := start(t, t.TempDir())
	dir := t.TempDir()
	path, moved := filepath.Join(dir, "a.pst"), filepath.Join(dir, "b.pst")
	s := a.add(copyFile(t, files+"small.pst", path))
	a.q.Start()
	a.wait(s.ID, index.Ready)
	os.Rename(path, moved)
	a.q.Check()
	copyFile(t, files+"damaged.pst", path)
	if err := a.q.Locate(s.ID, moved); err != nil {
		t.Fatal(err)
	}
	if s, _ = a.x.Source(s.ID); s.Status != index.Ready || s.Path != moved {
		t.Errorf("%+v", s)
	}
	last := filepath.Join(dir, "c.pst")
	os.Rename(moved, last)
	a.q.Check()
	os.Chtimes(last, time.Now(), time.Now())
	if err := a.q.Locate(s.ID, last); err != nil {
		t.Fatal(err)
	}
	if s, _ = a.x.Source(s.ID); s.Status != index.Changed {
		t.Errorf("a file that changed while it was moved is %s", s.Status)
	}
}

// TestInterrupted closes the app in the middle of removing and updating files.
func TestInterrupted(t *testing.T) {
	a := start(t, t.TempDir())
	one, two := a.add(files+"small.pst"), a.add(files+"plain.eml")
	a.q.Start()
	a.wait(one.ID, index.Ready)
	a.wait(two.ID, index.Ready)
	a.q.Pause()
	a.x.SetStatus(two.ID, index.Removing, "")
	now, _ := a.x.Source(one.ID)
	a.x.SetFile(one.ID, now.Path, now.Name, now.Size, 0) // as Update does
	a.x.SetStatus(one.ID, index.Waiting, "")
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	a.x.Clear(canceled, one.ID, false)
	a.q.Check()
	if _, err := a.x.Source(two.ID); err == nil {
		t.Error("the file is still there")
	}
	a.q.Start()
	if s := a.wait(one.ID, index.Ready); s.Emails != 200 || len(a.search(index.Query{})) != 200 {
		t.Errorf("%+v", s)
	}
	if three := a.add(files + "plain.eml"); three.ID == two.ID {
		t.Error("an id was used twice")
	}
}

func TestSingleEmails(t *testing.T) {
	a := start(t, t.TempDir())
	msg, eml := a.add(files+"contract-renewal.msg"), a.add(files+"site-visit-notes.eml")
	a.q.Start()
	a.wait(msg.ID, index.Ready)
	a.wait(eml.ID, index.Ready)
	if got := a.search(index.Query{Text: "renewal terms", Files: true}); len(got) != 1 || got[0].Source != msg.ID || got[0].Sender != "Priya Nair" {
		t.Errorf("%+v", got)
	}
	if got := a.search(index.Query{Sender: "okoro"}); len(got) != 1 || got[0].Source != eml.ID {
		t.Errorf("%+v", got)
	}
}

func TestAddErrors(t *testing.T) {
	a := start(t, t.TempDir())
	s := a.add(files + "small.pst")
	if old, err := a.q.Add(files + "small.pst"); !errors.Is(err, ErrAdded) || old.ID != s.ID {
		t.Error(old, err)
	}
	if _, err := a.q.Add(files + "small.json"); !errors.Is(err, pst.ErrNotPST) || Describe(err) != "This is not an Outlook data file." {
		t.Error(err)
	}
	if _, err := a.q.Add(files + "none.pst"); !strings.HasPrefix(Describe(err), "The file can't be found") {
		t.Error(err)
	}
}

func TestRemoveAndUpdate(t *testing.T) {
	a := start(t, t.TempDir())
	one, two := a.add(files+"small.pst"), a.add(files+"damaged.pst")
	a.q.Start()
	a.wait(one.ID, index.Ready)
	a.wait(two.ID, index.Ready)
	if got := a.search(index.Query{Text: "token000123x"}); len(got) != 2 {
		t.Fatal(len(got))
	}
	if err := a.q.Remove(one.ID); err != nil {
		t.Fatal(err)
	}
	if got := a.search(index.Query{Text: "reference"}); len(got) != 200 || got[0].Source != two.ID {
		t.Fatal(len(got))
	}
	if err := a.q.Update(two.ID); err != nil {
		t.Fatal(err)
	}
	a.wait(two.ID, index.Ready)
	if got := a.search(index.Query{Text: "reference"}); len(got) != 200 {
		t.Fatal(len(got))
	}
}

// TestRemoveWhileIndexing removes a file that is being read and adds it again. The first reading
// must not go on, because it would keep the drive busy.
func TestRemoveWhileIndexing(t *testing.T) {
	a := start(t, t.TempDir())
	for range 20 {
		s := a.add(files + "small.pst")
		a.q.Start()
		for now, _ := a.x.Source(s.ID); now.Status == index.Waiting; now, _ = a.x.Source(s.ID) {
			time.Sleep(time.Millisecond)
		}
		if err := a.q.Remove(s.ID); err != nil {
			t.Fatal(err)
		}
		a.q.mu.Lock()
		if a.q.active[s.ID] != nil || len(a.q.held) != 0 {
			t.Error("a removed file is still being read")
		}
		a.q.mu.Unlock()
	}
	s := a.add(files + "small.pst")
	if a.wait(s.ID, index.Ready); len(a.search(index.Query{})) != 200 {
		t.Error("wrong number of emails after adding the file again")
	}
}

// TestAddLater adds files after the queue was started.
func TestAddLater(t *testing.T) {
	a := start(t, t.TempDir())
	one := a.add(files + "plain.eml")
	a.q.Start()
	a.wait(one.ID, index.Ready)
	two := a.add(files + "small.pst")
	a.wait(two.ID, index.Ready)
	a.q.Pause()
	three := a.add(files + "site-visit-notes.eml")
	time.Sleep(50 * time.Millisecond)
	if s, _ := a.x.Source(three.ID); s.Status != index.Waiting {
		t.Errorf("a file added during a pause is %s", s.Status)
	}
}

// TestUpdateInterrupted stops while the old emails are being cleared.
func TestUpdateInterrupted(t *testing.T) {
	a := start(t, t.TempDir())
	other := a.add(files + "plain.eml") // clearing the only file is a single step
	s := a.add(files + "small.pst")
	a.q.Start()
	a.wait(other.ID, index.Ready)
	a.wait(s.ID, index.Ready)
	a.q.Pause()
	now, _ := a.x.Source(s.ID)
	a.x.SetFile(s.ID, now.Path, now.Name, now.Size, 0) // as Update does
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	a.q.index(canceled, s.ID)
	if s, _ = a.x.Source(s.ID); s.Status != index.Waiting || s.Done != 0 || s.Total != 0 || s.ModTime != 0 {
		t.Errorf("%+v", s)
	}
	if err := a.q.Resume(); err != nil {
		t.Fatal(err)
	}
	if s = a.wait(s.ID, index.Ready); s.ModTime == 0 || len(a.search(index.Query{})) != 201 {
		t.Errorf("%+v", s)
	}
}

func TestMovedChangedMissing(t *testing.T) {
	a := start(t, t.TempDir())
	dir := t.TempDir()
	path := copyFile(t, files+"small.pst", filepath.Join(dir, "a.pst"))
	s := a.add(path)
	a.q.Start()
	a.wait(s.ID, index.Ready)
	a.q.Pause()
	check := func(want index.Status) {
		t.Helper()
		if err := a.q.Check(); err != nil {
			t.Fatal(err)
		}
		if got, _ := a.x.Source(s.ID); got.Status != want {
			t.Errorf("status %s, want %s", got.Status, want)
		}
	}
	check(index.Ready)
	moved := filepath.Join(dir, "b.pst")
	os.Rename(path, moved)
	check(index.Missing)
	if err := a.q.Locate(s.ID, files+"damaged.pst"); err != nil && !strings.Contains(err.Error(), "different file") {
		t.Error(err)
	}
	if err := a.q.Locate(s.ID, moved); err != nil {
		t.Fatal(err)
	}
	check(index.Ready)
	os.Rename(moved, path)
	check(index.Missing)
	if old, err := a.q.Add(path); err != nil || old.ID != s.ID { // adding it again also finds it
		t.Error(old, err)
	}
	check(index.Ready)
	os.Chtimes(path, time.Now(), time.Now())
	check(index.Changed)
	if got := a.search(index.Query{}); len(got) != 200 {
		t.Error("a changed file should stay searchable")
	}
}

// TestPauseResume needs the large file, which is not kept in the repository.
func TestPauseResume(t *testing.T) {
	path := os.Getenv("OPENPST_LARGE")
	if path == "" {
		t.Skip("set OPENPST_LARGE to large.pst")
	}
	dir := t.TempDir()
	a := start(t, dir)
	s := a.add(path)
	began := time.Now()
	a.q.Start()
	for i := 0; ; i++ {
		if s, _ = a.x.Source(s.ID); s.Done > 20_000 {
			break
		}
		if i > 4000 {
			t.Fatal("too slow")
		}
		time.Sleep(10 * time.Millisecond)
	}
	paused := time.Now()
	a.q.Pause()
	t.Logf("paused in %v", time.Since(paused))
	if s, _ = a.x.Source(s.ID); s.Status != index.Waiting || s.Done == 0 || s.Done >= s.Total || s.Emails != s.Done {
		t.Fatalf("%+v", s)
	}
	at := s.Done
	a.x.Close() // the app closes

	b := start(t, dir)
	b.q.Start()
	if s = b.wait(s.ID, index.Ready); s.Emails != 100_000 || s.Done != 100_000 {
		t.Fatalf("%+v", s)
	}
	t.Logf("stopped at %d, finished in %v", at, time.Since(began))
	for _, token := range []string{"token000001x", "token050000x", "token100000x"} {
		if got := b.search(index.Query{Text: token}); len(got) != 1 {
			t.Errorf("%s: %d emails", token, len(got))
		}
	}
	for _, q := range []string{"token00001x", "invoice", "the", "harbour -invoice", ""} {
		begin := time.Now()
		ids, err := b.x.Search(context.Background(), index.Query{Text: q})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%-18q %6d emails in %v", q, len(ids), time.Since(begin))
	}
	info, _ := os.Stat(filepath.Join(dir, index.FileName))
	t.Logf("index %d MB", info.Size()>>20)
}
