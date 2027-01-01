// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store_test

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestChangesAreCheckedInTheirTransaction(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		gone := errors.New("no longer allowed")
		var allowed error
		ctx := store.Checked(context.Background(), func(tx *store.Tx) error {
			if err := one(tx); err != nil {
				return err
			}
			return allowed
		})
		value := func() (n int64) {
			t.Helper()
			err := s.DB.Read(context.Background(), func(tx *store.Tx) error {
				err := tx.Row(`SELECT value FROM counters WHERE name = 'test'`, nil, &n)
				if errors.Is(err, store.ErrNotFound) {
					return nil
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			return n
		}
		if err := s.DB.Write(ctx, count); err != nil || value() != 1 {
			t.Fatal(err, value())
		}

		allowed = gone
		ran := false
		// Also under a context made from it, for work that goes on when the visitor leaves.
		for _, ctx := range []context.Context{ctx, context.WithoutCancel(ctx)} {
			if err := s.DB.Write(ctx, func(tx *store.Tx) error { ran = true; return count(tx) }); !errors.Is(err, gone) || ran || value() != 1 {
				t.Errorf("%v; ran: %v, value %d", err, ran, value())
			}
		}
		if err := s.DB.Read(ctx, func(tx *store.Tx) error { return tx.Check() }); !errors.Is(err, gone) {
			t.Error("Check says", err)
		}
		if err := s.DB.Read(ctx, one); err != nil {
			t.Error("reading does not check by itself:", err)
		}

		// One more check comes after the first, and neither lets a change through that the other refuses.
		changed := errors.New("changed")
		also := store.Also(ctx, func(*store.Tx) error { return changed })
		if err := s.DB.Write(also, count); !errors.Is(err, gone) || errors.Is(err, changed) {
			t.Error("the first check says", err)
		}
		allowed = nil
		if err := s.DB.Write(also, count); !errors.Is(err, changed) || value() != 1 {
			t.Error("the check after it says", err, value())
		}
		if err := s.DB.Write(store.Unchecked(ctx), count); err != nil || value() != 2 {
			t.Error("what the server does on its own account:", err, value())
		}
	})
}

// Each of these places leaves out the check of a person's rights. Adding one needs a reason, here and
// where it is.
var unchecked = map[string]int{
	"people/people.go":   1, // that somebody tried a password goes into the audit log in any case
	"people/links.go":    1, // that a message did not go, of which the audit log says that somebody has sent it
	"site/files.go":      2, // files on the disk are noted, and removed when nothing refers to them
	"entities/import.go": 1, // how far an import came that had to stop
	"data/join.go":       1, // an edit that waited for a record joins it, whoever has sent or accepted that
	"httpapi/attempt.go": 1, // the answer to what was saved already
}

func TestWhereNothingIsChecked(t *testing.T) {
	got := map[string]int{}
	root := os.DirFS("..")
	err := fs.WalkDir(root, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return err
		}
		b, err := fs.ReadFile(root, path)
		if n := strings.Count(string(b), "store.Unchecked("); n > 0 {
			got[path] = n
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(got, unchecked) {
		t.Errorf("store.Unchecked is used in %v, not in %v", got, unchecked)
	}
}

// TestWorkAfterAChange: what follows from a change runs once the change is saved, and only then.
func TestWorkAfterAChange(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		ctx, leave := context.WithCancel(context.Background())
		var values []int64
		note := func(ctx context.Context) {
			leave() // the visitor does not wait for it
			err := s.DB.Write(ctx, func(tx *store.Tx) error {
				n, err := tx.Next("test")
				values = append(values, n)
				return err
			})
			if err != nil {
				t.Error(err)
			}
		}
		err := s.DB.Write(ctx, func(tx *store.Tx) error {
			tx.After(note)
			tx.After(note)
			return count(tx)
		})
		if err != nil || len(values) != 2 || values[0] != 2 || values[1] != 3 {
			t.Error(err, values)
		}
		no := errors.New("no")
		if err := s.DB.Write(context.Background(), func(tx *store.Tx) error { tx.After(note); return no }); !errors.Is(err, no) || len(values) != 2 {
			t.Error("a change that was not saved:", err, values)
		}
	})
}
