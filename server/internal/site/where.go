// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"

	"github.com/obhijatra/obhijatra/server/internal/disk"
)

// What is in the data folder.
const (
	DatabaseFile = "obhijatra.db" // the built-in database
	FilesFolder  = "files"
	CertsFolder  = "certificates"
	lockFile     = "lock"
	brokenOff    = "restore-not-finished"
)

// file is the built-in database.
func (c Config) file() string { return filepath.Join(c.Data, DatabaseFile) }

// ErrRunning means that a server is running with this data.
var ErrRunning = errors.New("a server is running with this data; stop it first")

// Lock keeps others from running a server with the same data, or from putting back a backup under a running
// one, until the result is closed or the program ends. Where the disk knows no locks it does nothing but say
// so in the log.
func (c Config) Lock() (io.Closer, error) {
	if err := disk.MkdirAll(c.Data); err != nil {
		return nil, err
	}
	l, err := disk.Lock(filepath.Join(c.Data, lockFile))
	switch {
	case errors.Is(err, disk.ErrLocked):
		return nil, fmt.Errorf("%s: %w", full(c.Data), ErrRunning)
	case errors.Is(err, errors.ErrUnsupported):
		cmp.Or(c.Log, slog.Default()).Warn("this disk knows no locks, so nothing stops a second server with the same data", "data", full(c.Data))
		return io.NopCloser(nil), nil
	case err != nil:
		return nil, err
	}
	return l, nil
}

// Unfinished notes that the data folder is half old and half new, for as long as that is so. Open refuses
// such a folder.
func (c Config) Unfinished(so bool) error {
	file := filepath.Join(c.Data, brokenOff)
	if !so {
		return errors.Join(os.Remove(file), disk.SyncDir(c.Data))
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close(), disk.SyncDir(c.Data))
}

// BackupFolder is where the backups are.
func (c Config) BackupFolder() string {
	if c.Backups != "" {
		return full(c.Backups)
	}
	return filepath.Join(filepath.Dir(full(c.Data)), "obhijatra-backups")
}

func missing(file string) bool {
	_, err := os.Stat(file)
	return errors.Is(err, fs.ErrNotExist)
}

// Where names the data for a person at the keyboard: the full path of the folder, or the address of the
// database without the user and the password in it.
func (c Config) Where() string {
	if c.DatabaseURL != "" {
		if u, err := url.Parse(c.DatabaseURL); err == nil && u.Host != "" {
			return u.Scheme + "://" + u.Host + u.Path
		}
		return "the database named by --database"
	}
	return full(c.Data)
}

func full(path string) string {
	if p, err := filepath.Abs(path); err == nil {
		return p
	}
	return path
}

// InUse returns an error if there is no server here yet. Open would make a new, empty one, and a
// question about people would get a wrong answer from that.
func (c Config) InUse() error {
	switch {
	case c.DatabaseURL == "" && missing(c.file()):
		return fmt.Errorf("there is no Obhijatra data in %s; use the same --data, --keys and --database as for serve", c.Where())
	case missing(c.KeyFile):
		return fmt.Errorf("there is no key file %s; use the same --data, --keys and --database as for serve", full(c.KeyFile))
	}
	return nil
}
