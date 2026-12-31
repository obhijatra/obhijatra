// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package blob_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
)

func TestFiles(t *testing.T) {
	keys, err := crypto.NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	s, err := blob.Open(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	content := bytes.Repeat([]byte("0123456789"), 30_000)
	sha, n, err := s.Put(ctx, bytes.NewReader(content), 1<<20)
	if err != nil || n != int64(len(content)) || sha != crypto.Hex(content) {
		t.Fatal(sha, n, err)
	}
	if again, _, err := s.Put(ctx, bytes.NewReader(content), 1<<20); err != nil || again != sha {
		t.Fatal(again, err)
	}
	f, err := s.Open(sha)
	if err != nil {
		t.Fatal(err)
	}
	part := make([]byte, 10)
	if _, err := f.ReadAt(part, 150_000); err != nil || string(part) != "0123456789" {
		t.Fatalf("%q %v", part, err)
	}
	if got, err := io.ReadAll(f); err != nil || !bytes.Equal(got, content) {
		t.Fatal("content differs", err)
	}
	_ = f.Close()

	if _, _, err := s.Put(ctx, bytes.NewReader(content), 100); !errors.Is(err, blob.ErrTooLarge) {
		t.Fatal(err)
	}
	if _, err := s.Open("../../etc/passwd"); !errors.Is(err, blob.ErrNotFound) {
		t.Fatal(err)
	}
	left, _ := os.ReadDir(s.Incoming())
	if len(left) != 0 {
		t.Fatalf("%d temporary files left", len(left))
	}

	path := filepath.Join(dir, sha[:2], sha[2:4], sha)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("0123456789")) {
		t.Fatal("stored file is readable")
	}
	raw[len(raw)-20] ^= 1
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read(sha); err == nil {
		t.Fatal("a damaged file was read without an error")
	}
	for range 2 {
		if gone, err := s.DeleteUnused(sha, 0); err != nil || !gone || s.Has(sha) {
			t.Fatal(gone, err)
		}
	}
}

func newStore(t *testing.T) (*blob.Store, string) {
	t.Helper()
	keys, err := crypto.NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	s, err := blob.Open(dir, keys)
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

func put(t *testing.T, s *blob.Store, content string) string {
	t.Helper()
	sha, _, err := s.Put(context.Background(), strings.NewReader(content), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	return sha
}

func at(dir, sha string) string { return filepath.Join(dir, sha[:2], sha[2:4], sha) }

func TestPutRepairsADamagedCopy(t *testing.T) {
	s, dir := newStore(t)
	content := strings.Repeat("a photo ", 30_000)
	sha := put(t, s, content)
	if err := os.Truncate(at(dir, sha), 100_000); err != nil {
		t.Fatal(err)
	}
	if err := s.Check(sha); !errors.Is(err, blob.ErrDamaged) {
		t.Fatal("damage was not noticed:", err)
	}
	put(t, s, content)
	if got, err := s.Read(sha); err != nil || string(got) != content {
		t.Fatal("the copy that was just stored cannot be read:", err)
	}
	if err := s.Check(sha); err != nil {
		t.Fatal(err)
	}
}

func TestSwappedFilesAreNoticed(t *testing.T) {
	s, dir := newStore(t)
	x, y := put(t, s, strings.Repeat("photo X", 20_000)), put(t, s, strings.Repeat("photo Y", 20_000))
	if err := errors.Join(os.Rename(at(dir, x), at(dir, x)+".tmp"), os.Rename(at(dir, y), at(dir, x)), os.Rename(at(dir, x)+".tmp", at(dir, y))); err != nil {
		t.Fatal(err)
	}
	if b, err := s.Read(x); !errors.Is(err, blob.ErrDamaged) || b != nil {
		t.Errorf("Read returned %d bytes of another file: %v", len(b), err)
	}
	if err := s.Check(x); !errors.Is(err, blob.ErrDamaged) {
		t.Error("Check:", err)
	}
	// A browser must see that the download failed, not a complete photo of another house.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, err := s.Open(r.URL.Path[1:])
		if err != nil {
			t.Error(err)
			return
		}
		defer f.Close()
		http.ServeContent(w, r, "photo", time.Time{}, f)
	}))
	defer srv.Close()
	get := func(sha, part string) ([]byte, error) {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/"+sha, nil)
		if part != "" {
			req.Header.Set("Range", part)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		return io.ReadAll(res.Body)
	}
	if b, err := get(x, ""); err == nil {
		t.Errorf("the browser got a complete file of %d bytes that is not the one it asked for", len(b))
	}
	z := put(t, s, strings.Repeat("photo Z", 20_000))
	if b, err := get(z, ""); err != nil || len(b) != 140_000 {
		t.Error("a good file:", len(b), err)
	}
	if b, err := get(z, "bytes=7-13"); err != nil || string(b) != "photo Z" {
		t.Errorf("part of a good file: %q %v", b, err)
	}
	if b, err := s.Read(put(t, s, "")); err != nil || len(b) != 0 {
		t.Error("an empty file:", err)
	}
}

func TestReadingInAnyOrder(t *testing.T) {
	s, _ := newStore(t)
	content := strings.Repeat("0123456789", 20_000)
	f, err := s.Open(put(t, s, content))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, from := range []int64{0, 5, 199_990, 0} {
		if _, err := f.Seek(from, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		got := make([]byte, 5)
		if _, err := io.ReadFull(f, got); err != nil || string(got) != content[from:from+5] {
			t.Fatalf("at %d: %q %v", from, got, err)
		}
		if rest, err := io.ReadAll(f); err != nil || string(rest) != content[from+5:] {
			t.Fatalf("from %d: %d bytes, %v", from, len(rest), err)
		}
	}
}

// On Windows a file stays while somebody reads it, for example a backup. Elsewhere the reader keeps what it has open.
func TestDeleteUnusedWhileSomebodyReads(t *testing.T) {
	keys, err := crypto.NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	s, err := blob.Open(t.TempDir(), keys)
	if err != nil {
		t.Fatal(err)
	}
	sha, _, err := s.Put(t.Context(), strings.NewReader("a photo"), 100)
	if err != nil {
		t.Fatal(err)
	}
	f, err := s.Open(sha)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if gone, err := s.DeleteUnused(sha, 0); err != nil || gone == (runtime.GOOS == "windows") {
		t.Error(gone, err)
	}
	if b, err := io.ReadAll(f); err != nil || string(b) != "a photo" {
		t.Errorf("%q %v", b, err)
	}
	_ = f.Close()
	if gone, err := s.DeleteUnused(sha, 0); err != nil || !gone {
		t.Error(gone, err)
	}
}

func TestDeleteUnusedKeepsWhatJustArrived(t *testing.T) {
	s, dir := newStore(t)
	sha := put(t, s, "logo")
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(at(dir, sha), old, old); err != nil {
		t.Fatal(err)
	}
	// The clean-up found that nothing uses the logo. Now a record arrives with the same logo.
	put(t, s, "logo")
	if gone, err := s.DeleteUnused(sha, 24*time.Hour); err != nil || gone || !s.Has(sha) {
		t.Fatal("a file that was just stored is gone:", err)
	}
	if err := os.Chtimes(at(dir, sha), old, old); err != nil {
		t.Fatal(err)
	}
	if gone, err := s.DeleteUnused(sha, 24*time.Hour); err != nil || !gone || s.Has(sha) {
		t.Fatal("an old file stays:", err)
	}
	if gone, err := s.DeleteUnused("../../keys.json", 0); err != nil || gone {
		t.Fatal(gone, err)
	}
}

func TestLeftOverUploadsAreRemoved(t *testing.T) {
	s, dir := newStore(t)
	old := time.Now().Add(-25 * time.Hour)
	for name, when := range map[string]time.Time{"put-123": old, "put-456": time.Now(), "package-7": old} {
		p := filepath.Join(s.Incoming(), name)
		if err := errors.Join(os.WriteFile(p, []byte("x"), 0o600), os.Chtimes(p, when, when)); err != nil {
			t.Fatal(err)
		}
	}
	keys, err := crypto.NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := blob.Open(dir, keys); err != nil {
		t.Fatal(err)
	}
	left, err := filepath.Glob(filepath.Join(s.Incoming(), "*"))
	if err != nil || len(left) != 2 || filepath.Base(left[0]) != "package-7" || filepath.Base(left[1]) != "put-456" {
		t.Fatal(left, err)
	}
}

// The disk can become full while a large file is being written. What was written then goes again.
func TestPutStopsWhenTheDiskGetsFull(t *testing.T) {
	s, dir := newStore(t)
	full, asked := errors.New("full"), 0
	s.Room = func() error {
		if asked++; asked > 2 {
			return full
		}
		return nil
	}
	content := bytes.Repeat([]byte("0123456789abcdef"), 40<<20/16)
	if _, _, err := s.Put(t.Context(), bytes.NewReader(content), 100<<20); !errors.Is(err, full) || asked != 3 {
		t.Fatal(asked, err)
	}
	if left, err := os.ReadDir(s.Incoming()); err != nil || len(left) != 0 || s.Has(crypto.Hex(content)) {
		t.Fatal(dir, left, err)
	}
}
