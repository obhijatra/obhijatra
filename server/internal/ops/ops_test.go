// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package ops

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/clock"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/live"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var log bytes.Buffer
		var mu sync.Mutex // the jobs run beside the test, which looks at what they did in between
		var did []string
		busy := false
		begin := func(what string) {
			mu.Lock()
			defer mu.Unlock()
			if busy {
				t.Error("two jobs at once")
			}
			busy, did = true, append(did, what)
		}
		end := func() {
			mu.Lock()
			defer mu.Unlock()
			busy = false
		}
		soFar := func() ([]string, bool) {
			mu.Lock()
			defer mu.Unlock()
			return slices.Clone(did), busy
		}
		job := func(name string, every time.Duration, takes time.Duration, err error) Job {
			return Job{name, name, every, func(ctx context.Context) (int, error) {
				begin(name + " " + time.Since(start).String())
				defer end()
				select {
				case <-ctx.Done():
				case <-time.After(takes):
				}
				return 0, err
			}}
		}
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan struct{})
		s := New(clock.System, slog.New(slog.NewTextHandler(&log, nil)), []Job{
			job("a", time.Hour, 5*time.Minute, nil),
			job("b", 90*time.Minute, 0, errors.New("the disk is full")),
			{"c", "c", 1000 * time.Hour, func(context.Context) (int, error) { panic("a mistake") }},
		})
		go func() { defer close(done); s.Run(ctx) }()
		time.Sleep(2*time.Hour + 9*time.Minute)
		synctest.Wait()
		want := []string{"a 1m0s", "b 6m0s", "a 1h6m0s", "b 1h36m0s"}
		if did, _ := soFar(); !slices.Equal(did, want) {
			t.Errorf("%q, want %q", did, want)
		}
		for i, want := range []Done{{"a", start.Add(71 * time.Minute).UnixMilli(), false}, {"b", start.Add(96 * time.Minute).UnixMilli(), true}, {"c", start.Add(6 * time.Minute).UnixMilli(), true}} {
			if got := s.Done()[i]; got != want {
				t.Errorf("%+v, want %+v", got, want)
			}
		}
		time.Sleep(3 * time.Minute) // a runs again, for five minutes
		stop()
		<-done
		// Run returned, so nothing may run any more.
		if did, busy := soFar(); busy || len(did) != len(want)+1 {
			t.Error("a job goes on after the end", did)
		}
		for _, line := range []string{"the disk is full", "a mistake"} {
			if !strings.Contains(log.String(), line) {
				t.Errorf("the log does not say %q", line)
			}
		}
		if strings.Contains(log.String(), "context canceled") {
			t.Error("stopping reads as a failure")
		}
	})
}

// TestClockPutRight starts on a computer whose clock is years ahead, as some small ones are until
// they reach the internet.
func TestClockPutRight(t *testing.T) {
	now, runs := time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC), 0
	s := New(func() time.Time { return now }, slog.New(slog.DiscardHandler), []Job{{"a", "a", time.Hour, func(context.Context) (int, error) { runs++; return 0, nil }}})
	s.due(t.Context())
	s.due(t.Context())
	now = time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	s.due(t.Context())
	s.due(t.Context())
	if runs != 2 {
		t.Errorf("%d runs, want 2", runs)
	}
}

// TestJobs lets a server grow old and looks at what is left.
func TestJobs(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		ctx := t.Context()
		p := testkit.Project(t, s, "Water")
		account, who := testkit.Person(t, s, "Rina Das", "project-manager", p)
		sha, _, err := forms.Service{Site: s}.Upload(ctx, p, strings.NewReader("never used"), forms.By{Who: who})
		if err != nil {
			t.Fatal(err)
		}
		loose, _, err := s.StoreFile(ctx, strings.NewReader("nor this"), 100)
		if err != nil {
			t.Fatal(err)
		}
		half := filepath.Join(s.Blobs.Incoming(), "put-123")
		if err := os.WriteFile(half, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		at := func(d time.Duration) int64 { return c.Now().Add(d).UnixMilli() }
		if err := os.Chtimes(half, c.Now(), c.Now()); err != nil {
			t.Fatal(err)
		}
		if err := s.DB.Write(ctx, func(tx *store.Tx) error {
			for name, end := range map[string]time.Duration{"ends in an hour": time.Hour, "ends in a month": 30 * 24 * time.Hour} {
				if err := tx.CreateSession(store.Session{Hash: name, Account: account.ID, CreatedAt: at(0), LastSeenAt: at(0), ExpiresAt: at(end), ConfirmedAt: at(0)}); err != nil {
					return err
				}
			}
			for _, x := range []store.Code{{Hash: "spent", Kind: "enrol", ExpiresAt: at(100 * 24 * time.Hour)}, {Hash: "old", Kind: "reset", ExpiresAt: at(time.Hour)}, {Hash: "good", Kind: "invite", ExpiresAt: at(100 * 24 * time.Hour)}} {
				x.Account, x.CreatedAt = account.ID, at(0)
				if err := tx.CreateCode(x); err != nil {
					return err
				}
			}
			if _, err := tx.UseCode("spent", "enrol", at(0)); err != nil {
				return err
			}
			if _, err := tx.BeginAttempt(store.Attempt{Account: account.ID, ID: "a message"}, at(0)); err != nil {
				return err
			}
			return tx.Removed("form", "f", p, "")
		}); err != nil {
			t.Fatal(err)
		}
		devices := osp.New(s, forms.Service{Site: s}, data.New(s), entities.Service{Site: s})
		jobs := New(s.Clock, slog.New(slog.DiscardHandler), Jobs(s, devices.Clean, live.New(s).Clean))
		left := func(want map[string]int64) {
			t.Helper()
			if err := s.DB.Read(ctx, func(tx *store.Tx) error {
				for table, n := range want {
					var got int64
					if err := tx.Row(`SELECT COUNT(*) FROM `+table, nil, &got); err != nil {
						return err
					}
					if got != n {
						t.Errorf("%s: %d, want %d", table, got, n)
					}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		}
		files := func(want bool) {
			t.Helper()
			_, err := os.Stat(half)
			if s.Blobs.Has(sha) != want || s.Blobs.Has(loose) != want || (err == nil) != want {
				t.Errorf("used %v, loose %v, half %v; want %v", s.Blobs.Has(sha), s.Blobs.Has(loose), err == nil, want)
			}
		}

		jobs.due(ctx)
		files(true)
		left(map[string]int64{"sessions": 2, "one_time_codes": 2, "changes WHERE op = 'delete'": 1})
		c.Add(59 * time.Minute)
		if err := s.DB.Write(ctx, func(tx *store.Tx) error { return tx.TouchSession("ends in a month", at(0)) }); err != nil {
			t.Fatal(err)
		}
		c.Add(2 * time.Minute)
		jobs.due(ctx)
		left(map[string]int64{"sessions WHERE id_hash = 'ends in a month'": 1, "sessions": 1, "one_time_codes": 1})
		c.Add(time.Hour) // nobody used it since
		jobs.due(ctx)
		left(map[string]int64{"sessions": 0, "attempts": 1})
		c.Add(25 * time.Hour)
		jobs.due(ctx) // the upload is given up
		left(map[string]int64{"attempts": 0})
		c.Add(25 * time.Hour)
		jobs.due(ctx)
		files(false)
		c.Add(91 * 24 * time.Hour)
		jobs.due(ctx)
		left(map[string]int64{"changes WHERE op = 'delete'": 0, "one_time_codes": 1})
	})
}
