// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package blob stores files on disk, encrypted, named by the SHA-256 of their plain content.
package blob

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/disk"
)

// ErrTooLarge means the content is over the limit the caller gave.
var ErrTooLarge = errors.New("file is too large")

// ErrNotFound means there is no such file.
var ErrNotFound = errors.New("file not found")

// ErrDamaged means a stored file that cannot be read or holds something other than its name says.
var ErrDamaged = errors.New("stored file is damaged")

// Store keeps files under one folder.
type Store struct {
	// Now is the clock that files get their time from. DeleteUnused measures their age with it.
	Now func() time.Time
	// Room gives an error when the disk is too full for more. Put asks it now and then; nil means always.
	Room func() error

	dir    string
	keys   *crypto.Keys
	mu     sync.Mutex                  // held while a file gets or loses its place
	rename func(from, to string) error // os.Rename, except in tests
}

// Open prepares the folder.
func Open(dir string, keys *crypto.Keys) (*Store, error) {
	s := &Store{Now: time.Now, dir: dir, keys: keys, rename: os.Rename}
	if err := disk.MkdirAll(s.Incoming()); err != nil {
		return nil, err
	}
	// What Put was writing when the server was killed. Another running process may still be busy with
	// newer ones, and files with other names are not ours.
	left, err := os.ReadDir(s.Incoming())
	if err != nil {
		return nil, err
	}
	for _, f := range left {
		if st, err := f.Info(); err == nil && strings.HasPrefix(f.Name(), "put-") && time.Since(st.ModTime()) > 24*time.Hour {
			_ = os.Remove(filepath.Join(s.Incoming(), f.Name()))
		}
	}
	return s, nil
}

// Look returns a store for reading a folder that is left as it is, also if it is not there.
func Look(dir string, keys *crypto.Keys) *Store {
	return &Store{Now: time.Now, dir: dir, keys: keys, rename: os.Rename}
}

// Put stores everything in r, at most limit bytes, and returns its hash and size. It returns only
// after the content is safely on disk. Storing the same content again replaces the copy that is
// there, which may have been damaged, and makes the file new again for DeleteUnused.
func (s *Store) Put(ctx context.Context, r io.Reader, limit int64) (sha string, size int64, err error) {
	if err := s.room(); err != nil {
		return "", 0, err
	}
	tmp, err := os.CreateTemp(filepath.Join(s.dir, "incoming"), "put-*")
	if err != nil {
		return "", 0, err
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}()
	w, err := s.keys.StorageWriter(tmp)
	if err != nil {
		return "", 0, err
	}
	h := sha256.New()
	size, err = io.Copy(io.MultiWriter(w, h), io.LimitReader(&roomReader{room: s.room, r: ctxReader{ctx, r}}, limit+1))
	if err != nil {
		return "", 0, err
	}
	if size > limit {
		return "", 0, ErrTooLarge
	}
	// Closed before it is renamed: Windows does not rename an open file.
	if err := errors.Join(w.Close(), tmp.Sync(), tmp.Close()); err != nil {
		return "", 0, err
	}
	now := s.Now()
	if err := os.Chtimes(tmp.Name(), now, now); err != nil {
		return "", 0, err
	}
	sha = hex.EncodeToString(h.Sum(nil))
	if err := s.keep(tmp.Name(), sha); err != nil {
		return "", 0, err
	}
	return sha, size, nil
}

// Take gives this store a file of another one, which must have the same keys. Where the disk can do that, both
// then share it, and it takes no more room. Files never change, so neither sees anything of the other.
func (s *Store) Take(from *Store, sha string) error {
	if !ValidHash(sha) {
		return ErrNotFound
	}
	to := s.path(sha)
	if err := disk.MkdirAll(filepath.Dir(to)); err != nil {
		return err
	}
	err := os.Link(from.path(sha), to)
	if err == nil || errors.Is(err, fs.ErrExist) {
		return disk.SyncDir(filepath.Dir(to))
	}
	err = s.copy(from.path(sha), sha)
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNotFound
	}
	return err
}

func (s *Store) copy(from, sha string) error {
	f, err := os.Open(from)
	if err != nil {
		return err
	}
	defer f.Close()
	tmp, err := os.CreateTemp(s.Incoming(), "put-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, f)
	if err := errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	return s.keep(tmp.Name(), sha)
}

// TakeOver moves every file of another store, which must have the same keys, to its place in this one. A copy that is
// here already may be damaged, so it is replaced.
func (s *Store) TakeOver(from *Store) error {
	dir := ""
	err := filepath.WalkDir(from.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !ValidHash(d.Name()) {
			return err
		}
		to := s.path(d.Name())
		if now := filepath.Dir(to); now != dir { // they come folder by folder
			if dir != "" {
				err = disk.SyncDir(dir)
			}
			if err = errors.Join(err, disk.MkdirAll(now)); err != nil {
				return err
			}
			dir = now
		}
		if s.rename(path, to) == nil {
			return nil
		}
		// Somebody may have moved this folder to a larger disk and left a link to it.
		return errors.Join(disk.MkdirAll(s.Incoming()), s.copy(path, d.Name()))
	})
	if err != nil || dir == "" {
		return err
	}
	return disk.SyncDir(dir)
}

func (s *Store) room() error {
	if s.Room == nil {
		return nil
	}
	return s.Room()
}

// keep moves a finished file to its place.
func (s *Store) keep(tmp, sha string) error {
	path := s.path(sha)
	if err := disk.MkdirAll(filepath.Dir(path)); err != nil {
		return err
	}
	s.mu.Lock()
	err := s.rename(tmp, path)
	there := false
	if err != nil {
		// Windows does not replace a file that someone is reading. That copy will do if it is whole.
		now := s.Now()
		there = os.Chtimes(path, now, now) == nil
	}
	s.mu.Unlock()
	if err != nil && (!there || s.Check(sha) != nil) {
		return err
	}
	return disk.SyncDir(filepath.Dir(path))
}

// File is an open stored file. It can be read from any position.
type File struct {
	*io.SectionReader
	f    *os.File
	sha  string
	sum  hash.Hash // of everything read since the first byte; nil after a jump
	done int64
}

// Read reads on. Once everything from the first byte to the last has been read, it is compared with
// the file's name. If they differ, the last piece is held back and the error is ErrDamaged, so a
// download breaks off instead of ending well.
func (f *File) Read(p []byte) (int, error) {
	n, err := f.SectionReader.Read(p)
	if err != nil && err != io.EOF { //nolint:errorlint // SectionReader returns it as it is
		return n, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	if f.sum == nil {
		return n, err
	}
	f.sum.Write(p[:n])
	if f.done += int64(n); f.done == f.Size() {
		same := hex.EncodeToString(f.sum.Sum(nil)) == f.sha
		f.sum = nil
		if !same {
			return 0, fmt.Errorf("%w: %s holds something else", ErrDamaged, f.sha)
		}
	}
	return n, err
}

// Seek moves to another position.
func (f *File) Seek(offset int64, whence int) (int64, error) {
	at, err := f.SectionReader.Seek(offset, whence)
	f.sum, f.done = nil, 0
	if err == nil && at == 0 {
		f.sum = sha256.New()
	}
	return at, err
}

// Close closes the file.
func (f *File) Close() error { return f.f.Close() }

// Open opens a stored file by hash.
func (s *Store) Open(sha string) (*File, error) {
	if !ValidHash(sha) {
		return nil, ErrNotFound
	}
	f, err := os.Open(s.path(sha))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	r, size, err := s.keys.StorageReader(f, st.Size())
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("%w: %s: %w", ErrDamaged, sha, err)
	}
	return &File{SectionReader: io.NewSectionReader(r, 0, size), f: f, sha: sha, sum: sha256.New()}, nil
}

// Read returns a whole stored file. Use it for small files only.
func (s *Store) Read(sha string) ([]byte, error) {
	f, err := s.Open(sha)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// Check reads a whole stored file and returns ErrDamaged if it is not what its name says.
func (s *Store) Check(sha string) error {
	f, err := s.Open(sha)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(io.Discard, f)
	return err
}

// Has reports whether the file exists.
func (s *Store) Has(sha string) bool {
	if !ValidHash(sha) {
		return false
	}
	_, err := os.Stat(s.path(sha))
	return err == nil
}

// DeleteUnused removes a stored file, unless it was stored less than olderThan ago, and reports
// whether it is gone. First make sure that nothing refers to the file. The age protects a file that
// arrived again since then and whose record is still on its way into the database: a day is enough. On Windows one
// that somebody reads, such as a backup, stays too.
func (s *Store) DeleteUnused(sha string, olderThan time.Duration) (gone bool, err error) {
	if !ValidHash(sha) {
		return false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := os.Stat(s.path(sha))
	if err == nil {
		if s.Now().Sub(st.ModTime()) < olderThan {
			return false, nil
		}
		err = os.Remove(s.path(sha))
	}
	if disk.IsInUse(err) {
		return false, nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	return true, nil
}

// Incoming returns the folder for partly received files.
func (s *Store) Incoming() string { return filepath.Join(s.dir, "incoming") }

func (s *Store) path(sha string) string { return filepath.Join(s.dir, sha[:2], sha[2:4], sha) }

var hashText = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ValidHash reports whether s is a SHA-256 in lower-case hex.
func ValidHash(s string) bool { return hashText.MatchString(s) }

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// roomReader asks for room each time this much was read. Others write at the same time.
const roomEvery = 16 << 20

type roomReader struct {
	room func() error
	r    io.Reader
	n    int
}

func (c *roomReader) Read(p []byte) (int, error) {
	if c.n >= roomEvery {
		if err := c.room(); err != nil {
			return 0, err
		}
		c.n = 0
	}
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}
