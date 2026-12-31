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

// WriteFile replaces a file as a whole: after a power cut the old or the new content is there, and nothing in
// between.
func WriteFile(name string, content []byte, mode fs.FileMode) error {
	dir := filepath.Dir(name)
	tmp, err := os.CreateTemp(dir, ".new-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(content)
	if err = errors.Join(err, tmp.Chmod(mode), tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), name); err != nil {
		return err
	}
	return SyncDir(dir)
}

// Nearest returns a folder, or the first one above it that is there.
func Nearest(dir string) string {
	for {
		if _, err := os.Stat(dir); err == nil || filepath.Dir(dir) == dir {
			return dir
		}
		dir = filepath.Dir(dir)
	}
}

// Begins returns the folder where the disk begins that a file or folder is on, or would be on if it were made now:
// the drive, or the place where the disk is mounted. It is "" if that cannot be found out, also because there is no
// such drive.
func Begins(name string) string {
	full, err := filepath.Abs(name)
	if err != nil {
		return ""
	}
	return begins(Nearest(full))
}

// Within reports whether a folder is the same as another or lies in it.
func Within(folder, other string) bool {
	rel, err := filepath.Rel(other, folder) // on Windows it does not distinguish between A and a
	return err == nil && filepath.IsLocal(rel)
}
