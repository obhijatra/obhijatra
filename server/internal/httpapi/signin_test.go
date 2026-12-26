// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// A stranger who knows the owner's address must not be able to keep the owner out.
func TestAStrangerCannotLockTheOwnerOut(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		rina, _ := testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
		stranger, owner := w.from("203.0.113.9"), w.from("198.51.100.7")
		wrong := LoginIn{Email: rina.Email, Password: "wrong password"}
		right := LoginIn{Email: rina.Email, Password: testkit.Password}

		for range 10 {
			stranger.fails("POST", "/api/v1/login", wrong, "login_failed")
		}
		stranger.fails("POST", "/api/v1/login", wrong, "login_locked")
		owner.fails("POST", "/api/v1/login", right, "login_locked")
		c.Add(15 * time.Minute)
		owner.ok("POST", "/api/v1/login", right, nil)

		// Nor with help from other networks, while the owner is away: the lock never grows.
		for i := range 8 {
			helper := w.from("198.18.0." + strconv.Itoa(i))
			for helper.code("POST", "/api/v1/login", wrong) != "login_locked" {
			}
			owner.fails("POST", "/api/v1/login", right, "login_locked")
			c.Add(15 * time.Minute)
		}
		owner.ok("POST", "/api/v1/login", right, nil)

		// For a day the stranger tries whenever that is allowed.
		refused, longest, row := 0, 0, 0
		for range 24 * 2 {
			for range 15 {
				if stranger.code("POST", "/api/v1/login", wrong) == "login_locked" {
					break
				}
			}
			if owner.code("POST", "/api/v1/login", right) != "" {
				refused, row = refused+1, row+1
				longest = max(longest, row)
			} else {
				row = 0
			}
			c.Add(30 * time.Minute)
		}
		if refused > 6 || longest > 2 {
			t.Errorf("the owner was refused %d of 48 times, up to %d times in a row", refused, longest)
		}
		// The stranger's own waits do grow: their network is refused even with the right password.
		stranger.fails("POST", "/api/v1/login", right, "login_locked")
	})
}

// Behind one public address, such as an office or a mobile network, one person's wrong tries make
// everyone wait, also whoever knows the password. That may not grow without end.
func TestOneNetworkWaitsAnHourAtMost(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		rina, _ := testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
		colleague, owner := w.from("203.0.113.9"), w.from("203.0.113.9")
		right := LoginIn{Email: rina.Email, Password: testkit.Password}
		// lock types wrong passwords until the network has to wait, and checks how many were counted. After
		// a longer wait than expected, none is.
		lock := func(want int) {
			t.Helper()
			n := 0
			for colleague.code("POST", "/api/v1/login", LoginIn{Email: rina.Email, Password: "wrong password"}) != "login_locked" {
				n++
			}
			if n != want {
				t.Fatalf("%d tries were counted, want %d", n, want)
			}
		}
		lock(10)
		for range 5 {
			c.Add(time.Hour)
			lock(5)
		}
		c.Add(59 * time.Minute)
		owner.fails("POST", "/api/v1/login", right, "login_locked")
		w.from("198.51.100.7").ok("POST", "/api/v1/login", right, nil)
		c.Add(time.Minute)
		owner.ok("POST", "/api/v1/login", right, nil)
	})
}

func TestUnknownAddressesLookLikeKnownOnes(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		rina, _ := testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
		off, _ := testkit.Person(t, s, "Switched Off", "", "")
		off.Status = "disabled"
		w.tx(func(tx *store.Tx) error { return tx.UpdateAccount(off) })
		answers := map[string][]string{}
		for i := range 60 {
			b := w.from([]string{"203.0.113.9", "2001:db8:1:1::7"}[i/7%2])
			for _, email := range []string{rina.Email, off.Email, "nobody@example.org"} {
				answers[email] = append(answers[email], b.code("POST", "/api/v1/login", LoginIn{Email: email, Password: "wrong password"}))
			}
			c.Add(2 * time.Minute)
		}
		known := answers[rina.Email]
		if !slices.Contains(known, "login_locked") || !slices.Contains(known, "login_failed") {
			t.Fatal(known)
		}
		for email, got := range answers {
			if !slices.Equal(got, known) {
				t.Errorf("%s answers differently:\n%v\n%v", email, got, known)
			}
		}
	})
}

// Tries sent together are all under way before the first is counted.
func TestTriesSentTogetherAreCounted(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		rina, _ := testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
		var wg sync.WaitGroup
		var mu sync.Mutex
		answers := map[string]int{}
		for range 20 {
			wg.Go(func() {
				got := w.browser().code("POST", "/api/v1/login", LoginIn{Email: rina.Email, Password: "wrong"})
				mu.Lock()
				answers[got]++
				mu.Unlock()
			})
		}
		wg.Wait()
		if answers["login_failed"] != 10 || answers["login_locked"] != 10 {
			t.Errorf("answers: %v", answers)
		}
	})
}
