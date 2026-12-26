package disk

import (
	"os"

	"golang.org/x/sys/windows"
)

// MarkDownloaded tells Windows the file came from outside, so it warns before running programs
// and Office opens documents in Protected View.
func MarkDownloaded(path string) {
	_ = os.WriteFile(path+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0o600)
}

// Open opens a file in its default app, or lets the user choose the app.
func Open(path string, choose bool) error {
	verb := "open"
	if choose {
		verb = "openas"
	}
	v, err := windows.UTF16PtrFromString(verb)
	if err != nil {
		return err
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	if err = windows.ShellExecute(0, v, p, nil, nil, windows.SW_SHOWNORMAL); err != nil && !choose {
		return Open(path, true) // no app is set for this type
	}
	return err
}
