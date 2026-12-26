// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package blob_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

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
	if err := errors.Join(s.Delete(sha), s.Delete(sha)); err != nil || s.Has(sha) {
		t.Fatal(err)
	}
}
