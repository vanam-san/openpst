package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var (
	errMailbox = errors.New("This is a mailbox file. Choose another name.")
	errInUse   = errors.New("This email is open in OpenPST. Choose another name.")
	errTaken   = errors.New("A file with this name already exists. Choose another name.")
)

// writable refuses to save over a file that OpenPST reads from, or over any Outlook data file.
// Every save to a name the user chose must ask it first.
func (s *Service) writable(path string) error {
	path = strings.TrimRight(path, ". ") // as Windows does
	existing, err := os.Stat(path)
	exists := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pst", ".ost":
		if exists {
			return errMailbox
		}
	}
	same := func(source string) bool {
		if strings.EqualFold(filepath.Clean(source), filepath.Clean(path)) {
			return true // also when its drive is not connected now
		}
		if !exists {
			return false
		}
		info, err := os.Stat(source)
		return err == nil && os.SameFile(info, existing)
	}
	for _, p := range s.library.openedFiles() {
		if same(p) {
			return errInUse
		}
	}
	x, _, err := s.parts()
	if err != nil {
		return nil // no files can be added without an index
	}
	sources, err := x.Sources()
	if err != nil {
		return err
	}
	for _, src := range sources {
		if same(src.Path) {
			switch strings.ToLower(filepath.Ext(src.Path)) {
			case ".msg", ".eml":
				return errInUse
			}
			return errMailbox
		}
	}
	return nil
}
