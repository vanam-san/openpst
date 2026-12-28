package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/vanam-san/openpst/internal/disk"
	"github.com/vanam-san/openpst/internal/export"
)

// Settings are the user's choices. They are kept in a small JSON file.
type Settings struct {
	Theme      string  `json:"theme"`      // "system", "light" or "dark"
	IndexDir   string  `json:"indexDir"`   // folder of the search index
	Unselected []int64 `json:"unselected"` // files left out of searches
	Layout     string  `json:"layout"`     // "default" or "classic", for the Folders screen

	Export export.Options `json:"export"` // the choices made last time
}

// loadSettings returns usable settings in any case. The error says that there is a file, but that it
// can't be read or is damaged.
func loadSettings(path, defaultIndex string) (Settings, error) {
	s := Settings{}
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &s)
	} else if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if s.Theme != "light" && s.Theme != "dark" {
		s.Theme = "system"
	}
	if s.IndexDir == "" {
		s.IndexDir = defaultIndex
	}
	if s.Layout != "classic" {
		s.Layout = "default"
	}
	if s.Export.What == "" {
		s.Export = export.Default()
	}
	s.Export = s.Export.Valid()
	if s.Unselected == nil {
		s.Unselected = []int64{}
	}
	return s, err
}

func (s Settings) save(path string) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return disk.Replace(path, func(f *os.File) error { _, err := f.Write(b); return err })
}
