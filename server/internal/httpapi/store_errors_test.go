// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestTextTheDatabaseCannotHoldIsNotAServerFault(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		b := newWorld(t, s, c).as("Rina Das", authz.RoleOwner, "")
		for _, path := range []string{"/api/v1/audit?action=%ff", "/api/v1/audit?action=a%00b"} {
			if status, _ := b.do("GET", path, nil); status >= 500 {
				t.Errorf("%s: %d", path, status)
			}
		}
		if status, _ := b.do("POST", "/api/v1/projects", ProjectNew{Name: "Ka\x00rim"}); status < 400 || status >= 500 {
			t.Errorf("project with a zero character: %d", status)
		}
		if got := truncate("Caf\xe9Browser", 300); got != "CafBrowser" {
			t.Errorf("User-Agent %q would stop the person from signing in", got)
		}
	})
}

func TestErrorsOfTheDatabaseThatAreNoFaults(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
	}{
		{fmt.Errorf("wait to write: %w", store.ErrBusy), http.StatusServiceUnavailable},
		{fmt.Errorf("%w: %w", context.Canceled, errors.New("interrupted")), 499},
		{fmt.Errorf("%w: %w", context.Canceled, store.ErrNotFound), http.StatusNotFound},
	} {
		if p := problemFor(c.err); p.Status != c.status {
			t.Errorf("%v: %d, want %d", c.err, p.Status, c.status)
		}
	}
}
