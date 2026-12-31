// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package disk

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	lockFileEx    = syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")
	volumePath    = syscall.NewLazyDLL("kernel32.dll").NewProc("GetVolumePathNameW")
	lockViolation = syscall.Errno(33)
)

func lock(f *os.File) error {
	const exclusive, atOnce = 2, 1
	var at syscall.Overlapped
	ok, _, err := lockFileEx.Call(f.Fd(), exclusive|atOnce, 0, 1, 0, uintptr(unsafe.Pointer(&at)))
	switch {
	case ok != 0:
		return nil
	case errors.Is(err, lockViolation), errors.Is(err, syscall.ERROR_IO_PENDING):
		return ErrLocked
	}
	return err
}

func begins(at string) string {
	v, ok := volume(at)
	if !ok {
		return ""
	}
	return v
}

// Same reports whether two files or folders are on the same disk. known is false if that cannot be found
// out.
func Same(a, b string) (same, known bool) {
	x, okX := volume(a)
	y, okY := volume(b)
	return okX && okY && strings.EqualFold(x, y), okX && okY
}

// volume returns where the drive with a file begins, such as C:\.
func volume(name string) (string, bool) {
	full, err := filepath.Abs(name)
	if err != nil {
		return "", false
	}
	if _, err := os.Stat(full); err != nil {
		return "", false // Windows would answer for a folder that is not there
	}
	p, err := syscall.UTF16PtrFromString(full)
	if err != nil {
		return "", false
	}
	out := make([]uint16, 1024)
	ok, _, _ := volumePath.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)))
	return syscall.UTF16ToString(out), ok != 0
}
