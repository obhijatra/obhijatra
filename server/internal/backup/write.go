// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package backup

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/disk"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Source is what a backup is made of. The database may be one that this version of the program has not
// brought up to date yet.
type Source struct {
	DB    *store.DB
	Keys  *crypto.Keys
	Files *blob.Store
	// Certificates is the folder with those of the website, encrypted.
	Certificates string
	// Lock opens the backup besides the key file. Nil means that only the key file does.
	Lock *Lock
	// Progress is told how many bytes of files are in the backup so far. It may be nil.
	Progress func(files int64)
	// Log hears why a stored file cannot be read. It may be nil.
	Log *slog.Logger
}

// partSize is how much of the rows of a table one file in the backup holds, before it is compressed.
const partSize = 4 << 20

// write makes a backup. info says when, why and of which server.
func write(ctx context.Context, dst io.Writer, src Source, info Info) (Contents, error) {
	info.Format = Format
	recipients := []string{src.Keys.Backup().Recipient()}
	if src.Lock != nil {
		info.Lock, info.LockedSince, info.Fingerprint = src.Lock.Kind, src.Lock.Since, src.Lock.Fingerprint()
		recipients = append(recipients, src.Lock.Recipient)
	}
	made := time.UnixMilli(info.MadeAt)
	z := zip.NewWriter(dst)
	add := func(name string) (io.Writer, error) {
		// What is encrypted cannot be made smaller.
		return z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: made})
	}
	put := func(name string, b []byte) error {
		w, err := add(name)
		if err == nil {
			_, err = w.Write(b)
		}
		return err
	}
	plain, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return Contents{}, err
	}
	if err := errors.Join(put(readMeName, []byte(readMe)), put(infoName, append(plain, '\n'))); err != nil {
		return Contents{}, err
	}
	if src.Lock != nil {
		// The key file opens everything on the server, so it is encrypted once more by itself: only the code
		// or the organisation's key gives it back.
		keys, err := crypto.Seal(src.Keys.File(), src.Lock.Recipient)
		if err != nil {
			return Contents{}, err
		}
		if src.Lock.Secret != nil {
			if err := put(codeName, src.Lock.Secret); err != nil {
				return Contents{}, err
			}
		}
		if err := put(keysName, keys); err != nil {
			return Contents{}, err
		}
	}
	data, err := add(dataName)
	if err != nil {
		return Contents{}, err
	}
	sealed, err := crypto.SealWriter(data, recipients...)
	if err != nil {
		return Contents{}, err
	}
	w := &writer{Source: src, ctx: ctx, tar: tar.NewWriter(sealed), made: made, contents: Contents{Rows: map[string]int64{}}}
	if err := w.all(info); err != nil {
		return Contents{}, err
	}
	return w.contents, errors.Join(w.tar.Close(), sealed.Close(), z.Close())
}

// writer writes data.tar.
type writer struct {
	Source
	ctx      context.Context
	tar      *tar.Writer
	made     time.Time
	contents Contents
	later    []string // files that the database knows and that could not be opened
}

func (w *writer) all(info Info) error {
	// Rows first, all as they are at one moment. Files after that: they never change, and one that is gone
	// by then belonged to something that was deleted since.
	err := w.DB.Read(w.ctx, func(t *store.Tx) error {
		a := about{Info: info, Database: t.Kind().String()}
		var err error
		if a.Steps, err = t.Steps(); err != nil {
			return err
		}
		if a.Tables, err = t.Tables(); err != nil {
			return err
		}
		if err := w.json(aboutName, a); err != nil {
			return err
		}
		for _, table := range a.Tables {
			if err := w.table(t, table); err != nil {
				return fmt.Errorf("table %s: %w", table.Name, err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := w.certificates(); err != nil {
		return err
	}
	if info.Files {
		if err := w.files(); err != nil {
			return err
		}
	}
	return w.json(endName, w.contents)
}

func (w *writer) put(name string, size int64) error {
	return w.tar.WriteHeader(&tar.Header{Name: name, Size: size, Mode: 0o600, ModTime: w.made, Format: tar.FormatPAX})
}

func (w *writer) bytes(name string, b []byte) error {
	if err := w.put(name, int64(len(b))); err != nil {
		return err
	}
	_, err := w.tar.Write(b)
	return err
}

func (w *writer) json(name string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return w.bytes(name, append(b, '\n'))
}

// table writes the rows of a table in parts, because a tar file has to know how long each file in it is.
func (w *writer) table(t *store.Tx, table store.Table) error {
	var packed bytes.Buffer
	zip, err := gzip.NewWriterLevel(&packed, gzip.BestSpeed)
	if err != nil {
		return err
	}
	size := &counter{w: zip}
	enc := json.NewEncoder(size)
	enc.SetEscapeHTML(false)
	part := 0
	flush := func() error {
		if size.n == 0 {
			return nil
		}
		if err := zip.Close(); err != nil {
			return err
		}
		part++
		err := w.bytes(fmt.Sprintf("%s%s/%06d.jsonl.gz", rowsPrefix, table.Name, part), packed.Bytes())
		packed.Reset()
		zip.Reset(&packed)
		size.n = 0
		return err
	}
	w.contents.Rows[table.Name] = 0
	err = t.Copy(table, func(row []any) error {
		if err := encodeRow(enc, row); err != nil {
			return err
		}
		w.contents.Rows[table.Name]++
		if size.n < partSize {
			return nil
		}
		return flush()
	})
	if err != nil {
		return err
	}
	return flush()
}

type counter struct {
	w io.Writer
	n int64
}

func (c *counter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// certificates copies the website's certificates as they are, encrypted with the key file. A server that
// is put back then does not have to ask for new ones.
func (w *writer) certificates() error {
	list, err := os.ReadDir(w.Certificates)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, f := range list {
		if !f.Type().IsRegular() || !certificateName(f.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(w.Certificates, f.Name()))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err := w.bytes(certPrefix+f.Name(), b); err != nil {
			return err
		}
	}
	return nil
}

// files copies every file that the database knows now.
func (w *writer) files() error {
	const portion = 500
	for after := ""; ; {
		var list []string
		err := w.DB.Read(w.ctx, func(t *store.Tx) (err error) {
			list, err = t.BlobsAfter(after, portion)
			return err
		})
		if err != nil {
			return err
		}
		if len(list) == 0 {
			return w.again()
		}
		after = list[len(list)-1]
		for _, sha := range list {
			if err := w.file(sha, false); err != nil {
				return err
			}
		}
	}
}

// again looks once more at the files that could not be opened. When the server removes one that nothing needs any more,
// the file goes a moment before the record does, and while it goes Windows lets nobody open it.
func (w *writer) again() error {
	for _, wait := range []time.Duration{0, 100 * time.Millisecond, 400 * time.Millisecond, 1500 * time.Millisecond} {
		if len(w.later) == 0 {
			return nil
		}
		select {
		case <-w.ctx.Done():
			return w.ctx.Err()
		case <-time.After(wait):
		}
		var known []string
		for some := range slices.Chunk(w.later, 500) {
			err := w.DB.Read(w.ctx, func(t *store.Tx) error {
				k, err := t.KnownBlobs(some)
				known = append(known, k...)
				return err
			})
			if err != nil {
				return err
			}
		}
		w.later = known
	}
	for _, sha := range w.later {
		if err := w.file(sha, true); err != nil {
			return err
		}
	}
	return nil
}

// file copies one file. last says that there is no other time for one that cannot be opened now.
func (w *writer) file(sha string, last bool) error {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	f, err := w.Files.Open(sha)
	switch {
	case disk.IsTooManyOpen(err):
		return err
	case err != nil && !last && !errors.Is(err, blob.ErrDamaged):
		w.later = append(w.later, sha)
		return nil
	case errors.Is(err, blob.ErrNotFound):
		w.contents.Missing++
		w.contents.name(sha)
		return nil
	case err != nil:
		// Whatever is wrong with it, a backup without this one is better than none, above all when a disk begins
		// to fail.
		w.damaged(sha, err)
		return nil
	}
	defer f.Close()
	if err := w.put(filePrefix+sha, f.Size()); err != nil {
		return err
	}
	from := &reading{Reader: f}
	n, err := io.Copy(writerOnly{w.tar}, from)
	if from.err != nil {
		// The length has been promised already. The reader sees that this is not the file.
		w.damaged(sha, from.err)
		_, err = io.CopyN(w.tar, zeros{}, f.Size()-n)
	}
	if err != nil {
		return fmt.Errorf("file %s: %w", sha, err)
	}
	w.contents.Files++
	w.contents.FileBytes += f.Size()
	if w.Progress != nil {
		w.Progress(w.contents.FileBytes)
	}
	return nil
}

func (w *writer) damaged(sha string, err error) {
	w.contents.Damaged++
	w.contents.name(sha)
	if w.Log != nil {
		w.Log.Error("a stored file cannot be read", "file", sha, "error", err)
	}
}

// reading remembers whether it was the reader that failed, and not the writer.
type reading struct {
	io.Reader
	err error
}

func (r *reading) Read(b []byte) (int, error) {
	n, err := r.Reader.Read(b)
	if err != nil && !errors.Is(err, io.EOF) {
		r.err = err
	}
	return n, err
}

// writerOnly keeps io.Copy from the tar writer's ReadFrom, which reports an error of the reader as its own.
type writerOnly struct{ io.Writer }

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}
