//go:build !server

package main

import (
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/vanam-san/openpst/internal/disk"
)

// desktop connects the service to Windows through Wails.
type desktop struct{ app *application.App }

func newDesktop(app *application.App) desktop { return desktop{app} }

func (d desktop) Emit(event string, data any) { d.app.Event.Emit(event, data) }

func (d desktop) PickFiles() ([]string, error) {
	return d.app.Dialog.OpenFile().SetTitle("Add email files").
		AddFilter("Email files (*.pst, *.ost, *.msg, *.eml)", "*.pst;*.ost;*.msg;*.eml").AddFilter("All files", "*.*").
		AttachToWindow(d.app.Window.Current()).PromptForMultipleSelection()
}

func (d desktop) PickFolder(title string) (string, error) {
	return d.app.Dialog.OpenFile().SetTitle(title).CanChooseFiles(false).CanChooseDirectories(true).CanCreateDirectories(true).
		AttachToWindow(d.app.Window.Current()).PromptForSingleSelection()
}

func (d desktop) PickSave(title, name string) (string, error) {
	dialog := d.app.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{Title: title, Filename: name, CanCreateDirectories: true})
	if ext := filepath.Ext(name); ext != "" {
		dialog.AddFilter(ext[1:]+" file", "*"+ext)
	}
	return dialog.AddFilter("All files", "*.*").AttachToWindow(d.app.Window.Current()).PromptForSingleSelection()
}

func (d desktop) OpenFile(path string, choose bool) error { return disk.Open(path, choose) }

func (d desktop) OpenURL(url string) error { return d.app.Browser.OpenURL(url) }

func (d desktop) ShowFile(path string) error { return d.app.Env.OpenFileManager(path, true) }
