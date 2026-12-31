// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build linux || darwin

package disk

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

func lock(f *os.File) error {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) //nolint:gosec // a file's number fits
		switch {
		case errors.Is(err, syscall.EINTR):
			continue
		case errors.Is(err, syscall.EWOULDBLOCK):
			return ErrLocked
		case errors.Is(err, syscall.ENOTSUP), errors.Is(err, syscall.ENOSYS), errors.Is(err, syscall.ENOLCK), errors.Is(err, syscall.EINVAL):
			return errors.ErrUnsupported // some network drives
		}
		return err
	}
}

func begins(at string) string {
	at, err := filepath.EvalSymlinks(at)
	if err != nil {
		return ""
	}
	for {
		same, known := Same(at, filepath.Dir(at))
		if !known {
			return ""
		}
		if !same || filepath.Dir(at) == at {
			return at
		}
		at = filepath.Dir(at)
	}
}

// Same reports whether two files or folders are on the same disk. known is false if that cannot be found
// out.
func Same(a, b string) (same, known bool) {
	var x, y syscall.Stat_t
	if syscall.Stat(a, &x) != nil || syscall.Stat(b, &y) != nil {
		return false, false
	}
	return x.Dev == y.Dev, true
}
