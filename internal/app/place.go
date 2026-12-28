package app

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/vanam-san/openpst/internal/index"
)

// DefaultIndexDir returns where a new search index goes: the "index" folder next to an installed
// app. An app that was not installed, or can't write there, uses dataDir. So does one whose earlier
// version already made an index in dataDir, and one installed outside the user's own folder home,
// where other people who use the PC could read the index.
func DefaultIndexDir(appDir, dataDir, home string) string {
	if rel, err := filepath.Rel(home, appDir); err != nil || !filepath.IsLocal(rel) {
		return dataDir
	}
	if _, err := os.Stat(filepath.Join(dataDir, index.FileName)); err == nil {
		return dataDir
	}
	if _, err := os.Stat(filepath.Join(appDir, "uninstall.exe")); err != nil {
		return dataDir
	}
	dir := filepath.Join(appDir, "index")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return dataDir
	}
	defer os.Remove(dir) // only does something while the folder is empty
	f, err := os.CreateTemp(dir, ".openpst-*")
	if err != nil {
		return dataDir
	}
	f.Close()
	os.Remove(f.Name())
	return dir
}

// indexFiles lists the files of the search index in dir, with those ResetIndex set aside.
func indexFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	var paths []string
	for _, e := range entries {
		ours, _ := filepath.Match(index.FileName+".*.old", e.Name())
		switch e.Name() {
		case index.FileName, index.FileName + "-wal", index.FileName + "-shm":
			ours = true
		}
		if ours && !e.IsDir() {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	return paths, err
}

func removeAll(paths []string) error {
	var failed error
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			failed = errors.Join(failed, err)
		}
	}
	return failed
}

// DeleteIndex deletes the search index for the uninstaller, wherever the user keeps it. Folders and
// all other files stay.
func DeleteIndex(configDir, defaultIndex string) error {
	set, err := loadSettings(filepath.Join(configDir, "settings.json"), defaultIndex)
	if err != nil {
		return err // the index may be in a folder we no longer know
	}
	// Without its drive the index can't be found, which is not the same as there being none.
	if _, err := os.Stat(filepath.VolumeName(set.IndexDir) + string(filepath.Separator)); err != nil {
		return err
	}
	paths, err := indexFiles(set.IndexDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return removeAll(paths)
}
