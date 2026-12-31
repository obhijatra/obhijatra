// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package backup

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"maps"
	"os"
	"regexp"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// ErrNotBackup means a file that is no backup of Obhijatra, or only a part of one.
var ErrNotBackup = errors.New("this is not a complete Obhijatra backup")

// ErrDamaged means a backup that was changed or damaged after it was made.
var ErrDamaged = errors.New("this backup is damaged")

// ErrLocked means that none of the keys opens the backup.
var ErrLocked = errors.New("the backup does not open with this")

// File is an open backup.
type File struct {
	Info Info
	// Size is that of the file.
	Size int64

	f    *os.File
	zip  *zip.Reader
	key  *crypto.Sealer // opens the data
	keys *crypto.Keys   // the server's own, once they are known
}

// maxInfo is the most that the small files in a backup may hold.
const maxInfo = 1 << 20

// Open opens a backup and reads what is not encrypted.
func Open(name string) (*File, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	b, err := read(f)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return b, nil
}

func read(f *os.File) (*File, error) {
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	z, err := zip.NewReader(f, st.Size())
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotBackup, err)
	}
	for _, e := range z.File {
		if !e.Mode().IsRegular() {
			return nil, fmt.Errorf("%w: %s is no file", ErrNotBackup, e.Name)
		}
	}
	b := &File{Size: st.Size(), f: f, zip: z}
	r, err := b.part(infoName)
	if err != nil {
		return nil, ErrNotBackup
	}
	if err := readJSON(r, maxInfo, &b.Info); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotBackup, err)
	}
	if !b.Info.fits() {
		return nil, ErrNotBackup
	}
	if b.Info.Format != Format {
		if strings.HasPrefix(b.Info.Format, "obhijatra-backup/") {
			return nil, fmt.Errorf("this backup has the format %q, which only a newer version of Obhijatra can read", b.Info.Format)
		}
		return nil, ErrNotBackup
	}
	return b, nil
}

// Close closes the file.
func (b *File) Close() error { return b.f.Close() }

func (b *File) part(name string) (io.Reader, error) {
	for _, e := range b.zip.File {
		if e.Name == name && e.Method == zip.Store {
			return e.Open()
		}
	}
	return nil, fmt.Errorf("%w: %s is missing", ErrNotBackup, name)
}

// small reads one of the small parts to its end, where the ZIP file shows whether it is as it was written.
func (b *File) small(name string) ([]byte, error) {
	r, err := b.part(name)
	if err != nil {
		return nil, err
	}
	text, err := io.ReadAll(io.LimitReader(r, maxInfo+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrDamaged, name, err)
	}
	if len(text) > maxInfo {
		return nil, fmt.Errorf("%w: %s is too long", ErrDamaged, name)
	}
	return text, nil
}

// UnlockWithKeyFile opens the backup with the server's own keys.
func (b *File) UnlockWithKeyFile(k *crypto.Keys) error {
	if err := b.try(k.Backup()); err != nil {
		return err
	}
	b.keys = k
	return nil
}

// UnlockWithCode opens the backup with the code that was chosen when it was made.
func (b *File) UnlockWithCode(code string) error {
	if b.Info.Lock != "code" {
		return ErrLocked // it has no code
	}
	wrapped, err := b.small(codeName)
	if err != nil {
		return err
	}
	secret, err := crypto.OpenCode(id.NormaliseCode(code), wrapped)
	if errors.Is(err, crypto.ErrCode) {
		return ErrLocked
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	key, err := crypto.ParseSealer(string(secret))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	return b.UnlockWithKey(key)
}

// UnlockWithKey opens the backup with the organisation's own secret key.
func (b *File) UnlockWithKey(key *crypto.Sealer) error {
	if err := b.try(key); err != nil {
		return err
	}
	sealed, err := b.small(keysName)
	if err != nil {
		return err
	}
	r, err := crypto.Open(bytes.NewReader(sealed), key)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	file, err := io.ReadAll(io.LimitReader(r, maxInfo))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	if b.keys, err = crypto.ParseKeys(file); err != nil {
		return fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	return nil
}

func (b *File) try(key *crypto.Sealer) error {
	r, err := b.part(dataName)
	if err != nil {
		return err
	}
	switch _, err := crypto.Open(r, key); {
	case errors.Is(err, crypto.ErrSealed):
		return ErrLocked
	case err != nil:
		return fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	b.key = key
	return nil
}

// target takes what is in a backup. Each of its functions may be nil.
type target struct {
	// table begins a table and returns what takes its rows.
	table func(name string, columns []string) (add func(row []any) error, flush func() error, err error)
	// certificate gets a file of the website's certificates.
	certificate func(name string, r io.Reader) error
	// file gets a stored file. What it is given ends with an error if it is not the file that it should be.
	file func(sha string, size int64, r io.Reader) error
}

var certificateFile = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.+-]{0,250}$`)

func certificateName(name string) bool { return certificateFile.MatchString(name) }

// begin reads the start of the data.
func (b *File) begin() (r io.Reader, t *tar.Reader, a about, err error) {
	if r, err = b.part(dataName); err != nil {
		return nil, nil, a, err
	}
	if r, err = crypto.Open(r, b.key); err != nil {
		return nil, nil, a, err
	}
	t = tar.NewReader(r)
	h, err := t.Next()
	if err != nil || h.Name != aboutName {
		return nil, nil, a, fmt.Errorf("%w: it does not begin as it should: %w", ErrDamaged, err)
	}
	if err := readJSON(t, 16*maxInfo, &a); err != nil {
		return nil, nil, a, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	if a.Info != b.Info {
		return nil, nil, a, fmt.Errorf("%w: what is written on it is not what is in it", ErrDamaged)
	}
	return r, t, a, nil
}

// all reads the whole backup, checks everything that can be checked and gives it to into. The backup must
// have been unlocked.
func (b *File) all(ctx context.Context, into target) (c Contents, err error) {
	// What gives the key back is not needed for reading, so nothing else would show that it is damaged.
	for name, there := range map[string]bool{codeName: b.Info.Lock == "code", keysName: b.Info.Lock != ""} {
		if there {
			if _, err := b.small(name); err != nil {
				return c, err
			}
		}
	}
	r, t, a, err := b.begin()
	if err != nil {
		return c, err
	}
	counted := Contents{Rows: map[string]int64{}}
	bad := int64(0)
	for _, table := range a.Tables {
		counted.Rows[table.Name] = 0
	}
	rows := rowReader{into: into.table, tables: a.Tables, counted: counted.Rows}
	for {
		if err := ctx.Err(); err != nil {
			return c, err
		}
		h, err := t.Next()
		if err != nil {
			return c, fmt.Errorf("%w: it breaks off: %w", ErrDamaged, err)
		}
		if h.Typeflag != tar.TypeReg || h.Size > b.Size {
			return c, fmt.Errorf("%w: %q cannot be in it", ErrDamaged, h.Name)
		}
		if !strings.HasPrefix(h.Name, rowsPrefix) {
			if err := rows.goTo(""); err != nil {
				return c, err
			}
		}
		switch {
		case h.Name == endName:
			if err := readJSON(t, 16*maxInfo, &c); err != nil {
				return c, fmt.Errorf("%w: %w", ErrDamaged, err)
			}
			// To the last byte: only there age shows that nothing was cut off.
			if _, err := io.Copy(io.Discard, r); err != nil {
				return c, fmt.Errorf("%w: %w", ErrDamaged, err)
			}
			if !maps.Equal(c.Rows, counted.Rows) || c.Files != counted.Files || c.FileBytes != counted.FileBytes || bad > c.Damaged {
				return c, fmt.Errorf("%w: something in it is missing", ErrDamaged)
			}
			return c, nil
		case strings.HasPrefix(h.Name, rowsPrefix):
			name, _, _ := strings.Cut(strings.TrimPrefix(h.Name, rowsPrefix), "/")
			if err := rows.goTo(name); err != nil {
				return c, err
			}
			if err := rows.read(t); err != nil {
				return c, err
			}
		case strings.HasPrefix(h.Name, certPrefix):
			name := strings.TrimPrefix(h.Name, certPrefix)
			if !certificateName(name) {
				return c, fmt.Errorf("%w: %q", ErrDamaged, h.Name)
			}
			if into.certificate != nil {
				if err := into.certificate(name, t); err != nil {
					return c, err
				}
			}
		case strings.HasPrefix(h.Name, filePrefix):
			sha := strings.TrimPrefix(h.Name, filePrefix)
			if !blob.ValidHash(sha) {
				return c, fmt.Errorf("%w: %q", ErrDamaged, h.Name)
			}
			f := &checked{ctx: ctx, r: t, sha: sha, sum: sha256.New()}
			var err error
			if into.file != nil {
				err = into.file(sha, h.Size, f)
			}
			if err == nil {
				_, err = io.Copy(io.Discard, f)
			}
			if errors.Is(err, errOther) {
				// The server had it like this already, if that is what the end says.
				bad++
				_, err = io.Copy(io.Discard, t)
			}
			if err != nil {
				return c, err
			}
			counted.Files++
			counted.FileBytes += h.Size
		default:
			return c, fmt.Errorf("%w: it holds %q, which this version of Obhijatra does not know", ErrDamaged, h.Name)
		}
	}
}

// rowReader reads the rows of all tables, one table after the other.
type rowReader struct {
	into    func(name string, columns []string) (add func([]any) error, flush func() error, err error)
	tables  []store.Table // those still to come
	counted map[string]int64
	name    string // the one being read
	add     func([]any) error
	flush   func() error
}

// goTo ends the table that is being read and goes on to another one. Tables on the way have no rows. With an
// empty name it goes to the end.
func (r *rowReader) goTo(name string) (err error) {
	for r.name != name || name == "" {
		if r.flush != nil {
			if err := r.flush(); err != nil {
				return err
			}
		}
		r.name, r.add, r.flush = "", nil, nil
		if len(r.tables) == 0 {
			if name != "" {
				return fmt.Errorf("%w: the rows of %q are not where they should be", ErrDamaged, name)
			}
			return nil
		}
		next := r.tables[0]
		r.name, r.tables = next.Name, r.tables[1:]
		if r.into != nil {
			if r.add, r.flush, err = r.into(next.Name, next.Columns); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *rowReader) read(from io.Reader) error {
	z, err := gzip.NewReader(from)
	if err != nil {
		return fmt.Errorf("%w: table %s: %w", ErrDamaged, r.name, err)
	}
	d := json.NewDecoder(z)
	d.UseNumber()
	for {
		row, err := decodeRow(d)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: table %s: %w", ErrDamaged, r.name, err)
		}
		if r.add != nil {
			if err := r.add(row); err != nil {
				return err
			}
		}
		r.counted[r.name]++
	}
}

// errOther means a stored file that is not what its name says.
var errOther = errors.New("the file in the backup is another one")

// checked compares a file with its name while it is read, and ends with errOther if they differ.
type checked struct {
	ctx  context.Context
	r    io.Reader
	sha  string
	sum  hash.Hash
	over error
}

func (c *checked) Read(p []byte) (int, error) {
	if c.over != nil {
		return 0, c.over
	}
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := c.r.Read(p)
	c.sum.Write(p[:n])
	if errors.Is(err, io.EOF) {
		if err = io.EOF; hex.EncodeToString(c.sum.Sum(nil)) != c.sha {
			err = errOther
		}
		c.over = err
	} else if err != nil {
		err = fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	return n, err
}
