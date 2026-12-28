package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vanam-san/openpst/internal/index"
)

func put(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDefaultIndexDir(t *testing.T) {
	home, data := t.TempDir(), t.TempDir()
	app := filepath.Join(home, "Programs")
	os.Mkdir(app, 0o700)
	if got := DefaultIndexDir(app, data, home); got != data {
		t.Error("an app that is not installed uses", got)
	}
	put(t, app, "uninstall.exe")
	want := filepath.Join(app, "index")
	if got := DefaultIndexDir(app, data, t.TempDir()); got != data {
		t.Error("other people could read the index in", got)
	}
	if got := DefaultIndexDir(app, data, home); got != want {
		t.Error("an installed app uses", got)
	}
	if _, err := os.Stat(want); !os.IsNotExist(err) {
		t.Error("asking left a folder behind")
	}
	put(t, data, index.FileName)
	if got := DefaultIndexDir(app, data, home); got != data {
		t.Error("the index of an earlier version is not used, but", got)
	}

	// A file in the way stands in for a folder that can't be written to.
	app, data = t.TempDir(), t.TempDir()
	put(t, app, "uninstall.exe", "index")
	if got := DefaultIndexDir(app, data, app); got != data {
		t.Error("a folder that can't be made is used", got)
	}
}

func TestIndexFolderIsRemembered(t *testing.T) {
	config, first := t.TempDir(), t.TempDir()
	New(&fakeDesktop{}, "test", config, first).Close()
	if got, _ := loadSettings(filepath.Join(config, "settings.json"), "elsewhere"); got.IndexDir != first {
		t.Error("after installing to another folder the index is looked for in", got.IndexDir)
	}
	home := t.TempDir()
	New(&fakeDesktop{}, "test", home, home).Close()
	if _, err := os.Stat(filepath.Join(home, "settings.json")); !os.IsNotExist(err) {
		t.Error("fixed the folder of an app on a USB drive")
	}
}

func TestDeleteIndex(t *testing.T) {
	config, dir := t.TempDir(), t.TempDir()
	put(t, dir, index.FileName, index.FileName+"-wal", index.FileName+"-shm", index.FileName+".20260101-000000.old",
		"mailbox.pst", "openpst-index.txt")
	if err := (Settings{IndexDir: dir}).save(filepath.Join(config, "settings.json")); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	put(t, other, index.FileName)
	if err := DeleteIndex(config, other); err != nil {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(dir)
	if len(left) != 2 || left[0].Name() != "mailbox.pst" || left[1].Name() != "openpst-index.txt" {
		t.Error("left:", left)
	}
	if _, err := os.Stat(filepath.Join(other, index.FileName)); err != nil {
		t.Error("deleted an index that is not in use")
	}
	// Without settings the default folder counts, and an index that was never made is no problem.
	if err := DeleteIndex(t.TempDir(), other); err != nil {
		t.Error(err)
	}
	if left, _ := os.ReadDir(other); len(left) != 0 {
		t.Error("left:", left)
	}
	if err := DeleteIndex(t.TempDir(), filepath.Join(other, "never", "made")); err != nil {
		t.Error(err)
	}
}

func TestDeleteIndexReportsFailure(t *testing.T) {
	config, dir := t.TempDir(), t.TempDir()
	put(t, dir, "file")
	if DeleteIndex(config, filepath.Join(dir, "file")) == nil {
		t.Error("an index folder that can't be read counts as deleted")
	}
	// Starting the app does not replace damaged settings.
	put(t, config, "settings.json")
	New(&fakeDesktop{}, "test", config, dir).Close()
	if DeleteIndex(config, dir) == nil {
		t.Error("damaged settings, which may name another folder, count as deleted")
	}
	if _, err := os.Stat(filepath.Join(dir, index.FileName)); err != nil {
		t.Error(err)
	}
}

// TestMoveLeavesNothing moves an index after a damaged one was set aside.
func TestMoveLeavesNothing(t *testing.T) {
	config, dir := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(dir, index.FileName), bytes.Repeat([]byte("not a database "), 1000), 0o600)
	d := &fakeDesktop{folder: t.TempDir()}
	s := New(d, "test", config, dir)
	defer s.Close()
	if err := s.ResetIndex(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ChangeIndexFolder(); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Error("left:", left)
	}
	s.Close()
	if err := DeleteIndex(config, dir); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(d.folder); len(left) != 0 {
		t.Error("left:", left)
	}
}

// TestLeaveDamagedIndex chooses another folder while the index can't be opened. That is allowed, but
// the user hears that the old one is still there.
func TestLeaveDamagedIndex(t *testing.T) {
	config, dir := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(dir, index.FileName), bytes.Repeat([]byte("not a database "), 1000), 0o600)
	d := &fakeDesktop{folder: t.TempDir()}
	s := New(d, "test", config, dir)
	defer s.Close()
	if _, err := s.ChangeIndexFolder(); err == nil || !strings.Contains(err.Error(), dir) {
		t.Error("the old index is not mentioned:", err)
	}
	if state, err := s.State(); err != nil || state.IndexError != "" || state.Settings.IndexDir != d.folder {
		t.Errorf("%+v %v", state, err)
	}
	if _, err := os.Stat(filepath.Join(dir, index.FileName)); err != nil {
		t.Error("deleted an index that was not copied")
	}
}

// TestMoveUnlistedIndex needs a folder whose files can be opened but not listed.
func TestMoveUnlistedIndex(t *testing.T) {
	k := start(t, t.TempDir())
	k.index(files + "plain.eml")
	if err := os.Chmod(k.home, 0o300); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(k.home, 0o700)
	if _, err := os.ReadDir(k.home); err == nil {
		t.Skip("this user can list every folder")
	}
	k.d.folder = t.TempDir()
	if _, err := k.s.ChangeIndexFolder(); err == nil {
		t.Error("switched to an empty index")
	}
	if n := len(k.search(index.Query{})); n != 1 {
		t.Error("emails:", n)
	}
}

// TestCopyIndexWithLog copies an index whose newest emails are not in the main file yet, as after
// closing it on a full drive.
func TestCopyIndexWithLog(t *testing.T) {
	k := start(t, t.TempDir())
	k.index(files + "plain.eml")
	from, to := t.TempDir(), t.TempDir()
	live, err := indexFiles(k.home)
	if err != nil {
		t.Fatal(err)
	}
	if err := copyIndex(live, from); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(from, index.FileName+"-wal")); err != nil || info.Size() == 0 {
		t.Fatal("nothing to test without a log:", err)
	}
	copied, _ := indexFiles(from)
	if err := copyIndex(copied, to); err != nil {
		t.Fatal(err)
	}
	x, err := index.Open(to)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	if sources, err := x.Sources(); err != nil || len(sources) != 1 || sources[0].Emails != 1 {
		t.Errorf("%+v %v", sources, err)
	}

	// When a file can't be copied, nothing stays in the new folder.
	to = t.TempDir()
	if err := copyIndex(append(copied, filepath.Join(from, "gone")), to); err == nil {
		t.Error("no error for a missing file")
	}
	if left, _ := os.ReadDir(to); len(left) != 0 {
		t.Error("left:", left)
	}
}
