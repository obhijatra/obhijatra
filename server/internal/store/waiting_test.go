// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store_test

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/url"
	"path/filepath"
	"slices"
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

func one(tx *store.Tx) error { return tx.Row(`SELECT 1`, nil, new(int)) }

// silent starts a change that says nothing more to the database until the returned function is called,
// which gives its error.
func silent(t *testing.T, d *store.DB) (end func() error) {
	t.Helper()
	return held(t, d.Write, count)
}

// held is silent for a change or for reading, with what it does first.
func held(t *testing.T, run func(context.Context, func(*store.Tx) error) error, first func(*store.Tx) error) (end func() error) {
	t.Helper()
	holding, done, result := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		result <- run(context.Background(), func(tx *store.Tx) error {
			err := first(tx)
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

// All connections for reading are in use, so the server cannot ask in time what a change waits for. It
// must not say then that there is nothing to wait for: that sends the operator to look for dead
// connections.
func TestLogWhenItCannotAskWhatChangesWaitFor(t *testing.T) {
	url := testkit.Postgres(t)
	if url == "" {
		t.Skip("no PostgreSQL to test with")
	}
	for name, want := range map[string]string{
		"while the change waits":   "no connection for reading was free",
		"until it has its turn":    "waited for one that has ended by now",
		"until its visitor leaves": "given up before PostgreSQL answered",
	} {
		t.Run(name, func(t *testing.T) {
			var log notes
			d := openStore(t, store.Config{URL: url, Connections: 3, Log: log.logger()}.WithLimits(100*time.Millisecond, time.Minute, time.Minute, time.Minute))
			page, change := held(t, d.Read, one), silent(t, d)
			visitor, leave := context.WithCancel(t.Context())
			defer leave()
			next := make(chan error, 1)
			go func() { next <- d.Write(visitor, count) }()
			switch name {
			case "until it has its turn":
				time.Sleep(time.Second)
				if err := errors.Join(change(), <-next, page()); err != nil {
					t.Error(err)
				}
				next <- nil
			case "until its visitor leaves":
				time.Sleep(time.Second)
				leave()
				if err := <-next; !errors.Is(err, context.Canceled) {
					t.Errorf("a visitor who left: %v", err)
				}
				// PostgreSQL hears a moment later that the visitor left, and may give the lock to that connection
				// until then. One more change has its turn only when that is over.
				if err := errors.Join(change(), d.Write(t.Context(), count), page()); err != nil {
					t.Error(err)
				}
				next <- nil
			}
			for limit := time.Now().Add(30 * time.Second); !strings.Contains(log.String(), "changes to the database wait"); time.Sleep(20 * time.Millisecond) {
				if time.Now().After(limit) {
					t.Fatal("the log does not say that a change waits")
				}
			}
			if said := log.String(); strings.Contains(said, "not for another change") || !strings.Contains(said, want) {
				t.Errorf("the log should say %q: %s", want, said)
			}
			if err := errors.Join(page(), change(), <-next); err != nil {
				t.Error(err)
			}
		})
	}
}

// line is the way to PostgreSQL through a test.
type line struct {
	address string
	// cut makes the connections there are fall silent. Neither side hears of it, as with a firewall that
	// forgot them. New ones work.
	cut func()
	// deaf is true while new connections are accepted and get no answer.
	deaf atomic.Bool
	// all gives the connections made so far, with their other halves to PostgreSQL.
	all func() []net.Conn
}

func relay(t *testing.T, address string) *line {
	t.Helper()
	way := &line{}
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	to := net.JoinHostPort(u.Hostname(), cmp.Or(u.Port(), "5432"))
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var all []net.Conn
	cable := &atomic.Bool{} // true once it is cut
	pass := func(from, to net.Conn, cable *atomic.Bool) {
		b := make([]byte, 32<<10)
		for {
			n, err := from.Read(b)
			if cable.Load() {
				return
			}
			if err == nil {
				_, err = to.Write(b[:n])
			}
			if err != nil {
				_, _ = from.Close(), to.Close()
				return
			}
		}
	}
	go func() {
		for {
			a, err := l.Accept()
			if err != nil {
				return
			}
			if way.deaf.Load() {
				mu.Lock()
				all = append(all, a)
				mu.Unlock()
				continue
			}
			b, err := net.Dial("tcp", to)
			if err != nil {
				_ = a.Close()
				continue
			}
			mu.Lock()
			all = append(all, a, b)
			go pass(a, b, cable)
			go pass(b, a, cable)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		_ = l.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range all {
			_ = c.Close()
		}
	})
	u.Host = l.Addr().String()
	way.address = u.String()
	way.all = func() []net.Conn {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(all)
	}
	way.cut = func() {
		mu.Lock()
		defer mu.Unlock()
		cable.Store(true)
		cable = &atomic.Bool{}
	}
	return way
}

// The program keeps running, but the network has forgotten its connections. It hears nothing of that.
func TestConnectionsThatDied(t *testing.T) {
	address := testkit.Postgres(t)
	if address == "" {
		t.Skip("no PostgreSQL to test with")
	}
	for name, c := range map[string]struct {
		idle, busy time.Duration
		want       error
	}{
		// Such a connection is used without a question, so whoever gets it can only give up. That must be
		// later than the log looks for the cause.
		"in use a moment ago": {0, 5 * time.Second, store.ErrBusy},
		// This one is first asked for a sign of life, and replaced when there is none.
		"idle for a while": {1200 * time.Millisecond, 25 * time.Second, nil},
	} {
		t.Run(name, func(t *testing.T) {
			way := relay(t, address)
			var log notes
			d := openStore(t, store.Config{URL: way.address, Log: log.logger()}.WithLimits(time.Second, c.busy, time.Minute, time.Minute))
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			change := func() error { return d.Write(ctx, count) }
			read := func() error { return d.Read(ctx, one) }
			for range 2 {
				if err := errors.Join(together(change, change, read)...); err != nil {
					t.Fatal(err)
				}
			}
			time.Sleep(c.idle)
			way.cut()
			for _, err := range together(change, change, read) {
				if !errors.Is(err, c.want) || errors.Is(err, context.Canceled) {
					t.Errorf("on a dead connection: %v, want %v", err, c.want)
				}
			}
			if err := errors.Join(together(change, change, read)...); err != nil {
				t.Error("after that:", err)
			}
			for !strings.Contains(log.String(), "own connection to the database seems not to answer") {
				if ctx.Err() != nil {
					t.Fatalf("the log does not name the cause: %s", log.String())
				}
				time.Sleep(20 * time.Millisecond)
			}
		})
	}
}

// PostgreSQL falls silent, also towards new connections, and works again. While somebody waits,
// database/sql opens the replacements itself, and those have no visitor who could give up.
func TestNewConnectionsWithoutAnAnswer(t *testing.T) {
	address := testkit.Postgres(t)
	if address == "" {
		t.Skip("no PostgreSQL to test with")
	}
	way := relay(t, address)
	c := store.Config{URL: way.address, Connections: 4}.WithLimits(time.Minute, 4*time.Second, time.Minute, time.Minute).WithConnectLimit(2 * time.Second)
	d := openStore(t, c)

	// Both connections for reading die in use, and four more readers wait for them.
	var holding, waiting []func() error
	var inUse sync.WaitGroup
	silence := make(chan struct{})
	for range 2 {
		inUse.Add(1)
		holding = append(holding, func() error {
			ctx, leave := context.WithCancel(t.Context())
			defer leave()
			return d.Read(ctx, func(tx *store.Tx) error {
				inUse.Done()
				<-silence
				time.AfterFunc(300*time.Millisecond, leave)
				return one(tx)
			})
		})
	}
	for range 4 {
		waiting = append(waiting, func() error { return d.Read(t.Context(), one) })
	}
	left := make(chan []error, 1)
	go func() { left <- together(holding...) }()
	inUse.Wait()
	time.AfterFunc(500*time.Millisecond, func() { way.deaf.Store(true); way.cut(); close(silence) })
	for _, err := range together(waiting...) {
		if !errors.Is(err, store.ErrBusy) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			t.Errorf("while nothing answers: %v", err)
		}
	}
	for _, err := range <-left {
		if !errors.Is(err, context.Canceled) {
			t.Errorf("a visitor who left: %v", err)
		}
	}
	soon, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if d, err := store.Open(soon, c); !errors.Is(err, store.ErrBusy) {
		t.Errorf("a start while nothing answers: %v %v", d, err)
	}

	way.deaf.Store(false)
	for limit := time.Now().Add(20 * time.Second); ; {
		err := d.Read(t.Context(), one)
		if err == nil {
			break
		}
		if time.Now().After(limit) {
			t.Fatal("the database answers again, and reading does not work:", err)
		}
	}
}

// The limit for connecting is one for each host in the address, and the operator may set it.
func TestLimitForConnecting(t *testing.T) {
	address := testkit.Postgres(t)
	if address == "" {
		t.Skip("no PostgreSQL to test with")
	}
	way := relay(t, address)
	way.deaf.Store(true)
	dead, err := url.Parse(way.address)
	if err != nil {
		t.Fatal(err)
	}
	const ours = 2 * time.Second
	c := store.Config{}.WithLimits(time.Minute, time.Minute, time.Minute, time.Minute).WithConnectLimit(ours)
	c.URL = strings.Replace(address, "@", "@"+dead.Host+",", 1)
	soon, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if d, err := store.Open(soon, c); err != nil {
		t.Error("the second host:", err)
	} else {
		_ = d.Close()
	}
	for _, seconds := range []string{"0", "1"} {
		c.URL = way.address + "&connect_timeout=" + seconds
		began := time.Now()
		if d, err := store.Open(soon, c); !errors.Is(err, store.ErrBusy) {
			t.Errorf("connect_timeout=%s: %v %v", seconds, d, err)
		}
		if took := time.Since(began); (took >= ours) != (seconds == "0") {
			t.Errorf("connect_timeout=%s: gave up after %v", seconds, took)
		}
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
				// Only those of programs: PostgreSQL's own cleaning up shows there too.
				err := tx.Row(`SELECT (SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND backend_type = 'client backend')
					FROM pg_sleep(0.02)`, nil, &n)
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
