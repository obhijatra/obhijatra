// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// reopen opens a closed site again and returns the error and what was logged.
func reopen(t *testing.T, c site.Config) (*site.Site, string, error) {
	t.Helper()
	var log bytes.Buffer
	c.Log = slog.New(slog.NewTextHandler(&log, nil))
	s, err := site.Open(context.Background(), c)
	if err == nil {
		t.Cleanup(func() { _ = s.Close() })
	}
	return s, log.String(), err
}

func names(t *testing.T, dir string) string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return strings.Join(out, " ")
}

func TestMissingKeyFileIsNotReplaced(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		c := s.Config
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		good, err := os.ReadFile(c.KeyFile)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(c.KeyFile); err != nil {
			t.Fatal(err)
		}
		for range 2 { // the second start must say the same
			_, log, err := reopen(t, c)
			if err == nil {
				t.Fatal("opened without its key file")
			}
			if !strings.Contains(err.Error(), "is missing") || !strings.Contains(err.Error(), "Put the key file back") || !strings.Contains(err.Error(), c.KeyFile) {
				t.Errorf("the message does not say what to do: %v", err)
			}
			if strings.Contains(log, "new key file") {
				t.Errorf("the log speaks of a new key file: %s", log)
			}
			if left := names(t, filepath.Dir(c.KeyFile)); left != "data" {
				t.Fatalf("files left: %s", left)
			}
		}
		if err := os.WriteFile(c.KeyFile, good, 0o600); err != nil {
			t.Fatal(err)
		}
		again, log, err := reopen(t, c)
		if err != nil {
			t.Fatal(err)
		}
		if again.ID != s.ID || again.Signer().KID() != s.Signer().KID() || again.Recipients()[0] != s.Recipients()[0] {
			t.Fatal("the site changed its identity")
		}
		if strings.Contains(log, "new key file") {
			t.Errorf("the log speaks of a new key file: %s", log)
		}
	})
}

// Two new servers started at the same moment on one empty database: one gets it, and the other must
// not be left with a key file that opens nothing.
func TestTwoNewServersOnOneDatabase(t *testing.T) {
	url := testkit.Postgres(t)
	if url == "" {
		t.Skip("no PostgreSQL to test with")
	}
	type result struct {
		c    site.Config
		s    *site.Site
		errs error
	}
	results := make([]result, 3)
	var wg sync.WaitGroup
	for i := range results {
		dir := t.TempDir()
		r := &results[i]
		r.c = site.Config{Data: filepath.Join(dir, "data"), KeyFile: filepath.Join(dir, "keys.json"), DatabaseURL: url, Log: slog.New(slog.DiscardHandler)}
		wg.Go(func() { r.s, r.errs = site.Open(context.Background(), r.c) })
	}
	wg.Wait()
	open := 0
	for _, r := range results {
		_, err := os.Stat(r.c.KeyFile)
		if r.errs == nil {
			open++
			_ = r.s.Close()
			if err != nil {
				t.Error("an open server without a key file:", err)
			}
		} else if !strings.Contains(r.errs.Error(), "is missing") || !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%v, and its key file: %v", r.errs, err)
		}
	}
	if open != 1 {
		t.Errorf("%d servers opened", open)
	}
}

func TestKeyFileOfAnotherServer(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		c := s.Config
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		other, err := crypto.NewKeys()
		if err != nil {
			t.Fatal(err)
		}
		c.KeyFile = filepath.Join(t.TempDir(), "other.json")
		if err := other.Save(c.KeyFile); err != nil {
			t.Fatal(err)
		}
		_, _, err = reopen(t, c)
		if err == nil || !strings.Contains(err.Error(), "does not belong") || !strings.Contains(err.Error(), c.KeyFile) {
			t.Fatalf("got %v", err)
		}
		if _, err := crypto.LoadKeys(c.KeyFile); err != nil {
			t.Fatal("the key file the operator gave was touched:", err)
		}
	})
}

func TestIncompleteKeyFile(t *testing.T) {
	dir := t.TempDir()
	c := site.Config{Data: filepath.Join(dir, "data"), KeyFile: filepath.Join(dir, "keys.json")}
	if err := os.WriteFile(c.KeyFile, []byte(`{"format":"obhijatra-keys/1","ab`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := reopen(t, c)
	if err == nil || !strings.Contains(err.Error(), "never been used, delete") {
		t.Fatalf("a new operator is not told what to do: %v", err)
	}
	if err := os.Remove(c.KeyFile); err != nil {
		t.Fatal(err)
	}
	s, log, err := reopen(t, c)
	if err != nil || !strings.Contains(log, "made a new key file") {
		t.Fatal(err, log)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.KeyFile, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err = reopen(t, c)
	if err == nil || strings.Contains(err.Error(), "delete") || !strings.Contains(err.Error(), "Put your copy") {
		t.Fatalf("a server with data must not suggest deleting its key file: %v", err)
	}
}
