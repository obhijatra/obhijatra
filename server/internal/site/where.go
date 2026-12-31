// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"

	"github.com/jackc/pgx/v5/pgconn"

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

// Used says whether a server runs with this data now, whatever it answers, or a command that lets no other work beside
// it. It leaves nothing behind.
func (c Config) Used() bool {
	name := filepath.Join(c.Data, lockFile)
	if _, err := os.Stat(name); err != nil {
		return false
	}
	l, err := disk.Lock(name)
	if err == nil {
		_ = l.Close()
	}
	return errors.Is(err, disk.ErrLocked)
}

// How far a backup is that is being put back.
const (
	// RestoreMoving means that the data folder may be half old and half new.
	RestoreMoving = "moving"
	// RestoreAfter means that the data is in its place, and that osp.AfterRestore has to run before it is used.
	RestoreAfter = "after"
)

// NoteRestore keeps a note about a restore in the data folder until it has ended, which nil says. Its field
// "step" is one of those above. Open refuses the folder as long as the note is there.
func (c Config) NoteRestore(note any) error {
	file := filepath.Join(c.Data, brokenOff)
	if note == nil {
		return errors.Join(os.Remove(file), disk.SyncDir(c.Data))
	}
	b, err := json.MarshalIndent(note, "", "  ")
	if err != nil {
		return err
	}
	return disk.WriteFile(file, append(b, '\n'), 0o600)
}

// Restore reads that note. There is none if step is empty. It may be nil if only the step matters.
func (c Config) Restore(note any) (step string, err error) {
	b, err := os.ReadFile(filepath.Join(c.Data, brokenOff))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var is struct {
		Step string `json:"step"`
	}
	err = json.Unmarshal(b, &is)
	if err == nil && note != nil {
		err = json.Unmarshal(b, note)
	}
	if err != nil {
		return RestoreMoving, fmt.Errorf("the note %s cannot be read: %w", full(filepath.Join(c.Data, brokenOff)), err)
	}
	return is.Step, nil
}

// restored returns an error if a restore has not ended.
func (c Config) restored() error {
	var into struct {
		Database string `json:"database"`
	}
	step, err := c.Restore(&into)
	here := ""
	if c.DatabaseURL != "" {
		here = c.Where()
	}
	switch {
	case step == "":
		return err
	case err == nil && step == RestoreAfter && into.Database != here:
		if into.Database == "" {
			return fmt.Errorf("a backup was put back in %s, into the built-in database. Leave out --database (OBHIJATRA_DATABASE)", full(c.Data))
		}
		return fmt.Errorf("a backup was put back in %s, and its rows are in the database %s. Name that one with --database, written like this, now and whenever the server starts", full(c.Data), into.Database)
	case step == RestoreAfter && c.AfterRestore:
		return nil
	case step == RestoreAfter:
		return fmt.Errorf("a backup was put back in %s, and the last step is missing, which phones and people need. Run: obhijatra after-restore", full(c.Data))
	}
	return fmt.Errorf("a backup was being put back in %s, and that broke off half-way. Run obhijatra restore again with the same backup, or go back to what was there before with: obhijatra restore --undo", full(c.Data))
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
		if u, err := url.Parse(c.DatabaseURL); err == nil && u.Host != "" && len(u.Path) > 1 && !u.Query().Has("host") && !u.Query().Has("dbname") {
			return u.Scheme + "://" + u.Host + u.Path
		}
		// There are more ways to write it, and also the environment may say where it is.
		p, err := pgconn.ParseConfig(c.DatabaseURL)
		if err != nil {
			return "the database named by --database"
		}
		u := url.URL{Scheme: "postgres", Path: "/" + cmp.Or(p.Database, p.User)} // PostgreSQL takes the user's name too
		if network, at := pgconn.NetworkAddress(p.Host, p.Port); network == "unix" {
			u.RawQuery = "host=" + p.Host + "&port=" + strconv.Itoa(int(p.Port))
		} else {
			u.Host = at
		}
		return u.String()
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
	// While a backup is being put back, what is missing is only somewhere else.
	if err := c.restored(); err != nil {
		return err
	}
	switch {
	case c.DatabaseURL == "" && missing(c.file()):
		return fmt.Errorf("there is no Obhijatra data in %s; use the same --data, --keys and --database as for serve", c.Where())
	case missing(c.KeyFile):
		return fmt.Errorf("there is no key file %s; use the same --data, --keys and --database as for serve", full(c.KeyFile))
	}
	return nil
}
