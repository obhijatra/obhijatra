// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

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
	"POST /api/v1/forgotten", // whoever asks cannot sign in
	"GET /api/v1/openapi.json",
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
	"GET /api/v1/waiting",
	"POST /api/v1/me/enrolment",
	"GET /api/v1/me/devices",
	"DELETE /api/v1/me/devices/{device}",
	"GET /api/v1/keys",
	"POST /api/v1/keys",
	"DELETE /api/v1/keys/{key}",
	"GET /api/v1/projects",
	"GET /api/v1/roles",
	"GET /api/v1/licences",
	"GET /api/v1/live/figures",
}

// Routes that ask for the password again when it was last entered more than ten minutes ago, because
// they give access, take away protection, make a role stronger, or remove what cannot be brought back:
// a stolen session must not be enough.
var confirmedRoutes = []string{
	"POST /api/v1/me/second-step",
	"DELETE /api/v1/me/second-step",
	"POST /api/v1/me/enrolment",
	"POST /api/v1/keys",
	"POST /api/v1/people",
	"PUT /api/v1/people/{person}",
	"POST /api/v1/people/{person}/link",
	"DELETE /api/v1/people/{person}/second-step",
	"POST /api/v1/people/{person}/roles",
	"POST /api/v1/people/{person}/enrolment",
	"POST /api/v1/projects/{project}/team",
	"POST /api/v1/projects/{project}/team/{person}/roles",
	"POST /api/v1/projects/{project}/team/{person}/link",
	"POST /api/v1/projects/{project}/team/{person}/enrolment",
	"POST /api/v1/roles",
	"PUT /api/v1/roles/{role}",
	"PUT /api/v1/settings",
	"PUT /api/v1/settings/mail",
	"DELETE /api/v1/settings/mail",
	"PUT /api/v1/forms/{form}/encryption",
	"DELETE /api/v1/forms/{form}",
	"DELETE /api/v1/lists/{list}",
	"DELETE /api/v1/live/{session}",
	"POST /api/v1/forms/{form}/submissions/purge",
	"POST /api/v1/devices/{device}/commands",
	"POST /api/v1/projects/{project}/devices/{device}/commands",
	"POST /api/v1/projects/{project}/survey-apps",
	"POST /api/v1/projects/{project}/hooks",
	"PUT /api/v1/hooks/{hook}",
	"POST /api/v1/hooks/{hook}/secret",
	"PUT /api/v1/backups/settings",
	"POST /api/v1/backups/code",
	"POST /api/v1/backups/code/kept",
	"POST /api/v1/backups/key",
	"DELETE /api/v1/backups/{name}",
}

// Routes for someone who must add a second step and has not yet: only what it takes to do that, and
// to look after the own account. Nothing here may show other data or connect a device.
var beforeSecondStep = []string{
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
			if method == "GET" {
				// The website asks like this before it has the browser save a file.
				stranger.fails("HEAD", path, nil, "sign_in")
			}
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

// each calls fn with every route that needs a signed-in person, logging out last.
func (w *world) each(project string, fn func(r routeInfo, method, path string, body any)) {
	out := slices.IndexFunc(w.api.routes, func(r routeInfo) bool { return r.pattern == "POST /api/v1/logout" })
	rs := append(slices.Delete(slices.Clone(w.api.routes), out, out+1), w.api.routes[out])
	for _, r := range rs {
		if r.access.public {
			continue
		}
		w.clk.Add(time.Second) // keeps the speed limit out of the way
		method, path, _ := strings.Cut(r.pattern, " ")
		path = pathPart.ReplaceAllString(strings.ReplaceAll(path, "{project}", project), id.New())
		var body any
		if method == "POST" || method == "PUT" || method == "PATCH" {
			body = map[string]any{}
		}
		fn(r, method, path, body)
	}
}

func TestRoutesThatAskForThePasswordAgain(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	p := testkit.Project(t, s, "Water")
	b := w.as("Rina Das", authz.RoleOwner, "")
	c.Add(11 * time.Minute)
	w.each(p, func(r routeInfo, method, path string, body any) {
		asks, listed := b.code(method, path, body) == "confirm_password", slices.Contains(confirmedRoutes, r.pattern)
		if asks != listed {
			t.Errorf("%s: asks for the password again: %v; on the list: %v", r.pattern, asks, listed)
		}
	})
}

func TestRoutesOpenBeforeTheSecondStep(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	p := testkit.Project(t, s, "Water")
	b := w.as("Rina Das", authz.RoleOwner, "")
	testkit.Settings(t, s, func(n *site.Settings) { n.SecondStep = "everyone" })
	w.each(p, func(r routeInfo, method, path string, body any) {
		open, listed := b.code(method, path, body) != "second_step_required", slices.Contains(beforeSecondStep, r.pattern)
		if open != listed {
			t.Errorf("%s: open: %v; on the list: %v", r.pattern, open, listed)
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
