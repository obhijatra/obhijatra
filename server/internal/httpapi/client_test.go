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
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// browser is a signed-in or signed-out visitor.
type browser struct {
	t    *testing.T
	base string
	c    *http.Client
}

type world struct {
	t   *testing.T
	s   *site.Site
	api *API
	clk *testkit.Clock
	srv *httptest.Server
}

func newWorld(t *testing.T, s *site.Site, c *testkit.Clock) *world {
	t.Helper()
	a := New(s)
	w := &world{t: t, s: s, api: a, clk: c}
	w.srv = httptest.NewServer(w.audited(a.Handler(nil)))
	t.Cleanup(w.srv.Close)
	return w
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
		body = bytes.NewReader(j)
	}
	r, err := http.NewRequestWithContext(context.Background(), method, b.base+path, body)
	if err != nil {
		b.t.Fatal(err)
	}
	r.Header.Set("X-Obhijatra", "1")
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
	return res.StatusCode, out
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
