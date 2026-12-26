// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package testkit opens throw-away servers for tests. Tests run on SQLite, and also on PostgreSQL
// when OBHIJATRA_TEST_POSTGRES holds the address of a server where databases can be created.
package testkit

import (
	"cmp"
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// Clock is a clock that tests move by hand.
type Clock struct{ ms atomic.Int64 }

// Now returns the test time.
func (c *Clock) Now() time.Time { return time.UnixMilli(c.ms.Load()).UTC() }

// Add moves time on.
func (c *Clock) Add(d time.Duration) { c.ms.Add(d.Milliseconds()) }

// Allowed is how long something may take that takes at most d in use. The race detector makes it slower.
func Allowed(d time.Duration) time.Duration { return d * slowness }

// Each runs fn once per database: always SQLite, and PostgreSQL when one is available.
func Each(t *testing.T, fn func(t *testing.T, s *site.Site, c *Clock)) {
	t.Helper()
	t.Run("sqlite", func(t *testing.T) {
		s, c := Open(t, "")
		fn(t, s, c)
	})
	if url := Postgres(t); url != "" {
		t.Run("postgresql", func(t *testing.T) {
			s, c := Open(t, url)
			fn(t, s, c)
		})
	}
}

// Open opens an empty site at 26 December 2026, 06:00 UTC.
func Open(t testing.TB, databaseURL string) (*site.Site, *Clock) {
	t.Helper()
	c := &Clock{}
	c.ms.Store(time.Date(2026, 12, 26, 6, 0, 0, 0, time.UTC).UnixMilli())
	dir := t.TempDir()
	s, err := site.Open(context.Background(), site.Config{
		Data: filepath.Join(dir, "data"), KeyFile: filepath.Join(dir, "keys.json"), DatabaseURL: databaseURL,
		Clock: c.Now, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, c
}

// Postgres makes an empty PostgreSQL database for this test and returns its address, or "" when there
// is no server to test with.
func Postgres(t testing.TB) string {
	t.Helper()
	base := os.Getenv("OBHIJATRA_TEST_POSTGRES")
	if base == "" {
		if os.Getenv("OBHIJATRA_TEST_POSTGRES_REQUIRED") != "" {
			t.Fatal("PostgreSQL tests are required here but OBHIJATRA_TEST_POSTGRES is not set")
		}
		return ""
	}
	db, err := sql.Open("pgx", base)
	if err != nil {
		t.Fatal(err)
	}
	name := "t" + strings.ReplaceAll(id.Random(), "-", "")
	if _, err := db.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec("DROP DATABASE " + name + " WITH (FORCE)")
		_ = db.Close()
	})
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	return u.String()
}

// Password is the password of every person made by Person.
const Password = "correct horse battery"

var passwordHash = func() string {
	h, err := crypto.HashPassword(context.Background(), Password)
	if err != nil {
		panic(err)
	}
	return h
}()

// Person adds a person with one role, in a project or (project "") on the site, and returns them
// with their rights.
func Person(t testing.TB, s *site.Site, name, role, project string) (store.Account, authz.Principal) {
	t.Helper()
	a := store.Account{ID: id.New(), Name: name, Email: strings.ToLower(strings.ReplaceAll(name, " ", ".")) + "@example.org", PasswordHash: passwordHash, Language: "en", Status: "active", CreatedAt: s.Clock.Ms()}
	var p authz.Principal
	err := s.DB.Write(context.Background(), func(tx *store.Tx) error {
		if err := tx.CreateAccount(a); err != nil {
			return err
		}
		if role != "" {
			if err := tx.CreateGrant(store.Grant{ID: id.New(), Account: a.ID, Project: project, Role: role, Rows: authz.AllRows, CreatedAt: a.CreatedAt}); err != nil {
				return err
			}
		}
		var err error
		if a, err = tx.Account(a.ID); err != nil {
			return err
		}
		p, err = tx.Principal(a, a.CreatedAt)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return a, p
}

// Settings changes the server's settings, without an entry in the audit log.
func Settings(t testing.TB, s *site.Site, change func(*site.Settings)) {
	t.Helper()
	err := s.SaveSettings(context.Background(), func(_ *store.Tx, n site.Settings) (site.Settings, error) {
		n.Name = cmp.Or(n.Name, "Test Trust") // a server that was never set up has no name
		change(&n)
		return n, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Project adds a project.
func Project(t testing.TB, s *site.Site, name string) string {
	t.Helper()
	p := store.Project{ID: id.New(), Name: name, Colour: "teal", CreatedAt: s.Clock.Ms()}
	err := s.DB.Write(context.Background(), func(tx *store.Tx) error {
		if err := tx.CreateProject(p); err != nil {
			return err
		}
		return tx.Changed("project", p.ID, p.ID, "")
	})
	if err != nil {
		t.Fatal(err)
	}
	return p.ID
}
