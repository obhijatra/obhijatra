// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package blob

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
)

var errOpen = errors.New("the file is open")

// likeWindows renames as Windows does: not while this program has either of the two files open. It
// works on Linux only, where a program can see what it has open.
func likeWindows(t *testing.T) func(from, to string) error {
	if _, err := os.Stat("/proc/self/fd"); err != nil {
		t.Skip("needs /proc")
	}
	return func(from, to string) error {
		fds, err := os.ReadDir("/proc/self/fd")
		if err != nil {
			return err
		}
		for _, fd := range fds {
			if at, _ := os.Readlink("/proc/self/fd/" + fd.Name()); at == from || at == to {
				return errOpen
			}
		}
		return os.Rename(from, to)
	}
}

// A folder can lead to another disk, and there a file cannot be moved.
func TestTakingOverFromAnotherDisk(t *testing.T) {
	keys, err := crypto.NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	from, err := Open(t.TempDir(), keys)
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, text := range []string{"one photo", "another photo"} {
		sha, _, err := from.Put(t.Context(), strings.NewReader(text), 100)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, sha)
	}
	to := Look(t.TempDir(), keys)
	to.rename = func(a, b string) error {
		if strings.HasPrefix(a, from.dir) {
			return errors.New("invalid cross-device link")
		}
		return os.Rename(a, b)
	}
	if err := to.TakeOver(from); err != nil {
		t.Fatal(err)
	}
	for _, sha := range all {
		if err := to.Check(sha); err != nil {
			t.Error(sha, err)
		}
	}
	if left, err := os.ReadDir(to.Incoming()); err != nil || len(left) != 0 {
		t.Error("left behind:", left, err)
	}
}

func TestPutOnWindows(t *testing.T) {
	keys, err := crypto.NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(t.TempDir(), keys)
	if err != nil {
		t.Fatal(err)
	}
	s.rename = likeWindows(t)
	put := func() (string, error) {
		sha, _, err := s.Put(context.Background(), strings.NewReader("a photo"), 100)
		return sha, err
	}
	sha, err := put()
	if err != nil {
		t.Fatal("a file cannot be stored on Windows:", err)
	}
	path := s.path(sha)
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}

	// Someone is looking at the photo while it arrives again. The good copy there is enough.
	reader, err := s.Open(sha)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := put(); err != nil {
		t.Error("a file that is being read cannot be stored again:", err)
	}
	if gone, err := s.DeleteUnused(sha, 24*time.Hour); err != nil || gone {
		t.Error("the file that just arrived again was deleted", err)
	}
	// If the copy there is damaged, it is not.
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)-1] ^= 1
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := put(); !errors.Is(err, errOpen) {
		t.Error("a damaged copy counted as stored:", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := put(); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Read(sha); err != nil || string(got) != "a photo" {
		t.Fatalf("%q %v", got, err)
	}
	if left, err := filepath.Glob(filepath.Join(s.Incoming(), "*")); err != nil || len(left) != 0 {
		t.Fatal("temporary files left", left, err)
	}
}
