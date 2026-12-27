// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package backup

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/disk"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Report is what was found while a backup was tested or put back.
type Report struct {
	Contents
	// Name is the server's name.
	Name string
	// Lost counts files that the database speaks of and that are not there, also not on this server.
	Lost int64
	// AuditBroken says what is wrong with the audit log. It was like this before the backup was made.
	AuditBroken string
	// Kept is the folder with what was there before, or "".
	Kept string
	// KeptKeys is the key file that was there before, or "".
	KeptKeys string
	// NewKeys says that the key file was put back too.
	NewKeys bool
}

// load makes a database from a backup, in the state of the version that made it.
func (b *File) load(ctx context.Context, c store.Config, into target) (*store.DB, Report, error) {
	var r Report
	_, _, a, err := b.begin()
	if err != nil {
		return nil, r, err
	}
	db, err := store.Fresh(ctx, c, a.Steps, func(t *store.Tx) error {
		into.table = t.Fill
		if r.Contents, err = b.all(ctx, into); err != nil {
			return err
		}
		return b.proof(t, &r)
	})
	return db, r, err
}

// proof checks that the rows are those of the server that the backup names, and that the key file belongs to
// them.
func (b *File) proof(t *store.Tx, r *Report) error {
	var is string
	var s site.Settings
	if err := errors.Join(t.Setting("site.id", &is), t.Setting("site.settings", &s)); err != nil {
		return err
	}
	if is != b.Info.Site {
		return fmt.Errorf("%w: it holds the data of another server than it says", ErrDamaged)
	}
	r.Name = s.Name
	if b.keys != nil {
		if err := site.OpensKeys(t, b.keys); err != nil {
			return err
		}
	}
	_, err := audit.Verify(t)
	if errors.Is(err, audit.ErrBroken) {
		r.AuditBroken = err.Error()
		return nil
	}
	return err
}

// workPrefix begins the names of folders that are only there while a backup is tested or put back.
const workPrefix = "restoring-"

// work makes a folder for that and removes those of earlier times. The caller holds a lock that keeps others
// from doing the same.
func work(in string) (dir string, clear func(), err error) {
	old, err := filepath.Glob(filepath.Join(in, workPrefix+"*"))
	if err != nil {
		return "", nil, err
	}
	for _, d := range old {
		if err := os.RemoveAll(d); err != nil {
			return "", nil, err
		}
	}
	dir = filepath.Join(in, workPrefix+id.Code(8))
	return dir, func() { _ = os.RemoveAll(dir) }, disk.MkdirAll(dir)
}

// Try puts the backup back in a new folder inside dir, brings it up to date and removes it again. Files are
// read and compared, and not written.
func (b *File) Try(ctx context.Context, dir string, log *slog.Logger) (Report, error) {
	tmp, clear, err := work(dir)
	if err != nil {
		return Report{}, err
	}
	defer clear()
	db, r, err := b.scratch(ctx, tmp, log)
	if err != nil {
		return r, err
	}
	return r, errors.Join(db.Migrate(ctx), db.Close())
}

// scratch loads the rows into a database that will not be kept.
func (b *File) scratch(ctx context.Context, dir string, log *slog.Logger) (*store.DB, Report, error) {
	key := make([]byte, 64)
	if _, err := rand.Read(key); err != nil {
		return nil, Report{}, err
	}
	return b.load(ctx, store.Config{Path: filepath.Join(dir, site.DatabaseFile), Key: key, Scratch: true, Log: log}, target{})
}

// ErrThere means that a server's data is already where the backup should go.
var ErrThere = errors.New("there is already a server's data here")

// Restore puts the backup back as the data of the server that c describes. With replace it first moves away
// what is there; nothing is deleted. The caller must hold c.Lock and have unlocked the backup, and call
// osp.AfterRestore afterwards.
func (b *File) Restore(ctx context.Context, c site.Config, replace bool) (r Report, err error) {
	if b.keys == nil {
		return r, ErrLocked
	}
	log := cmp.Or(c.Log, slog.Default())
	there, used, err := present(c.Data)
	if err != nil {
		return r, err
	}
	sameKeys, otherKeys := false, false
	switch old, err := crypto.LoadKeys(c.KeyFile); {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil && !errors.Is(err, crypto.ErrKeyFile):
		return r, err
	default:
		sameKeys = err == nil && bytes.Equal(old.File(), b.keys.File())
		otherKeys = !sameKeys
	}
	if (used || otherKeys) && !replace {
		return r, ErrThere
	}
	tmp, clear, err := work(c.Data)
	if err != nil {
		return r, err
	}
	defer clear()

	files, err := blob.Open(filepath.Join(tmp, site.FilesFolder), b.keys)
	if err != nil {
		return r, err
	}
	certs := filepath.Join(tmp, site.CertsFolder)
	if err := disk.MkdirAll(certs); err != nil {
		return r, err
	}
	db, r, err := b.load(ctx, store.Config{URL: c.DatabaseURL, Connections: c.DatabaseConnections, Path: filepath.Join(tmp, site.DatabaseFile), Key: b.keys.Database(), Scratch: true, Log: log}, target{
		certificate: func(name string, from io.Reader) error { return writeFile(filepath.Join(certs, name), from) },
		file: func(sha string, size int64, from io.Reader) error {
			_, _, err := files.Put(ctx, from, size)
			return err
		},
	})
	if err != nil {
		return r, err
	}
	err = db.Migrate(ctx)
	if err == nil {
		r.Lost, err = b.lost(ctx, db, files, c, sameKeys)
	}
	if err = errors.Join(err, db.Close()); err != nil {
		return r, err
	}
	if c.DatabaseURL == "" {
		if err := syncFile(filepath.Join(tmp, site.DatabaseFile)); err != nil {
			return r, err
		}
	}
	return r, b.swap(c, &r, tmp, there, used, sameKeys, otherKeys)
}

// swap moves away what was there and puts the new data in its place.
func (b *File) swap(c site.Config, r *Report, tmp string, there []string, used, sameKeys, otherKeys bool) error {
	if err := errors.Join(disk.SyncDir(tmp), c.Unfinished(true)); err != nil {
		return err
	}
	if used {
		r.Kept = free(filepath.Join(c.Data, "before-restore"))
		if err := disk.MkdirAll(r.Kept); err != nil {
			return err
		}
	}
	for _, name := range there {
		was := filepath.Join(c.Data, name)
		err := error(nil)
		if used {
			err = os.Rename(was, filepath.Join(r.Kept, name))
		} else {
			err = os.RemoveAll(was) // only empty folders
		}
		if err != nil {
			return err
		}
	}
	for _, name := range parts {
		err := os.Rename(filepath.Join(tmp, name), filepath.Join(c.Data, name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if otherKeys {
		r.KeptKeys = free(c.KeyFile + ".before-restore")
		if err := os.Rename(c.KeyFile, r.KeptKeys); err != nil {
			return err
		}
	}
	if !sameKeys {
		r.NewKeys = true
		if err := b.keys.Save(c.KeyFile); err != nil {
			return fmt.Errorf("key file: %w", err)
		}
	}
	if r.Kept != "" {
		if err := disk.SyncDir(r.Kept); err != nil {
			return err
		}
	}
	return c.Unfinished(false)
}

// free adds the time to a name, so that nothing with that name is there.
func free(name string) string {
	name += "-" + time.Now().Format("2006-01-02-150405")
	for n := 1; ; n++ {
		full := name
		if n > 1 {
			full = fmt.Sprintf("%s-%d", name, n)
		}
		if _, err := os.Lstat(full); err != nil {
			return full
		}
	}
}

// parts are the files and folders in the data folder that make up a server's data.
var parts = []string{site.FilesFolder, site.CertsFolder, site.DatabaseFile + "-wal", site.DatabaseFile + "-shm", site.DatabaseFile}

// present returns those that are there, and whether there is anything but empty folders.
func present(data string) (there []string, used bool, err error) {
	for _, name := range parts {
		some, err := holdsFiles(filepath.Join(data, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		there, used = append(there, name), used || some
	}
	return there, used, nil
}

func holdsFiles(dir string) (bool, error) {
	some := false
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			some = true
			return fs.SkipAll
		}
		return nil
	})
	return some, err
}

// lost counts the files that the database speaks of and that are not among files. Those that the backup
// does not have are taken from this server's present data, if it is the same server.
func (b *File) lost(ctx context.Context, db *store.DB, files *blob.Store, c site.Config, same bool) (n int64, err error) {
	var old *blob.Store
	if same {
		if old, err = blob.Open(filepath.Join(c.Data, site.FilesFolder), b.keys); err != nil {
			return 0, err
		}
	}
	for after := ""; ; {
		var list []string
		err := db.Read(ctx, func(t *store.Tx) (err error) {
			list, err = t.BlobsAfter(after, 1000)
			return err
		})
		if err != nil || len(list) == 0 {
			return n, err
		}
		after = list[len(list)-1]
		for _, sha := range list {
			if files.Has(sha) {
				continue
			}
			err := blob.ErrNotFound
			if old != nil {
				err = files.Take(old, sha)
			}
			if errors.Is(err, blob.ErrNotFound) {
				n++
				err = nil
			}
			if err != nil {
				return n, err
			}
		}
	}
}

func writeFile(name string, from io.Reader) error {
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, from)
	return errors.Join(err, f.Sync(), f.Close())
}

func syncFile(name string) error {
	f, err := os.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

// Summary says in one line how much is in a backup.
func (c Contents) Summary() string {
	say := []string{count(c.Rows["accounts"], "person", "people"), count(c.Rows["projects"], "project", "projects"),
		count(c.Rows["submissions"], "record", "records"), count(c.Files, "file", "files")}
	return strings.Join(say, ", ") + " (" + Bytes(c.FileBytes) + ")"
}

func count(n int64, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// Bytes writes a size for people.
func Bytes(n int64) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d bytes", n)
	case n < 1_000_000:
		return fmt.Sprintf("%d kB", n/1000)
	case n < 1_000_000_000:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%.1f GB", float64(n)/1e9)
}
