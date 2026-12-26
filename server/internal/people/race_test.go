// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package people

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// These rules read first and write afterwards. They hold only when writers wait for each other.

func together(fns ...func()) {
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, fn := range fns {
		wg.Go(func() { <-start; fn() })
	}
	close(start)
	wg.Wait()
}

func TestTwoOwnersCannotRemoveEachOther(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		p := Service{Site: s}
		type owner struct {
			who   authz.Principal
			grant string
		}
		a, b := owner{}, owner{}
		for i, o := range []*owner{&a, &b} {
			acc, _ := testkit.Person(t, s, fmt.Sprint("Owner ", i), authz.RoleOwner, "")
			o.who.Account = acc.ID
		}
		load := func(o *owner) {
			write(t, s, func(tx *store.Tx) error {
				acc, err := tx.Account(o.who.Account)
				if err != nil {
					return err
				}
				if o.who, err = tx.Principal(acc, s.Clock.Ms()); err != nil {
					return err
				}
				gs, err := tx.Grants(acc.ID, 0)
				if len(gs) == 1 {
					o.grant = gs[0].ID
				}
				return err
			})
		}
		for range 25 {
			load(&a)
			load(&b)
			var e1, e2 error
			together(
				func() { e1 = p.Take(context.Background(), a.who, b.grant, here) },
				func() { e2 = p.Take(context.Background(), b.who, a.grant, here) })
			n := 0
			write(t, s, func(tx *store.Tx) (err error) { n, err = tx.ActiveOwners(); return err })
			if n != 1 {
				t.Fatalf("%d owners left: %v, %v", n, e1, e2)
			}
			if _, err := p.Give(t.Context(), authz.System, pick(e1 == nil, b.who.Account, a.who.Account), RoleGift{Role: authz.RoleOwner, Rows: authz.AllRows}, here); err != nil {
				t.Fatal(err)
			}
		}
	})
}

func pick(first bool, a, b string) string {
	if first {
		return a
	}
	return b
}

func TestTheTenthWrongTryLocks(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		p := Service{Site: s}
		for i := range 15 {
			a, _ := testkit.Person(t, s, fmt.Sprint("Rina ", i), "", "")
			write(t, s, func(tx *store.Tx) error {
				for range loginTries - 2 {
					if err := tx.LoginFailed(a.ID, 0); err != nil {
						return err
					}
				}
				return nil
			})
			try := func(ip string) func() {
				return func() {
					_ = p.Login(context.Background(), a.Email, "wrong password", "", Origin{IP: ip}, noSession)
				}
			}
			together(try("203.0.113.1"), try("203.0.113.2"))
			if a = account(t, s, a.ID); a.FailedLogins != loginTries || a.LockedUntil == 0 {
				t.Fatalf("round %d: %d wrong tries, locked until %d", i, a.FailedLogins, a.LockedUntil)
			}
		}
	})
}

func TestARecoveryCodeWorksOnce(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		p := Service{Site: s}
		login := func(a store.Account, code, ip string) error {
			return p.Login(context.Background(), a.Email, testkit.Password, code, Origin{IP: ip}, noSession)
		}
		for i := range 8 {
			a, _ := testkit.Person(t, s, fmt.Sprint("Rina ", i), "", "")
			codes := secondStep(t, p, a, c)
			var e1, e2 error
			together(func() { e1 = login(a, codes[0], "203.0.113.1") }, func() { e2 = login(a, codes[0], "203.0.113.2") })
			if (e1 == nil) == (e2 == nil) {
				t.Fatalf("round %d: one code, sent twice: %v, %v", i, e1, e2)
			}
			// Two codes at once must both be gone afterwards.
			together(func() { e1 = login(a, codes[1], "203.0.113.1") }, func() { e2 = login(a, codes[2], "203.0.113.2") })
			if e := errors.Join(e1, e2); e != nil {
				t.Fatal(e)
			}
			if n := len(account(t, s, a.ID).Recovery); n != 7 {
				t.Fatalf("round %d: %d codes left, want 7", i, n)
			}
			c.Add(time.Minute)
			secret, err := s.Keys.DecryptSecret("accounts|totp_secret|"+a.ID, account(t, s, a.ID).TOTPSecret)
			if err != nil {
				t.Fatal(err)
			}
			now := crypto.TOTPNow(secret, c.Now())
			together(func() { e1 = login(a, now, "203.0.113.1") }, func() { e2 = login(a, now, "203.0.113.2") })
			if (e1 == nil) == (e2 == nil) {
				t.Fatalf("round %d: one app code, sent twice: %v, %v", i, e1, e2)
			}
		}
	})
}
