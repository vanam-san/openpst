//go:build !windows

package disk

import "errors"

// MarkDownloaded does something only in Windows.
func MarkDownloaded(string) {}

// Open works only in Windows.
func Open(string, bool) error { return errors.New("files open only in the Windows app") }
