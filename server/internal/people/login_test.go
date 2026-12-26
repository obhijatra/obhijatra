// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package people

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

var here = Origin{IP: "203.0.113.9"}

// noSession stands in for the website, which opens a session here.
func noSession(*store.Tx, store.Account) error { return nil }

func account(t *testing.T, s *site.Site, id string) (a store.Account) {
	t.Helper()
	err := s.DB.Read(t.Context(), func(tx *store.Tx) (err error) {
		a, err = tx.Account(id)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func write(t *testing.T, s *site.Site, fn func(*store.Tx) error) {
	t.Helper()
	if err := s.DB.Write(t.Context(), fn); err != nil {
		t.Fatal(err)
	}
}

// slowHash takes many times longer to check than an ordinary one.
const slowHash = "$argon2id$v=19$m=65536,t=6,p=1$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// crowd keeps the server busy with other people's passwords: both places, and a number waiting.
func crowd(t *testing.T, waiting int) {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	for range 2 + waiting {
		wg.Go(func() { _, _ = crypto.CheckPassword(ctx, slowHash, "x") })
		time.Sleep(5 * time.Millisecond)
	}
	t.Cleanup(func() { stop(); wg.Wait() })
}

func TestTheWorldMovesOnWhileAPasswordWaits(t *testing.T) {
	for name, c := range map[string]struct {
		meanwhile func(*store.Tx, store.Account) error
		want      error
	}{
		"a new password": {func(tx *store.Tx, a store.Account) error { return tx.SetPassword(a.ID, slowHash) }, ErrLogin},
		"switched off":   {func(tx *store.Tx, a store.Account) error { a.Status = "disabled"; return tx.UpdateAccount(a) }, ErrLogin},
		"locked": {func(tx *store.Tx, a store.Account) error {
			return tx.LoginFailed(a.ID, a.CreatedAt+60_000)
		}, ErrLocked},
		"a second step": {func(tx *store.Tx, a store.Account) error {
			return tx.SetTOTP(a.ID, []byte("not needed here"), 1, nil)
		}, ErrCodeNeeded},
		// Asking for the code would tell a stranger that the password was right.
		"locked, with a second step": {func(tx *store.Tx, a store.Account) error {
			return errors.Join(tx.SetTOTP(a.ID, []byte("not needed here"), 1, nil), tx.LoginFailed(a.ID, a.CreatedAt+60_000))
		}, ErrLocked},
	} {
		t.Run(name, func(t *testing.T) {
			testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
				p := Service{Site: s}
				a, _ := testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
				crowd(t, 0)
				answer := make(chan error)
				go func() {
					answer <- p.Login(context.Background(), a.Email, testkit.Password, "", here, func(*store.Tx, store.Account) error {
						t.Error("a session was opened")
						return nil
					})
				}()
				time.Sleep(50 * time.Millisecond) // it has read the account and waits for its turn
				write(t, s, func(tx *store.Tx) error { return c.meanwhile(tx, a) })
				if err := <-answer; !errors.Is(err, c.want) {
					t.Errorf("got %v, want %v", err, c.want)
				}
			})
		})
	}
}

func TestBusyIsNotWrong(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		p := Service{Site: s}
		code, err := p.SetupCode(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		setup := func(code string) error {
			return p.Setup(t.Context(), code, "Test Trust", "Rina Das", "rina@example.org", "seven brown jackfruits", "en", here, noSession)
		}
		crowd(t, 20)
		if err := setup("AAAAAAAAAA"); !errors.Is(err, ErrCodeInvalid) {
			t.Errorf("a wrong set-up code should be refused before any work is done: %v", err)
		}
		if err := setup(code); !errors.Is(err, crypto.ErrBusy) {
			t.Errorf("set-up: %v", err)
		}
		a, _ := testkit.Person(t, s, "Karim Ali", "", "")
		for range 12 {
			if err := p.Login(t.Context(), a.Email, "wrong password", "", here, noSession); !errors.Is(err, crypto.ErrBusy) {
				t.Fatalf("sign-in: %v", err)
			}
		}
		if err := p.ChangePassword(t.Context(), a, testkit.Password, "seven brown jackfruits", "", here); !errors.Is(err, crypto.ErrBusy) {
			t.Errorf("a new password: %v", err)
		}
		if a = account(t, s, a.ID); a.FailedLogins != 0 || a.LockedUntil != 0 {
			t.Errorf("counted: %d wrong", a.FailedLogins)
		}
	})
}

func TestLeavingIsNotWrong(t *testing.T) {
	s, _ := testkit.Open(t, "")
	p := Service{Site: s}
	a, _ := testkit.Person(t, s, "Karim Ali", "", "")
	crowd(t, 0)
	ctx, leave := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer leave()
	if err := p.Login(ctx, a.Email, "wrong password", "", here, noSession); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v", err)
	}
	if a = account(t, s, a.ID); a.FailedLogins != 0 {
		t.Error("counted")
	}
}

func TestOldPasswordSettingsAreRaised(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		p := Service{Site: s}
		a, _ := testkit.Person(t, s, "Rina Das", "", "")
		// "correct horse battery" with 8 MiB and one pass.
		const old = "$argon2id$v=19$m=8192,t=1,p=1$c29tZXNhbHRzb21lc2FsdA$HhdGxmsoo8pSkWu74EOdjWuyMCjKM2aof0XQCAMO4jU"
		write(t, s, func(tx *store.Tx) error { return tx.SetPassword(a.ID, old) })
		if err := p.Login(t.Context(), a.Email, "wrong password", "", here, noSession); !errors.Is(err, ErrLogin) {
			t.Fatal(err)
		}
		if account(t, s, a.ID).PasswordHash != old {
			t.Fatal("a wrong password changed the hash")
		}
		for range 2 {
			if err := p.Login(t.Context(), a.Email, testkit.Password, "", here, noSession); err != nil {
				t.Fatal(err)
			}
		}
		if now := account(t, s, a.ID).PasswordHash; now == old || crypto.NeedsRehash(now) {
			t.Errorf("still %s", now)
		}
	})
}

func TestASignInHappensWholeOrNotAtAll(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		p := Service{Site: s}
		a, _ := testkit.Person(t, s, "Rina Das", "", "")
		codes := secondStep(t, p, a, c)
		c.Add(time.Minute)
		full := errors.New("no room for sessions")
		err := p.Login(t.Context(), a.Email, testkit.Password, codes[0], here, func(*store.Tx, store.Account) error { return full })
		if !errors.Is(err, full) {
			t.Fatal(err)
		}
		if n := len(account(t, s, a.ID).Recovery); n != 10 {
			t.Errorf("%d recovery codes left, though nobody was signed in", n)
		}
		if err := p.Login(t.Context(), a.Email, testkit.Password, codes[0], here, noSession); err != nil {
			t.Error(err)
		}
	})
}

// secondStep switches the second step on and returns the recovery codes.
func secondStep(t *testing.T, p Service, a store.Account, c *testkit.Clock) []string {
	t.Helper()
	secret, err := p.StartSecondStep(t.Context(), a.ID, here)
	if err != nil {
		t.Fatal(err)
	}
	codes, err := p.ConfirmSecondStep(t.Context(), a.ID, crypto.TOTPNow(secret, c.Now()), here)
	if err != nil {
		t.Fatal(err)
	}
	return codes
}

func TestASecondStepInUseIsNotReplaced(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		p := Service{Site: s}
		a, _ := testkit.Person(t, s, "Rina Das", "", "")
		secondStep(t, p, a, c)
		if _, err := p.StartSecondStep(t.Context(), a.ID, here); !errors.Is(err, store.ErrConflict) {
			t.Errorf("got %v", err)
		}
		if account(t, s, a.ID).TOTPConfirmed == 0 {
			t.Error("the second step was switched off")
		}
	})
}

func TestNetwork(t *testing.T) {
	for ip, want := range map[string]string{
		"203.0.113.9":            "203.0.113.9",
		"::ffff:203.0.113.9":     "203.0.113.9",
		"2001:db8:1:2:3:4:5:6":   "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff::1":   "2001:db8:1:2::/64",
		"2001:db8:1:3::1":        "2001:db8:1:3::/64",
		"fe80::1%eth0":           "fe80::/64",
		"not an address":         "not an address",
		strings.Repeat("9", 400): strings.Repeat("9", 400),
	} {
		if got := (Origin{IP: ip}).Network(); got != want {
			t.Errorf("%s: %s, want %s", ip, got, want)
		}
	}
}
