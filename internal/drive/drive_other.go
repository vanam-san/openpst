//go:build !windows

package drive

import (
	"math"
	"path/filepath"
	"syscall"
)

// Of describes the drive path is on. Only Windows reports the kind.
func Of(path string) Info {
	var s syscall.Stat_t
	if err := syscall.Stat(filepath.Dir(path), &s); err != nil {
		return Info{ID: "?", Kind: Unknown}
	}
	return Info{ID: string(rune(s.Dev)), Kind: Unknown}
}

// Free returns the space left for the user in dir.
func Free(dir string) uint64 {
	var s syscall.Statfs_t
	if err := syscall.Statfs(dir, &s); err != nil {
		return math.MaxUint64
	}
	return s.Bavail * uint64(s.Bsize)
}

// Busy reports whether err means another program has the file locked.
func Busy(error) bool { return false }
