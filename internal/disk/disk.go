// Package disk writes the files the user saves. It never leaves half a file and never replaces
// one the user did not choose to replace.
package disk

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Replace writes a file under a temporary name first, so a failure never leaves half a file.
func Replace(path string, write func(*os.File) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".openpst-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // does nothing after the rename
	if err := write(f); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Saver writes files next to each other, adding a number to names that are taken.
type Saver struct{ last map[string]int }

// New writes a new file in dir and returns its path.
func (s *Saver) New(dir, name string, write func(*os.File) error) (string, error) {
	path, err := s.free(dir, name)
	if err != nil {
		return "", err
	}
	return path, Replace(path, write)
}

// free finds a name that is not taken, remembering how far it got for thousands of equal names.
func (s *Saver) free(dir, name string) (string, error) {
	if s.last == nil {
		s.last = map[string]int{}
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	key := strings.ToLower(filepath.Join(dir, name))
	for n := s.last[key] + 1; n < 10_000_000; n++ {
		path := filepath.Join(dir, name)
		if n > 1 {
			path = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, n, ext))
		}
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			s.last[key] = n
			return path, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", errors.New("There are too many files with this name.")
}

// Folder makes a new folder in dir and returns its path.
func (s *Saver) Folder(dir, name string) (string, error) {
	path, err := s.free(dir, name)
	if err != nil {
		return "", err
	}
	return path, os.Mkdir(path, 0o755)
}

// programs are the kinds of file that can do harm as soon as they are opened.
var programs = " .exe .com .scr .pif .bat .cmd .js .jse .vbs .vbe .vb .ws .wsf .wsh .wsc .sct .ps1 .psm1 .psd1 .ps1xml .msi .msp .mst .msix .msixbundle .appx .appxbundle .appinstaller " +
	".hta .cpl .jar .jnlp .lnk .reg .scf .url .website .inf .ins .isp .chm .hlp .iso .img .vhd .vhdx .msc .xll .xlam .application .appref-ms .library-ms .search-ms .searchconnector-ms .settingcontent-ms .theme .themepack .diagcab .gadget .rdp .py .pyw .sys .dll .ocx .drv "

// Program reports whether opening a file with this name could run a program.
func Program(name string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimRight(name, ". ")))
	return ext != "" && strings.Contains(programs, " "+ext+" ")
}

// Date sets when a saved file was last changed. Files without a stored date keep the current one.
// It comes after MarkDownloaded, which also changes the date.
func Date(path string, t time.Time) {
	if !t.IsZero() {
		_ = os.Chtimes(path, t, t)
	}
}
