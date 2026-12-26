// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// Changes are stuck, as with a full disk or a lost connection to the database. Whoever is signed in
// can still look at their data.
func TestLookingWhileNothingCanBeSaved(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		var log bytes.Buffer
		s.Log = slog.New(slog.NewTextHandler(&log, nil))
		b := newWorld(t, s, c).as("Rina Das", authz.RoleOwner, "")
		b.c.Timeout = 10 * time.Second
		stuck, done, over := make(chan struct{}), make(chan struct{}), make(chan struct{})
		go func() {
			defer close(over)
			_ = s.DB.Write(context.Background(), func(*store.Tx) error { close(stuck); <-done; return nil })
		}()
		<-stuck
		defer func() { close(done); <-over }()

		for range 2 {
			c.Add(2 * time.Minute)
			b.ok("GET", "/api/v1/projects", nil, nil)
		}
		if n := strings.Count(log.String(), "last use of a session could not be saved"); n != 2 {
			t.Errorf("%d lines in the log: %s", n, log.String())
		}
		c.Add(time.Hour)
		b.fails("GET", "/api/v1/projects", nil, "sign_in")
	})
}

func TestOnlyOpenSessionsAreListed(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		rina, _ := testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
		rows := func() (n int) {
			w.tx(func(tx *store.Tx) error {
				return tx.Row(`SELECT COUNT(*) FROM sessions WHERE account_id = ?`, []any{rina.ID}, &n)
			})
			return n
		}
		// Every evening the browser is closed without signing out.
		for range 5 {
			w.signIn(rina)
			c.Add(24 * time.Hour)
		}
		now := w.signIn(rina)
		if n := rows(); n != 1 {
			t.Errorf("%d sessions kept, 5 of them ended", n)
		}
		away := w.signIn(rina)
		c.Add(50 * time.Minute)
		var list []SessionOut
		now.ok("GET", "/api/v1/me/sessions", nil, &list)
		if len(list) != 2 {
			t.Errorf("%d browsers are signed in, not 2", len(list))
		}
		c.Add(20 * time.Minute)
		now.ok("GET", "/api/v1/me/sessions", nil, &list)
		if len(list) != 1 || !list[0].Current {
			t.Errorf("someone who was away too long is still listed: %+v", list)
		}
		// The administrator allows more, so that session is open again.
		testkit.Settings(t, s, func(n *site.Settings) { n.SessionIdleMinutes = 120 })
		now.ok("GET", "/api/v1/me/sessions", nil, &list)
		if status, _ := away.do("GET", "/api/v1/me", nil); len(list) != 2 || status != http.StatusOK {
			t.Errorf("%d browsers listed; the other one gets %d", len(list), status)
		}
	})
}
