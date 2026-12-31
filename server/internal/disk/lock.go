// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package disk

import (
	"errors"
	"os"
)

// ErrLocked means that another program holds the lock.
var ErrLocked = errors.New("another program holds the lock")

// Lock makes a file, if it is not there yet, and holds a lock on it until the result is closed or the program
// ends, however it ends. The file stays. It returns ErrLocked if someone else holds the lock, and
// errors.ErrUnsupported where the disk or the system knows no locks.
func Lock(file string) (*os.File, error) {
	f, err := os.OpenFile(file, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lock(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}
