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
	"slices"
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
	// Lost counts files that the database needs and that are not there, also not in the folders Looked,
	// where this server's files were.
	Lost   int64
	Looked []string
	// Took counts those that the backup does not have and that were found there.
	Took int64
	// Lock is what opens the backups that this server makes from now on, or nil.
	Lock *Lock
	// AuditBroken says what is wrong with the audit log. It was like this before the backup was made.
	AuditBroken string
	// Kept is the folder with what was there before, or "".
	Kept string
	// Stays says that the photos and other files from before stay where they are, for the database that they belong to.
	Stays bool
	// KeptKeys is the key file that was there before, or "".
	KeptKeys string
	// Unread are files with certificates that were there before, that the backup does not have, and that could not be
	// read.
	Unread []string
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
		// Rows of a table that the backup does not name would be missed by nobody.
		if made, err := t.Tables(); err != nil || !slices.EqualFunc(made, a.Tables, func(x, y store.Table) bool {
			return x.Name == y.Name && slices.Equal(x.Columns, y.Columns)
		}) {
			return errors.Join(err, fmt.Errorf("%w: its tables are not those of the version that made it", ErrDamaged))
		}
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
	p, err := ReadPlan(t)
	if err != nil {
		return err
	}
	r.Lock = p.Lock
	if b.keys != nil {
		if err := site.OpensKeys(t, b.keys); err != nil {
			return err
		}
	}
	_, err = audit.Verify(t)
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
	for _, d := range named(in, workPrefix, "") {
		if err := os.RemoveAll(filepath.Join(in, d)); err != nil {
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
// what is there; nothing is deleted. A PostgreSQL database from before stays whole, so its files stay in their place
// too, and those of the backup join them: whoever uses that database again finds all that the server did not remove
// in the meantime because nothing in the new database needs it. After an error
// everything is as it was, unless ErrHalfWay says otherwise. The caller must hold c.Lock and have unlocked the
// backup. Until it has called osp.AfterRestore and then Restored, the data cannot be used, and Undo brings back
// what was there.
func (b *File) Restore(ctx context.Context, c site.Config, replace bool) (r Report, err error) {
	if b.keys == nil {
		return r, ErrLocked
	}
	log := cmp.Or(c.Log, slog.Default())
	if err := disk.MkdirAll(c.Data); err != nil {
		return r, err
	}
	l, err := lockBackups(c.Data)
	if err != nil {
		return r, err
	}
	defer l.Close()
	if _, err := undo(c); err != nil {
		return r, err
	}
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
	defer func() {
		if !errors.Is(err, ErrHalfWay) {
			clear()
		}
	}()

	files, err := blob.Open(filepath.Join(tmp, site.FilesFolder), b.keys)
	if err != nil {
		return r, err
	}
	certs := filepath.Join(tmp, site.CertsFolder)
	if err := disk.MkdirAll(certs); err != nil {
		return r, err
	}
	at := filepath.Join(c.Data, site.FilesFolder)
	stays := c.DatabaseURL != "" && sameKeys && slices.Contains(there, site.FilesFolder)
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
		err = b.lost(ctx, db, files, c, stays, &r)
	}
	if err == nil && sameKeys {
		r.Unread, err = takeCertificates(filepath.Join(c.Data, site.CertsFolder), certs)
	}
	if err = errors.Join(err, db.Close()); err != nil {
		return r, err
	}
	if c.DatabaseURL == "" {
		if err := syncFile(filepath.Join(tmp, site.DatabaseFile)); err != nil {
			return r, err
		}
	}
	if r.Stays = stays; stays {
		// A file has the same name and content wherever it is, so this changes nothing for anybody.
		if err := blob.Look(at, b.keys).TakeOver(files); err != nil {
			return r, err
		}
		if err := os.RemoveAll(filepath.Join(tmp, site.FilesFolder)); err != nil {
			return r, err
		}
		there = slices.DeleteFunc(there, func(name string) bool { return name == site.FilesFolder })
		used = anyFiles(c.Data, there)
	}
	return r, b.swap(c, &r, tmp, there, used, sameKeys, otherKeys)
}

// journal is the note about a restore. With it Undo can bring back what was there before, wherever it broke off.
type journal struct {
	Step string `json:"step"`
	// ByInstaller is as in site.Config.
	ByInstaller bool `json:"by_installer,omitempty"`
	// Version is the one that puts it back. An older one may not be able to do the rest.
	Version string `json:"version"`
	// Database is where the rows went, as site.Config.Where names it, or "" for the built-in one.
	Database string `json:"database,omitempty"`
	// Kept and KeptKeys are as in Report.
	Kept     string `json:"kept,omitempty"`
	KeptKeys string `json:"kept_keys,omitempty"`
	Moves    []move `json:"moves"` // in their order
}

type move struct {
	From string `json:"from"`
	To   string `json:"to"`
	// Old says that this was there before, and must not get lost.
	Old bool `json:"old,omitempty"`
}

// Tests let these fail.
var (
	rename   = os.Rename
	note     = site.Config.NoteRestore
	saveKeys = (*crypto.Keys).Save
	readFile = os.ReadFile // of a certificate
)

// swap moves away what was there and puts the new data in its place.
func (b *File) swap(c site.Config, r *Report, tmp string, there []string, used, sameKeys, otherKeys bool) (err error) {
	j := journal{Step: site.RestoreMoving, ByInstaller: c.ByInstaller, Version: site.Version}
	if c.DatabaseURL != "" {
		j.Database = c.Where()
	}
	add := func(from, to string, old bool) {
		from, err1 := filepath.Abs(from)
		to, err2 := filepath.Abs(to)
		err = errors.Join(err, err1, err2)
		j.Moves = append(j.Moves, move{from, to, old})
	}
	away := filepath.Join(tmp, "empty")
	if used {
		j.Kept = free(filepath.Join(c.Data, keptPrefix))
		away = j.Kept
	}
	for _, name := range there {
		add(filepath.Join(c.Data, name), filepath.Join(away, name), used)
	}
	for _, name := range parts {
		switch _, err := os.Lstat(filepath.Join(tmp, name)); {
		case err == nil:
			add(filepath.Join(tmp, name), filepath.Join(c.Data, name), false)
		case !errors.Is(err, fs.ErrNotExist) || name == site.FilesFolder && !r.Stays || name == site.DatabaseFile && c.DatabaseURL == "":
			return err
		}
	}
	newKeys := ""
	if otherKeys {
		j.KeptKeys = free(c.KeyFile + ".before-restore")
		add(c.KeyFile, j.KeptKeys, true)
	}
	if !sameKeys {
		newKeys = free(c.KeyFile + ".restored")
		add(newKeys, c.KeyFile, false)
	}
	if err := errors.Join(err, disk.SyncDir(tmp)); err != nil {
		return err
	}
	// From the note on, everything that will be moved is there: only so can undo tell what was moved.
	if newKeys != "" {
		if err := saveKeys(b.keys, newKeys); err != nil {
			return fmt.Errorf("key file: %w", err)
		}
	}
	// The note may be there although this returns an error, for example when the disk is failing.
	err = note(c, j)
	if err == nil {
		err = j.move(c)
	}
	if err != nil {
		if _, err2 := undo(c); err2 != nil {
			return fmt.Errorf("%w. Before that: %w", err2, err)
		}
		if newKeys != "" {
			_ = os.Remove(newKeys)
		}
		return err
	}
	r.Kept, r.KeptKeys, r.NewKeys = j.Kept, j.KeptKeys, !sameKeys
	return nil
}

func (j journal) move(c site.Config) error {
	for _, m := range j.Moves {
		if err := errors.Join(disk.MkdirAll(filepath.Dir(m.To)), rename(m.From, m.To)); err != nil {
			return err
		}
	}
	if err := j.sync(); err != nil {
		return err
	}
	j.Step = site.RestoreAfter
	return note(c, j)
}

// sync makes sure that the moves outlast a power cut.
func (j journal) sync() error {
	done := map[string]bool{}
	for _, m := range j.Moves {
		for _, dir := range []string{filepath.Dir(m.From), filepath.Dir(m.To)} {
			if !done[dir] {
				done[dir] = true
				if err := disk.SyncDir(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return err
				}
			}
		}
	}
	return nil
}

// ErrHalfWay means that the data folder is half old and half new, and that this could not be changed.
var ErrHalfWay = errors.New("the data folder is half old and half new")

// Undo brings back what was there before a backup was put back, if Restored has not been called since. There is
// nothing to undo if it returns false. The caller must hold c.Lock.
func Undo(c site.Config) (bool, error) {
	l, err := lockBackups(c.Data)
	if err != nil {
		return false, err
	}
	defer l.Close()
	return undo(c)
}

func undo(c site.Config) (bool, error) {
	var j journal
	if step, err := c.Restore(&j); step == "" || err != nil {
		return false, err
	}
	fail := func(err error) (bool, error) {
		return false, fmt.Errorf("%w, and it cannot be put right: %w. When the reason is gone, run: obhijatra restore --undo", ErrHalfWay, err)
	}
	moved := false
	for _, m := range slices.Backward(j.Moves) {
		_, from := os.Lstat(m.From)
		_, to := os.Lstat(m.To)
		switch {
		case from == nil: // it never came to this one, or it is back already
		case to == nil && !m.Old && j.stays(m.To): // this is the old one
		case to == nil:
			moved = true
			// The new database may have been opened since. What it left beside itself would destroy the old one.
			if !m.Old && filepath.Base(m.To) == site.DatabaseFile {
				if err := removeBeside(m.To); err != nil {
					return fail(err)
				}
			}
			if err := errors.Join(disk.MkdirAll(filepath.Dir(m.From)), rename(m.To, m.From)); err != nil {
				return fail(err)
			}
		case m.Old:
			return fail(fmt.Errorf("%s is not there any more", m.To))
		}
	}
	if moved {
		if err := j.sync(); err != nil {
			return fail(err)
		}
	}
	if err := c.NoteRestore(nil); err != nil {
		return fail(err)
	}
	// Only now: while the note is there, what is in these places tells how far everything is.
	for _, m := range j.Moves {
		if !m.Old {
			_ = os.RemoveAll(m.From)
		}
	}
	if j.Kept != "" {
		_ = os.Remove(j.Kept) // it is empty
	}
	return true, nil
}

// stays says that an old part is still in this place, or in it again.
func (j journal) stays(place string) bool {
	return slices.ContainsFunc(j.Moves, func(m move) bool {
		if !m.Old || m.From != place {
			return false
		}
		_, err := os.Lstat(m.To)
		return errors.Is(err, fs.ErrNotExist)
	})
}

// removeBeside removes what SQLite keeps beside a database while it is open, or after a power cut.
func removeBeside(database string) error {
	for _, end := range []string{"-wal", "-shm", "-journal"} {
		if err := os.Remove(database + end); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Restored ends a restore, after osp.AfterRestore. There is no way back with Undo from then on.
func Restored(c site.Config) error {
	if step, err := c.Restore(nil); step != site.RestoreAfter || err != nil {
		return err
	}
	return c.NoteRestore(nil)
}

// keptPrefix begins the names of folders with what was there before a backup was put back.
const keptPrefix = "before-restore"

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
var parts = []string{site.FilesFolder, site.CertsFolder, site.DatabaseFile + "-wal", site.DatabaseFile + "-shm", site.DatabaseFile + "-journal", site.DatabaseFile}

// present returns those that are there, and whether there is anything but empty folders.
func present(data string) (there []string, used bool, err error) {
	for _, name := range parts {
		_, err := os.Lstat(filepath.Join(data, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		there = append(there, name)
	}
	return there, anyFiles(data, there), nil
}

// anyFiles counts a folder that cannot be read as one that holds something. As a whole it can often still be moved
// aside.
func anyFiles(data string, names []string) bool {
	return slices.ContainsFunc(names, func(name string) bool {
		return filepath.WalkDir(filepath.Join(data, name), func(_ string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				err = fs.ErrExist
			}
			return err
		}) != nil
	})
}

// lost counts the files that the database needs and that are not among files. Those that the backup does not
// have are taken from where this server has them now, or had them before a backup was put back. If those that it has
// now stay there, that is enough.
func (b *File) lost(ctx context.Context, db *store.DB, files *blob.Store, c site.Config, stay bool, r *Report) error {
	folders := named(c.Data, keptPrefix, "")
	slices.Sort(folders)
	folders = append(folders, "") // the newest first, and before it the present one
	var old []*blob.Store
	for _, f := range slices.Backward(folders) {
		dir := filepath.Join(c.Data, f, site.FilesFolder)
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			old = append(old, blob.Look(dir, b.keys))
			r.Looked = append(r.Looked, dir)
		}
	}
	find := func(sha string) error {
		for n, o := range old {
			// One of another server, or a damaged one, does not open. The disk with the old data may be failing.
			f, err := o.Open(sha)
			if err != nil {
				continue
			}
			r.Took++
			if err := f.Close(); err != nil || stay && n == 0 {
				return err
			}
			return files.Take(o, sha)
		}
		return db.Write(ctx, func(t *store.Tx) error {
			// The backup was made while the server removed files that nothing needed any more.
			if free, err := t.ReleaseBlob(sha, b.Info.MadeAt); err != nil {
				return err
			} else if free {
				return t.ForgetBlob(sha)
			}
			r.Lost++
			return nil
		})
	}
	for after := ""; ; {
		var list []string
		err := db.Read(ctx, func(t *store.Tx) (err error) {
			list, err = t.BlobsAfter(after, 1000)
			return err
		})
		if err != nil || len(list) == 0 {
			return err
		}
		after = list[len(list)-1]
		for _, sha := range list {
			if files.Has(sha) {
				continue
			}
			if err := find(sha); err != nil {
				return err
			}
		}
	}
}

// takeCertificates adds the certificates of now that the backup does not know. Without the one of an office, for
// example, every phone and computer there would have to get a new one. It returns those that cannot be read: the disk
// with them may be failing, and just then the backup has to go back.
func takeCertificates(from, to string) (unread []string, err error) {
	all, err := os.ReadDir(from)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		unread = append(unread, from)
	}
	for _, f := range all {
		if !f.Type().IsRegular() || !certificateName(f.Name()) {
			continue
		}
		if _, err := os.Lstat(filepath.Join(to, f.Name())); err == nil {
			continue // the backup knows that one
		}
		b, err := readFile(filepath.Join(from, f.Name()))
		if err != nil {
			unread = append(unread, filepath.Join(from, f.Name()))
			continue
		}
		if err := writeFile(filepath.Join(to, f.Name()), bytes.NewReader(b)); err != nil {
			return unread, err
		}
	}
	return unread, nil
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
