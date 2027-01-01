// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// browser is a signed-in or signed-out visitor.
type browser struct {
	t    *testing.T
	base string
	c    *http.Client
	// person is whose pages it shows, if it says so.
	person string
	// key makes it a program instead of a browser.
	key string
	// also are headers that raw sends besides the usual ones.
	also map[string]string
}

type world struct {
	t   *testing.T
	s   *site.Site
	api *API
	clk *testkit.Clock
	srv *httptest.Server
	// read counts the requests of which the server has begun to read the body.
	read atomic.Int32
}

func newWorld(t *testing.T, s *site.Site, c *testkit.Clock) *world {
	t.Helper()
	return worldOf(t, s, c, New(s))
}

func worldOf(t *testing.T, s *site.Site, c *testkit.Clock, a *API) *world {
	t.Helper()
	w := &world{t: t, s: s, api: a, clk: c}
	h := w.worded(w.audited(a.Handler(map[string]http.Handler{"/public/v1/": a.Links.Handler()})))
	w.srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Body != http.NoBody {
			r.Body = &countedBody{ReadCloser: r.Body, begun: &w.read}
		}
		h.ServeHTTP(rw, r)
	}))
	t.Cleanup(w.srv.Close)
	return w
}

type countedBody struct {
	io.ReadCloser
	once  sync.Once
	begun *atomic.Int32
}

func (b *countedBody) Read(p []byte) (int, error) {
	b.once.Do(func() { b.begun.Add(1) })
	return b.ReadCloser.Read(p)
}

func (w *world) browser() *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{t: w.t, base: w.srv.URL, c: &http.Client{Jar: jar}}
}

// from is browser at another address. It speaks https with a proxy in front of the server.
func (w *world) from(ip string) *browser {
	w.api.TrustProxy = true
	b := w.browser()
	b.base = "https" + strings.TrimPrefix(b.base, "http")
	b.c.Transport = proxy(ip)
	return b
}

type proxy string

func (ip proxy) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme = "http"
	r.Header.Add("X-Forwarded-For", string(ip))
	r.Header.Add("X-Forwarded-Proto", "https")
	return http.DefaultTransport.RoundTrip(r)
}

// as signs a new browser in as a person with one role.
func (w *world) as(name, role, project string) *browser {
	w.t.Helper()
	acc, _ := testkit.Person(w.t, w.s, name, role, project)
	b := w.browser()
	b.ok("POST", "/api/v1/login", LoginIn{Email: acc.Email, Password: testkit.Password}, nil)
	return b
}

func (b *browser) do(method, path string, in any) (int, []byte) {
	b.t.Helper()
	var body io.Reader
	if in != nil {
		j, err := json.Marshal(in)
		if err != nil {
			b.t.Fatal(err)
		}
		if method == http.MethodPut {
			j = b.opened(path, j)
		}
		body = bytes.NewReader(j)
	}
	r, err := http.NewRequestWithContext(context.Background(), method, b.base+path, body)
	if err != nil {
		b.t.Fatal(err)
	}
	b.introduce(r)
	if b.person != "" {
		r.Header.Set("X-Obhijatra-Person", b.person)
	}
	if in != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	res, err := b.c.Do(r)
	if err != nil {
		b.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	out, err := io.ReadAll(res.Body)
	if err != nil {
		b.t.Fatal(err)
	}
	if method == http.MethodHead && res.StatusCode >= 400 {
		// Without a body, this is all that a page learns.
		out, _ = json.Marshal(Problem{Status: res.StatusCode, Code: res.Header.Get("X-Obhijatra-Problem")})
	}
	return res.StatusCode, out
}

// introduce adds the headers by which the server knows that a request is not from another website.
func (b *browser) introduce(r *http.Request) {
	if b.key != "" {
		r.Header.Set("Authorization", "Bearer "+b.key)
		return
	}
	r.Header.Set("X-Obhijatra", "1")
}

// opened writes the present revision into a body that names none, as a page does that was opened just
// now. A test about a page that was opened earlier names the revision itself.
func (b *browser) opened(path string, body []byte) []byte {
	b.t.Helper()
	var in map[string]json.RawMessage
	err := json.Unmarshal(body, &in)
	role, isRole := strings.CutPrefix(path, "/api/v1/roles/")
	if says := string(in["revision"]); err != nil || says != `""` && (says != "" || !isRole) {
		return body
	}
	type thing struct{ ID, Revision string }
	var now thing
	if isRole {
		var all struct{ Roles []thing }
		_, out := b.do("GET", "/api/v1/roles", nil)
		_ = json.Unmarshal(out, &all) // it is a problem when they may not see it
		if i := slices.IndexFunc(all.Roles, func(r thing) bool { return r.ID == role }); i >= 0 {
			now = all.Roles[i]
		}
	} else {
		page := strings.TrimSuffix(path, "/encryption")
		if path == "/api/v1/backups/settings" {
			page = "/api/v1/backups"
		}
		_, out := b.do("GET", page, nil)
		_ = json.Unmarshal(out, &now)
	}
	in["revision"], _ = json.Marshal(now.Revision)
	body, err = json.Marshal(in)
	if err != nil {
		b.t.Fatal(err)
	}
	return body
}

func (b *browser) ok(method, path string, in, out any) {
	b.t.Helper()
	status, body := b.do(method, path, in)
	if status >= 300 {
		b.t.Fatalf("%s %s: %d %s", method, path, status, body)
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			b.t.Fatalf("%s %s: %v in %s", method, path, err, body)
		}
	}
}

// code returns what a call answers: "" when it worked, else the problem's code, or for "invalid" the
// field with its code.
func (b *browser) code(method, path string, in any) string {
	b.t.Helper()
	status, body := b.do(method, path, in)
	if status < 400 {
		return ""
	}
	var p Problem
	_ = json.Unmarshal(body, &p)
	for f, c := range p.Fields {
		return f + ":" + c
	}
	return p.Code
}

// fails checks that a call is refused with this code.
func (b *browser) fails(method, path string, in any, code string) {
	b.t.Helper()
	if got := b.code(method, path, in); got != code {
		b.t.Errorf("%s %s: got %q, want %q", method, path, got, code)
	}
}

// maxFile makes n bytes the most that one file may have.
func (w *world) maxFile(n int64) {
	w.t.Helper()
	st := Settings{Settings: w.s.Settings()}
	st.Name, st.Policy.MaxFileBytes = "Test Trust", n
	w.as("Asha Paul", authz.RoleOwner, "").ok("PUT", "/api/v1/settings", st, nil)
}
