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
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
)

// ErrTooLarge means the content is over the limit the caller gave.
var ErrTooLarge = errors.New("file is too large")

// ErrNotFound means there is no such file.
var ErrNotFound = errors.New("file not found")

// Store keeps files under one folder.
type Store struct {
	dir  string
	keys *crypto.Keys
}

// Open prepares the folder.
func Open(dir string, keys *crypto.Keys) (*Store, error) {
	for _, d := range []string{dir, filepath.Join(dir, "incoming")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	return &Store{dir: dir, keys: keys}, nil
}

// Put stores everything in r, at most limit bytes, and returns its hash and size. It returns only
// after the content is safely on disk. Storing the same content twice keeps one copy.
func (s *Store) Put(ctx context.Context, r io.Reader, limit int64) (sha string, size int64, err error) {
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
	size, err = io.Copy(io.MultiWriter(w, h), io.LimitReader(ctxReader{ctx, r}, limit+1))
	if err != nil {
		return "", 0, err
	}
	if size > limit {
		return "", 0, ErrTooLarge
	}
	if err := errors.Join(w.Close(), tmp.Sync()); err != nil {
		return "", 0, err
	}
	sha = hex.EncodeToString(h.Sum(nil))
	path := s.path(sha)
	if _, err := os.Stat(path); err == nil {
		return sha, size, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", 0, err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return "", 0, err
	}
	return sha, size, syncDir(filepath.Dir(path))
}

// File is an open stored file. It can be read from any position.
type File struct {
	*io.SectionReader
	f *os.File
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
		return nil, fmt.Errorf("stored file %s: %w", sha, err)
	}
	return &File{io.NewSectionReader(r, 0, size), f}, nil
}

// Read returns a whole stored file. Use it for small files only.
func (s *Store) Read(sha string) ([]byte, error) {
	f, err := s.Open(sha)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// Has reports whether the file exists.
func (s *Store) Has(sha string) bool {
	if !ValidHash(sha) {
		return false
	}
	_, err := os.Stat(s.path(sha))
	return err == nil
}

// Delete removes a stored file. A missing file is not an error.
func (s *Store) Delete(sha string) error {
	if !ValidHash(sha) {
		return nil
	}
	if err := os.Remove(s.path(sha)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Incoming returns the folder for partly received files.
func (s *Store) Incoming() string { return filepath.Join(s.dir, "incoming") }

func (s *Store) path(sha string) string { return filepath.Join(s.dir, sha[:2], sha[2:4], sha) }

var hashText = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ValidHash reports whether s is a SHA-256 in lower-case hex.
func ValidHash(s string) bool { return hashText.MatchString(s) }

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	// Windows cannot sync a folder; the rename there is already durable.
	if err := d.Sync(); err != nil && !errors.Is(err, errors.ErrUnsupported) && !errors.Is(err, fs.ErrPermission) {
		return err
	}
	return nil
}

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
