// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// Every address that works without signing in. Adding one needs a reason in the pull request.
var publicRoutes = []string{
	"GET /api/v1/status",
	"POST /api/v1/setup",
	"POST /api/v1/login",
	"POST /api/v1/invitation",
	"POST /api/v1/invitation/accept",
}

// Routes that need only a signed-in person, because they are about that person, or filter by rights.
var signedInRoutes = []string{
	"POST /api/v1/logout",
	"GET /api/v1/me",
	"PATCH /api/v1/me",
	"POST /api/v1/me/password",
	"POST /api/v1/me/confirm",
	"POST /api/v1/me/second-step",
	"POST /api/v1/me/second-step/confirm",
	"DELETE /api/v1/me/second-step",
	"GET /api/v1/me/sessions",
	"DELETE /api/v1/me/sessions/{session}",
	"POST /api/v1/me/enrolment",
	"GET /api/v1/projects",
	"GET /api/v1/roles",
}

var pathPart = regexp.MustCompile(`\{\w+(\.\.\.)?\}`)

// TestEveryRouteIsGuarded calls every route as a stranger, as someone with no roles, and as someone
// who holds every role in another project. None of them may get in.
func TestEveryRouteIsGuarded(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		mine, other := testkit.Project(t, s, "Mine"), testkit.Project(t, s, "Other")
		stranger := w.browser()
		nobody := w.as("No Body", "", "")
		neighbour := w.as("Neigh Bour", "project-manager", other)
		for _, r := range w.api.routes {
			c.Add(1e9) // keeps the speed limit out of the way
			method, path, _ := strings.Cut(r.pattern, " ")
			path = strings.ReplaceAll(path, "{project}", mine)
			path = pathPart.ReplaceAllString(path, id.New())
			var body any
			if method == "POST" || method == "PUT" || method == "PATCH" {
				body = map[string]any{}
			}
			if r.access.public {
				if !slices.Contains(publicRoutes, r.pattern) {
					t.Errorf("%s is public but not on the list", r.pattern)
				}
				continue
			}
			stranger.fails(method, path, body, "sign_in")
			if r.access.cap == "" {
				if !slices.Contains(signedInRoutes, r.pattern) {
					t.Errorf("%s asks for no capability and is not on the list", r.pattern)
				}
				continue
			}
			want := http.StatusForbidden
			if r.access.project != nil {
				want = http.StatusNotFound
			}
			for who, b := range map[string]*browser{"nobody": nobody, "neighbour": neighbour} {
				if status, out := b.do(method, path, body); status != want {
					t.Errorf("%s as %s: %d %s", r.pattern, who, status, out)
				}
			}
		}
	})
}

func TestOtherSitesCannotAct(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	b := w.as("Rina Das", authz.RoleOwner, "")
	for name, set := range map[string]func(http.Header){
		"no header":            func(h http.Header) { h.Del("X-Obhijatra") },
		"another site":         func(h http.Header) { h.Set("Sec-Fetch-Site", "cross-site") },
		"another subdomain":    func(h http.Header) { h.Set("Sec-Fetch-Site", "same-site") },
		"key and other header": func(h http.Header) { h.Del("X-Obhijatra"); h.Set("Authorization", "Bearer x") },
	} {
		r, _ := http.NewRequest("POST", b.base+"/api/v1/projects", strings.NewReader(`{"name":"X"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Obhijatra", "1")
		set(r.Header)
		res, err := b.c.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != 403 && res.StatusCode != 401 {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}
}
