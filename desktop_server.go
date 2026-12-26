//go:build server

package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// desktop stands in for Windows when the screens are developed in a browser, where there are no
// file dialogs. Files are chosen with environment variables instead.
type desktop struct{ app *application.App }

func newDesktop(app *application.App) desktop { return desktop{app} }

func (d desktop) Emit(event string, data any) { d.app.Event.Emit(event, data) }

// PickFiles returns the files in OPENPST_PICK, separated like the PATH variable.
func (d desktop) PickFiles() ([]string, error) {
	return filepath.SplitList(os.Getenv("OPENPST_PICK")), nil
}

// PickFolder returns OPENPST_SAVE.
func (d desktop) PickFolder(string) (string, error) { return os.Getenv("OPENPST_SAVE"), nil }

func (d desktop) PickSave(_, name string) (string, error) {
	return filepath.Join(os.Getenv("OPENPST_SAVE"), name), nil
}

func (d desktop) OpenFile(string, bool) error {
	return errors.New("files open only in the desktop app")
}

func (d desktop) OpenURL(string) error { return errors.New("links open only in the desktop app") }

func (d desktop) ShowFile(string) error { return errors.New("folders open only in the desktop app") }
