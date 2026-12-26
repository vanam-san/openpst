package drive

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	ioctlDeviceNumber  = 0x002D1080 // IOCTL_STORAGE_GET_DEVICE_NUMBER
	ioctlQueryProperty = 0x002D1400 // IOCTL_STORAGE_QUERY_PROPERTY
	seekPenalty        = 7          // StorageDeviceSeekPenaltyProperty
)

// Of describes the drive path is on.
func Of(path string) Info {
	if full, err := filepath.Abs(path); err == nil {
		path = full
	}
	volume := filepath.VolumeName(path)
	info := Info{ID: strings.ToUpper(volume), Name: strings.ToUpper(volume), Kind: Unknown}
	if len(volume) != 2 {
		info.Kind = Network
		if parts := strings.Split(strings.TrimLeft(volume, `\`), `\`); len(parts) > 0 {
			info.Name = parts[0]
		}
		return info
	}
	root, err := windows.UTF16PtrFromString(volume + `\`)
	if err != nil {
		return info
	}
	if windows.GetDriveType(root) == windows.DRIVE_REMOTE {
		info.Kind = Network
		return info
	}
	name, err := windows.UTF16PtrFromString(`\\.\` + volume)
	if err != nil {
		return info
	}
	// Asking for no access is enough for these questions, and needs no administrator rights.
	h, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return info
	}
	defer windows.CloseHandle(h)
	var n uint32
	var number struct{ kind, device, partition uint32 }
	if windows.DeviceIoControl(h, ioctlDeviceNumber, nil, 0, (*byte)(unsafe.Pointer(&number)), uint32(unsafe.Sizeof(number)), &n, nil) == nil {
		info.ID = fmt.Sprintf("disk %d.%d", number.kind, number.device)
	}
	query := struct {
		property, kind uint32
		extra          [4]byte
	}{property: seekPenalty}
	var answer struct {
		version, size uint32
		penalty       bool
		_             [3]byte
	}
	if windows.DeviceIoControl(h, ioctlQueryProperty, (*byte)(unsafe.Pointer(&query)), uint32(unsafe.Sizeof(query)),
		(*byte)(unsafe.Pointer(&answer)), uint32(unsafe.Sizeof(answer)), &n, nil) == nil && n >= 9 {
		if info.Kind = SSD; answer.penalty {
			info.Kind = Hard
		}
	}
	return info
}

// Free returns the space left for the user in dir.
func Free(dir string) uint64 {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return math.MaxUint64
	}
	var free uint64
	if windows.GetDiskFreeSpaceEx(p, &free, nil, nil) != nil {
		return math.MaxUint64
	}
	return free
}

// Busy reports whether err means another program has the file locked.
func Busy(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}
