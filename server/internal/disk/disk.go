// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package disk makes sure that new files and folders are still there after a power cut. Syncing a
// file saves its content; its name is saved only when the folder it is in is synced too.
package disk

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

var syncFile = (*os.File).Sync // tests watch it

// SyncDir saves the names in a folder.
func SyncDir(dir string) error {
	d, err := os.Open(dir)
	if errors.Is(err, fs.ErrPermission) {
		return nil // a folder this program may not read, such as one above the data folder
	}
	if err != nil {
		return err
	}
	defer d.Close()
	// Windows cannot sync a folder; the rename there is already durable.
	if err := syncFile(d); err != nil && !errors.Is(err, errors.ErrUnsupported) && !errors.Is(err, fs.ErrPermission) {
		return err
	}
	return nil
}

// MkdirAll makes a folder, and those above it that are missing, for this user only.
func MkdirAll(dir string) error {
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		return nil
	}
	parent := filepath.Dir(dir)
	if parent != dir {
		if err := MkdirAll(parent); err != nil {
			return err
		}
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return errors.Join(err, &fs.PathError{Op: "mkdir", Path: dir, Err: errors.New("there is a file with this name")})
	}
	return SyncDir(parent)
}
