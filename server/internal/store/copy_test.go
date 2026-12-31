// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// A backup holds the tables that Tables names. One that it forgot would be lost without anyone noticing.
func TestEveryTableIsCopied(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		q := `SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`
		if s.DB.Kind() == store.Postgres {
			q = `SELECT table_name FROM information_schema.tables WHERE table_schema = current_schema() ORDER BY table_name`
		}
		err := s.DB.Read(t.Context(), func(tx *store.Tx) error {
			var there, named []string
			err := tx.Rows(q, nil, func(scan func(...any) error) error {
				var name string
				err := scan(&name)
				there = append(there, name)
				return err
			})
			if err != nil {
				return err
			}
			tables, err := tx.Tables()
			if err != nil {
				return err
			}
			for _, table := range tables {
				named = append(named, table.Name)
			}
			slices.Sort(named)
			if there = slices.DeleteFunc(there, func(n string) bool { return n == "schema_migrations" }); !slices.Equal(there, named) {
				t.Errorf("there are:\n%q\nand named are:\n%q", there, named)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

// addTalk saves an entry of a live session with so many replies, and then votes for it. In PostgreSQL that
// puts the entry after its replies when all are read in their order on the disk.
func addTalk(tx *store.Tx, project string, replies int) error {
	json := tx.Kind().JSONParam()
	session, poll, entry := id.New(), id.New(), id.New()
	_, err := tx.Exec(`INSERT INTO live_sessions (id, project_id, name, place, language, theme, code, state, names, min_shown, opens_at, closes_at, links, blocked, keep_days, created_at)
		VALUES (?, ?, 'Meeting', '', 'en', '', '123456', 'open', 'off', 0, 0, 0, `+json+`, `+json+`, 90, 0)`, session, project, "[]", "[]")
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO live_interactions (id, session_id, kind, title, picture, content, state, shown, position, step, left_out)
		VALUES (?, ?, 'ideas', 'What would help?', '', `+json+`, 'live', 0, 0, `+json+`, `+json+`)`, poll, session, "{}", "{}", "[]")
	if err != nil {
		return err
	}
	add := `INSERT INTO live_items (id, interaction_id, parent_id, text, state, at) VALUES (?, ?, ?, 'A bridge', 'shown', 0)`
	if _, err := tx.Exec(add, entry, poll, nil); err != nil {
		return err
	}
	for range replies {
		if _, err := tx.Exec(add, id.New(), poll, entry); err != nil {
			return err
		}
	}
	for range 3 {
		if _, err := tx.Exec(`UPDATE live_items SET up = up + 1 WHERE id = ?`, entry); err != nil {
			return err
		}
	}
	return nil
}

// From each database into the same and into the other one.
func TestCopyingADatabase(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		water := testkit.Project(t, s, "Water “ও” পানি")
		testkit.Person(t, s, "Rina Das", "project-manager", water)
		err := s.DB.Write(t.Context(), func(tx *store.Tx) error {
			return errors.Join(addRecords(tx, water, slices.Repeat([]int64{5}, 700)...), addTalk(tx, water, 700))
		})
		if err != nil {
			t.Fatal(err)
		}
		was := testkit.Rows(t, s.DB)
		if len(was["submissions"]) != 700 || len(was["site_keys"]) != 2 || len(was["live_items"]) != 701 {
			t.Fatal("the test has too little in its database")
		}
		copyTo := func(t *testing.T, c store.Config, fail error) (*store.DB, error) {
			t.Helper()
			var steps []int
			var tables []store.Table
			err := s.DB.Read(t.Context(), func(tx *store.Tx) (err error) {
				steps, err = tx.Steps()
				if err == nil {
					tables, err = tx.Tables()
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			return store.Fresh(t.Context(), c, steps, func(tx *store.Tx) error {
				for _, table := range tables {
					add, flush, err := tx.Fill(table.Name, table.Columns)
					if err != nil {
						return err
					}
					err = s.DB.Read(t.Context(), func(from *store.Tx) error {
						return from.Copy(table, func(row []any) error { return add(row) })
					})
					if err := errors.Join(err, flush()); err != nil {
						return err
					}
				}
				return fail
			})
		}
		check := func(t *testing.T, c store.Config) {
			t.Helper()
			broken := errors.New("broken off")
			if _, err := copyTo(t, c, broken); !errors.Is(err, broken) {
				t.Fatal(err)
			}
			if c.URL == "" { // a scratch file cannot take anything back, so whoever makes one throws it away
				c.Path += "2"
			}
			db, err := copyTo(t, c, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if got := testkit.Rows(t, db); !reflect.DeepEqual(got, was) {
				for name := range was {
					if !reflect.DeepEqual(got[name], was[name]) {
						t.Errorf("%s: %d rows, want %d", name, len(got[name]), len(was[name]))
					}
				}
			}
			if err := db.Migrate(t.Context()); err != nil {
				t.Error(err)
			}
			if _, err := copyTo(t, c, nil); !errors.Is(err, store.ErrInUse) {
				t.Error("filled a database that is in use:", err)
			}
		}
		t.Run("to sqlite", func(t *testing.T) {
			check(t, store.Config{Path: filepath.Join(t.TempDir(), "new.db"), Key: bytes.Repeat([]byte{7}, 64), Scratch: true, Log: slog.New(slog.DiscardHandler)})
		})
		if url := testkit.Postgres(t); url != "" {
			t.Run("to postgresql", func(t *testing.T) { check(t, store.Config{URL: url, Log: slog.New(slog.DiscardHandler)}) })
		}
	})
}

func TestDatabaseOfANewerVersion(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		err := s.DB.Write(t.Context(), func(tx *store.Tx) error {
			left, err := tx.Pending()
			if err != nil || len(left) != 0 {
				t.Errorf("still to do: %v, %v", left, err)
			}
			if _, err := tx.Exec(`DELETE FROM schema_migrations WHERE n = 10`); err != nil {
				return err
			}
			if left, err = tx.Pending(); err != nil || !slices.Equal(left, []int{10}) {
				t.Errorf("still to do: %v, %v", left, err)
			}
			_, err = tx.Exec(`INSERT INTO schema_migrations (n, name) VALUES (10, 'back'), (9999, 'later')`)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		err = s.DB.Read(context.Background(), func(tx *store.Tx) error {
			_, err := tx.Pending()
			if _, tables := tx.Tables(); !errors.Is(tables, store.ErrNewer) {
				t.Error("tables:", tables)
			}
			return err
		})
		if !errors.Is(err, store.ErrNewer) {
			t.Error("pending:", err)
		}
		if err := s.DB.Migrate(t.Context()); !errors.Is(err, store.ErrNewer) {
			t.Error("migrate:", err)
		}
	})
	if _, err := store.Fresh(t.Context(), store.Config{}, []int{1, 9999}, nil); !errors.Is(err, store.ErrNewer) {
		t.Error("fresh:", err)
	}
}

// A step that fails takes those before it back, so that the version before still works with the database.
func TestStepsAreTakenTogether(t *testing.T) {
	check := func(t *testing.T, c store.Config) {
		t.Helper()
		db, err := store.Fresh(t.Context(), c, []int{1, 2, 3, 4, 5, 7}, func(tx *store.Tx) error {
			_, err := tx.Exec(`CREATE TABLE attempts (n INTEGER)`) // so the last step fails
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		steps := func() (n int) {
			t.Helper()
			err := db.Read(t.Context(), func(tx *store.Tx) error {
				done, err := tx.Steps()
				n = len(done)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			return n
		}
		if err := db.Migrate(t.Context()); err == nil || !strings.Contains(err.Error(), "0010_attempts") {
			t.Fatal(err)
		}
		if n := steps(); n != 6 {
			t.Errorf("%d steps were kept of an update that failed", n)
		}
		err = db.Write(t.Context(), func(tx *store.Tx) error {
			_, err := tx.Exec(`DROP TABLE attempts`)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		late := errors.New("made to fail after the last step")
		if err := db.Migrate(t.Context(), func(*store.Tx) error { return late }); !errors.Is(err, late) {
			t.Fatal(err)
		}
		if n := steps(); n != 6 {
			t.Errorf("%d steps were kept of an update that failed", n)
		}
		if err := db.Migrate(t.Context()); err != nil {
			t.Fatal(err)
		}
		if n := steps(); n < 8 {
			t.Errorf("%d steps", n)
		}
	}
	t.Run("sqlite", func(t *testing.T) {
		check(t, store.Config{Path: filepath.Join(t.TempDir(), "new.db"), Key: bytes.Repeat([]byte{7}, 64), Log: slog.New(slog.DiscardHandler)})
	})
	if url := testkit.Postgres(t); url != "" {
		t.Run("postgresql", func(t *testing.T) { check(t, store.Config{URL: url, Log: slog.New(slog.DiscardHandler)}) })
	}
}
