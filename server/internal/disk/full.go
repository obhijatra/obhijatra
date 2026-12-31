// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package disk

import (
	"errors"
	"runtime"
	"syscall"
)

// IsTooLarge reports whether an error means that a disk takes no file as large as this: with FAT32, as on many
// sticks, a file ends at 4 GB.
func IsTooLarge(err error) bool {
	if runtime.GOOS == "windows" {
		return errors.Is(err, syscall.Errno(223))
	}
	return errors.Is(err, syscall.EFBIG)
}

// IsTooManyOpen reports whether an error says nothing about a file, but that the computer has too many open.
func IsTooManyOpen(err error) bool {
	if runtime.GOOS == "windows" {
		return errors.Is(err, syscall.Errno(4))
	}
	return errors.Is(err, syscall.EMFILE) || errors.Is(err, syscall.ENFILE)
}

// IsInUse reports whether an error means that a file cannot be removed because somebody reads it, as on Windows.
func IsInUse(err error) bool {
	const sharingViolation = syscall.Errno(32)
	return runtime.GOOS == "windows" && errors.Is(err, sharingViolation)
}

// IsFull reports whether an error means that a disk has no room left.
func IsFull(err error) bool {
	if runtime.GOOS == "windows" {
		const diskFull, handleDiskFull = syscall.Errno(112), syscall.Errno(39)
		return errors.Is(err, diskFull) || errors.Is(err, handleDiskFull)
	}
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}
