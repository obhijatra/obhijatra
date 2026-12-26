// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// together runs the functions at the same moment and returns their errors in order.
func together(fns ...func() error) []error {
	errs := make([]error, len(fns))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, fn := range fns {
		wg.Go(func() {
			<-start
			errs[i] = fn()
		})
	}
	close(start)
	wg.Wait()
	return errs
}

// active counts the people who are not disabled.
func active(t *testing.T, s *site.Site) (n int) {
	t.Helper()
	err := s.DB.Read(context.Background(), func(tx *store.Tx) error {
		return tx.Row(`SELECT COUNT(*) FROM accounts WHERE status = 'active'`, nil, &n)
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTwoOwnersCannotRemoveEachOther(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		ctx, svc := context.Background(), people.Service{Site: s}
		for round := range 15 {
			a, asA := testkit.Person(t, s, fmt.Sprintf("Owner A%d", round), authz.RoleOwner, "")
			b, asB := testkit.Person(t, s, fmt.Sprintf("Owner B%d", round), authz.RoleOwner, "")
			disable := func(who authz.Principal, other store.Account) func() error {
				other.Status = "disabled"
				return func() error { return svc.Update(ctx, who, other, people.Origin{}) }
			}
			errs := together(disable(asA, b), disable(asB, a))
			if n := active(t, s); n != 1 {
				t.Fatalf("round %d: %d owners left, errors %v", round, n, errs)
			}
			// Take the one who is left away as well, so that the next round starts with two.
			err := s.DB.Write(ctx, func(tx *store.Tx) error {
				_, err := tx.Exec(`UPDATE accounts SET status = 'disabled'`)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		}
	})
}

func TestWrongPasswordsAtOnceLock(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		ctx, svc := context.Background(), people.Service{Site: s}
		for round := range 5 {
			a, _ := testkit.Person(t, s, fmt.Sprintf("Rina %d", round), "", "")
			tries := make([]func() error, 10)
			for i := range tries {
				tries[i] = func() error {
					_, err := svc.Login(ctx, a.Email, "wrong", "", people.Origin{})
					return err
				}
			}
			together(tries...)
			if _, err := svc.Login(ctx, a.Email, testkit.Password, "", people.Origin{}); !errors.Is(err, people.ErrLocked) {
				t.Fatalf("round %d: not locked after ten wrong passwords: %v", round, err)
			}
		}
	})
}

func TestRecoveryCodesWorkOnce(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		ctx := context.Background()
		a, _ := testkit.Person(t, s, "Rina Das", "", "")
		codes := []string{"one", "two", "three", "four", "five", "six", "seven", "eight"}
		err := s.DB.Write(ctx, func(tx *store.Tx) error { return tx.SetRecovery(a.ID, codes) })
		if err != nil {
			t.Fatal(err)
		}
		// The way people.Service spends a code: read, decide, write.
		spend := func(code string) func() error {
			return func() error {
				return s.DB.Write(ctx, func(tx *store.Tx) error {
					cur, err := tx.Account(a.ID)
					if err != nil {
						return err
					}
					i := slices.Index(cur.Recovery, code)
					if i < 0 {
						return people.ErrCodeWrong
					}
					return tx.SetRecovery(a.ID, slices.Delete(cur.Recovery, i, i+1))
				})
			}
		}
		used := map[string]int{}
		var tries []func() error
		for range 3 {
			for _, code := range codes {
				tries = append(tries, spend(code))
			}
		}
		for i, err := range together(tries...) {
			if err == nil {
				used[codes[i%len(codes)]]++
			} else if !errors.Is(err, people.ErrCodeWrong) {
				t.Error(err)
			}
		}
		for _, code := range codes {
			if used[code] != 1 {
				t.Errorf("code %q worked %d times", code, used[code])
			}
			if err := spend(code)(); !errors.Is(err, people.ErrCodeWrong) {
				t.Errorf("code %q came back: %v", code, err)
			}
		}
	})
}

// Different actions touch the same rows in a different order. On PostgreSQL that must not end in a
// deadlock, which takes a second to notice and makes one of them start again.
func TestDifferentChangesDoNotBlockEachOther(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		ctx, svc := context.Background(), people.Service{Site: s}
		_, owner := testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
		project := testkit.Project(t, s, "Water")
		var runs atomic.Int64
		var changes []func() error
		for i := range 8 {
			p, _ := testkit.Person(t, s, fmt.Sprintf("Person %d", i), "", "")
			changes = append(changes, func() error {
				_, err := svc.Add(ctx, owner, fmt.Sprintf("New %d", i), "", "en", nil,
					[]people.RoleGift{{Role: "collector", Project: project, Rows: authz.AllRows}}, people.Origin{})
				return err
			}, func() error {
				p.Name = "Renamed"
				return svc.Update(ctx, owner, p, people.Origin{})
			})
		}
		for i := range 20 {
			first, second := "a", "b"
			if i%2 == 1 {
				first, second = second, first
			}
			changes = append(changes, func() error {
				return s.DB.Write(ctx, func(tx *store.Tx) error {
					runs.Add(1)
					_, err := tx.Next(first)
					if err == nil {
						_, err = tx.Next(second)
					}
					return err
				})
			})
		}
		if err := errors.Join(together(changes...)...); err != nil {
			t.Error(err)
		}
		if n := runs.Load(); n != 20 {
			t.Errorf("20 changes ran %d times", n)
		}
	})
}

func TestWaitingWritersLeaveRoomForReaders(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		ctx, cancel := context.WithCancel(context.Background())
		var wg sync.WaitGroup
		defer wg.Wait()
		defer cancel()
		holding, done := make(chan struct{}), make(chan struct{})
		defer close(done)
		wg.Go(func() {
			_ = s.DB.Write(ctx, func(tx *store.Tx) error {
				_, err := tx.Next("test")
				close(holding)
				<-done
				return err
			})
		})
		<-holding
		for range 100 {
			wg.Go(func() {
				_ = s.DB.Write(ctx, func(tx *store.Tx) error { _, err := tx.Next("test"); return err })
			})
		}
		time.Sleep(200 * time.Millisecond)
		quick, stop := context.WithTimeout(ctx, 5*time.Second)
		defer stop()
		if err := s.DB.Read(quick, func(tx *store.Tx) error { _, err := tx.Projects(nil, true); return err }); err != nil {
			t.Fatal("a reader had to wait for writers:", err)
		}
	})
}

// BenchmarkWrites measures 16 writers at a time: with an audit entry, as nearly every change has, and
// without. go test ./internal/store -run '^$' -bench Writes
func BenchmarkWrites(b *testing.B) {
	run := func(url string, write func(*store.Tx, int64) error) func(*testing.B) {
		return func(b *testing.B) {
			if url != "" {
				url = testkit.Postgres(b)
			}
			s, _ := testkit.Open(b, url)
			b.SetParallelism(4)
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					if err := s.DB.Write(context.Background(), func(tx *store.Tx) error { return write(tx, s.Clock.Ms()) }); err != nil {
						b.Error(err)
					}
				}
			})
		}
	}
	audited := func(tx *store.Tx, at int64) error {
		return audit.Append(tx, at, authz.System, audit.Event{Action: "test", ObjectID: id.New()})
	}
	plain := func(tx *store.Tx, at int64) error {
		_, err := tx.Exec(`INSERT INTO blobs (sha256, size, created_at) VALUES (?, 1, ?)`, id.New(), at)
		return err
	}
	b.Run("sqlite/audited", run("", audited))
	b.Run("sqlite/plain", run("", plain))
	if url := testkit.Postgres(b); url != "" {
		b.Run("postgresql/audited", run(url, audited))
		b.Run("postgresql/plain", run(url, plain))
	}
}
