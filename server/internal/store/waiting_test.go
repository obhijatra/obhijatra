// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// notes is a log that several goroutines write to.
type notes struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (n *notes) Write(p []byte) (int, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.b.Write(p)
}

func (n *notes) String() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.b.String()
}

func (n *notes) logger() *slog.Logger { return slog.New(slog.NewTextHandler(n, nil)) }

// eachConfig runs fn with the configuration of an empty database of each kind.
func eachConfig(t *testing.T, fn func(t *testing.T, c store.Config)) {
	t.Run("sqlite", func(t *testing.T) {
		fn(t, store.Config{Path: filepath.Join(t.TempDir(), "x.db"), Key: make([]byte, 64)})
	})
	if url := testkit.Postgres(t); url != "" {
		t.Run("postgresql", func(t *testing.T) { fn(t, store.Config{URL: url}) })
	}
}

func openStore(t *testing.T, c store.Config) *store.DB {
	t.Helper()
	d, err := store.Open(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func count(tx *store.Tx) error { _, err := tx.Next("test"); return err }

// silent starts a change that says nothing more to the database until the returned function is called,
// which gives its error.
func silent(t *testing.T, d *store.DB) (end func() error) {
	t.Helper()
	holding, done, result := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		result <- d.Write(context.Background(), func(tx *store.Tx) error {
			err := count(tx)
			close(holding)
			<-done
			return err
		})
	}()
	<-holding
	end = sync.OnceValue(func() error { close(done); return <-result })
	t.Cleanup(func() { _ = end() })
	return end
}

func TestChangesDoNotWaitForEver(t *testing.T) {
	eachConfig(t, func(t *testing.T, c store.Config) {
		var log notes
		c.Log = log.logger()
		d := openStore(t, c.WithLimits(200*time.Millisecond, 2*time.Second, time.Minute, time.Minute))
		end := silent(t, d)
		began := time.Now()
		var tries []func() error
		for range 20 {
			tries = append(tries, func() error { return d.Write(t.Context(), count) })
		}
		for _, err := range together(tries...) {
			if !errors.Is(err, store.ErrBusy) {
				t.Errorf("got %v", err)
			}
		}
		// The limit is for the whole wait, not for each place in the queue.
		if took := time.Since(began); took > 6*time.Second {
			t.Errorf("the last one gave up after %v", took)
		}
		if said := log.String(); strings.Count(said, "wait for one that has not ended") != 1 {
			t.Errorf("the log should say once why changes wait: %s", said)
		} else if d.Kind() == store.Postgres && !strings.Contains(said, `program=obhijatra from=127.0.0.1 state="idle in transaction"`) {
			t.Errorf("the log does not name the cause: %s", said)
		}
		if err := end(); err != nil {
			t.Error("the change that was being made:", err)
		}
		if err := d.Write(t.Context(), count); err != nil {
			t.Error("the next change:", err)
		}
	})
}

// A program loses its power or its network in the middle of a change, and PostgreSQL does not notice.
// It is started again.
func TestStartAfterAProgramThatFellSilent(t *testing.T) {
	url := testkit.Postgres(t)
	if url == "" {
		t.Skip("no PostgreSQL to test with")
	}
	var log notes
	c := store.Config{URL: url, Log: log.logger()}.WithLimits(300*time.Millisecond, time.Second, 30*time.Second, 2*time.Second)
	end := silent(t, openStore(t, c))
	d := openStore(t, c)
	if !strings.Contains(log.String(), `state="idle in transaction"`) {
		t.Errorf("the start waited and did not say for what: %s", log.String())
	}
	if err := d.Write(t.Context(), count); err != nil {
		t.Error(err)
	}
	if err := end(); err == nil {
		t.Error("the change that fell silent was saved all the same")
	}
}

func TestSettingsOfTheConnections(t *testing.T) {
	url := testkit.Postgres(t)
	if url == "" {
		t.Skip("no PostgreSQL to test with")
	}
	names := []string{"tcp_keepalives_idle", "tcp_keepalives_interval", "tcp_keepalives_count", "idle_in_transaction_session_timeout", "lock_timeout"}
	for _, c := range []struct{ name, address, writer, reader string }{
		{"ours", "", "30 10 3 1min 30s", "30 10 3 0 0"},
		{"in the address", "&tcp_keepalives_count=7&idle_in_transaction_session_timeout=0&options=-c%20lock_timeout%3D9s%20-c%20tcp_keepalives_idle%3D77", "77 10 7 0 9s", "77 10 7 0 9s"},
		{"in the address, written in other ways", "&TCP_keepalives_count=7&options=--LOCK-timeout%3D9s%20-cidle_in_transaction_session_timeout%3D8s", "30 10 7 8s 9s", "30 10 7 8s 9s"},
		{"another with a longer name", "&options=-c%20deadlock_timeout%3D2s", "30 10 3 1min 30s", "30 10 3 0 0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := openStore(t, store.Config{URL: url + c.address})
			got := func(run func(context.Context, func(*store.Tx) error) error) string {
				var out []string
				err := run(t.Context(), func(tx *store.Tx) error {
					for _, name := range names {
						var v string
						if err := tx.Row("SHOW "+name, nil, &v); err != nil {
							return err
						}
						// What is left of the 30 seconds after waiting for a connection.
						if left, err := time.ParseDuration(v); err == nil && left > 20*time.Second && left <= 30*time.Second {
							v = "30s"
						}
						out = append(out, v)
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
				return strings.Join(out, " ")
			}
			if s := got(d.Write); s != c.writer {
				t.Errorf("a change has %s, want %s", s, c.writer)
			}
			if s := got(d.Read); s != c.reader {
				t.Errorf("reading has %s, want %s", s, c.reader)
			}
		})
	}
}

// A small PostgreSQL allows few connections. What does not fit must wait, not fail.
func TestFewConnections(t *testing.T) {
	url := testkit.Postgres(t)
	if url == "" {
		t.Skip("no PostgreSQL to test with")
	}
	for _, n := range []int{-1, 1, 2} {
		if d, err := store.Open(t.Context(), store.Config{URL: url, Connections: n}); err == nil || !strings.Contains(err.Error(), "3 or more") {
			t.Errorf("%d connections: %v %v", n, d, err)
		}
	}
	d := openStore(t, store.Config{URL: url, Connections: 4})
	var most atomic.Int64
	var tries []func() error
	for range 40 {
		tries = append(tries, func() error { return d.Write(t.Context(), count) }, func() error {
			return d.Read(t.Context(), func(tx *store.Tx) error {
				var n int64
				err := tx.Row(`SELECT (SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database()) FROM pg_sleep(0.02)`, nil, &n)
				for old := most.Load(); n > old && !most.CompareAndSwap(old, n); old = most.Load() {
				}
				return err
			})
		})
	}
	if err := errors.Join(together(tries...)...); err != nil {
		t.Error(err)
	}
	if n := most.Load(); n < 2 || n > 4 {
		t.Errorf("%d connections at the same time, want at most 4", n)
	}
}

// The databases have their own words for a statement that was stopped. Callers know only the usual one.
func TestVisitorWhoLeaves(t *testing.T) {
	const slow = `WITH RECURSIVE n (i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 1000000000) SELECT COUNT(*) FROM n`
	eachConfig(t, func(t *testing.T, c store.Config) {
		d := openStore(t, c)
		for name, run := range map[string]func(context.Context, func(*store.Tx) error) error{"read": d.Read, "write": d.Write} {
			ctx, leave := context.WithCancel(t.Context())
			time.AfterFunc(100*time.Millisecond, leave)
			err := run(ctx, func(tx *store.Tx) error {
				var n int64
				return tx.Row(slow, nil, &n)
			})
			if !errors.Is(err, context.Canceled) {
				t.Errorf("%s: %v", name, err)
			}
			ctx, leave = context.WithCancel(t.Context())
			err = run(ctx, func(*store.Tx) error { leave(); return store.ErrNotFound })
			if !errors.Is(err, store.ErrNotFound) {
				t.Errorf("%s: the reason got lost: %v", name, err)
			}
		}
	})
}
