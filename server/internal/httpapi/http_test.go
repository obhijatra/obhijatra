// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// request builds a request as our own pages send it, with full control over the headers.
func (w *world) request(method, path, body string) *http.Request {
	w.t.Helper()
	r, err := http.NewRequestWithContext(w.t.Context(), method, w.srv.URL+path, strings.NewReader(body))
	if err != nil {
		w.t.Fatal(err)
	}
	r.Header.Set("X-Obhijatra", "1")
	r.Header.Set("Content-Type", "application/json")
	return r
}

func (b *browser) send(r *http.Request) (int, string, http.Header) {
	b.t.Helper()
	res, err := b.c.Do(r)
	if err != nil {
		b.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	out, err := io.ReadAll(res.Body)
	if err != nil {
		b.t.Fatal(err)
	}
	return res.StatusCode, string(out), res.Header
}

func TestOnlyTheProxysOwnAddressCounts(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	w.api.TrustProxy = true
	refused := 0
	for i := range 40 {
		r := w.request("POST", "/api/v1/login", `{"email":"nobody@example.org","password":"x"}`)
		r.Header.Add("X-Forwarded-For", fmt.Sprintf("192.0.2.%d", i)) // made up by the visitor
		r.Header.Add("X-Forwarded-For", "203.0.113.9")                // added by the proxy
		r.Header.Add("X-Forwarded-Proto", "https")
		if _, body, _ := w.browser().send(r); strings.Contains(body, "too_fast") {
			refused++
		}
	}
	if refused != 20 {
		t.Errorf("%d of 40 refused, want 20", refused)
	}

	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Add("X-Forwarded-Proto", "https")
	r.Header.Add("X-Forwarded-Proto", "http")
	if secure(r) {
		t.Error("the visitor decides whether the connection counts as encrypted")
	}
	r.Header.Set("X-Forwarded-Proto", "http, https")
	if !secure(r) {
		t.Error("the proxy's own word is last, also on one line")
	}
}

// The app takes a link without https only to "localhost", so a link must not say 127.0.0.1.
func TestAddressInLinks(t *testing.T) {
	s, _ := testkit.Open(t, "")
	a := New(s)
	for host, want := range map[string]string{
		"127.0.0.1:8080": "http://localhost:8080", "[::1]:8080": "http://localhost:8080", "localhost:8080": "http://localhost:8080",
		"127.0.0.1": "http://localhost", "[::1]": "http://localhost",
		"192.0.2.4:8080": "http://192.0.2.4:8080", "office.example.org": "http://office.example.org",
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = host
		if got := a.publicURL(r); got != want {
			t.Errorf("%s: %s, not %s", host, got, want)
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.Host, r.TLS = "127.0.0.1:8443", &tls.ConnectionState{}
	if got := a.publicURL(r); got != "https://127.0.0.1:8443" {
		t.Error(got)
	}
}

func TestWhoIsBelievedBehindAProxy(t *testing.T) {
	s, _ := testkit.Open(t, "")
	a := New(s)
	a.TrustProxy = true
	seen, answered := "", false
	h := a.Handler(map[string]http.Handler{"/osp/": http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen, answered = a.ip(r), true
	})})
	named := []netip.Prefix{netip.MustParsePrefix("10.1.0.0/16"), netip.MustParsePrefix("2001:db8::7/128")}
	const refused = "refused"
	for _, x := range []struct {
		name    string
		proxies []netip.Prefix
		from    string
		tls     bool
		visitor string // X-Forwarded-For
		proto   string // X-Forwarded-Proto
		want    string
	}{
		{"a browser on this computer", Loopback, "127.0.0.1", false, "", "", "127.0.0.1"},
		{"a proxy on this computer", Loopback, "::1", false, "203.0.113.9", "https", "203.0.113.9"},
		{"its visitor without https", Loopback, "127.0.0.1", false, "203.0.113.9", "http", refused},
		{"it does not say how the visitor came", Loopback, "127.0.0.1", false, "203.0.113.9", "", refused},
		{"it says so in a way we do not know", Loopback, "127.0.0.1", false, "unknown", "", refused},
		{"it brings somebody on this computer", Loopback, "127.0.0.1", false, "127.0.0.1", "http", "127.0.0.1"},
		{"a visitor who goes round the proxy", Loopback, "192.0.2.4", false, "", "", refused},
		{"and makes up both headers", Loopback, "192.0.2.4", false, "8.8.8.8", "https", refused},
		{"and makes up both headers, encrypted", Loopback, "192.0.2.4", true, "8.8.8.8", "http", "192.0.2.4"},
		{"a proxy on another computer", named, "10.1.2.3", false, "203.0.113.9", "https", "203.0.113.9"},
		{"with a port in the address", named, "10.1.2.3", false, "203.0.113.9:4711", "https", "203.0.113.9"},
		{"the same as IPv6", named, "::ffff:10.1.2.3", false, "2001:db8:1::5", "https", "2001:db8:1::5"},
		{"another one", named, "2001:db8::7", false, "203.0.113.9", "https", "203.0.113.9"},
		{"encrypted up to us, but not before", named, "10.1.2.3", true, "203.0.113.9", "http", refused},
		{"a proxy that was not named", named, "127.0.0.1", false, "203.0.113.9", "https", refused},
		{"a neighbour of the proxy", named, "10.2.2.3", false, "203.0.113.9", "https", refused},
	} {
		for _, path := range []string{"/osp/v1/hello", "/healthz", "/", "/api/v1/status"} {
			a.Proxies, seen, answered = x.proxies, "", false
			r := httptest.NewRequest("GET", path, nil)
			r.RemoteAddr = net.JoinHostPort(x.from, "5000")
			if x.tls {
				r.TLS = &tls.ConnectionState{}
			}
			if x.visitor != "" {
				r.Header.Set("X-Forwarded-For", x.visitor)
			}
			if x.proto != "" {
				r.Header.Set("X-Forwarded-Proto", x.proto)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if no := strings.Contains(w.Body.String(), `"https_needed"`); no != (x.want == refused) || no && (w.Code != 403 || answered) {
				t.Errorf("%s, %s: %d %s", x.name, path, w.Code, w.Body)
			}
			if answered && seen != x.want {
				t.Errorf("%s: the address is %q, want %q", x.name, seen, x.want)
			}
		}
	}
}

func TestSpeedLimitPerNetwork(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	try := func(ip string) string {
		return w.from(ip).code("POST", "/api/v1/invitation", TokenIn{"x"})
	}
	passed := 0
	for i := range 30 {
		if try(fmt.Sprintf("2001:db8:1:1::%x", i+1)) != "too_fast" {
			passed++
		}
	}
	if passed != 10 {
		t.Errorf("%d tries from one IPv6 network passed, want 10", passed)
	}
	if got := try("2001:db8:1:2::1"); got != "code_invalid" {
		t.Errorf("another network: %s", got)
	}
	if got := try("::ffff:203.0.113.9"); got != "code_invalid" {
		t.Errorf("IPv4: %s", got)
	}
	rina, _ := testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
	b := w.from("2001:db8:7:7::1234")
	b.ok("POST", "/api/v1/login", LoginIn{Email: rina.Email, Password: testkit.Password}, nil)
	if e := b.logged("session.login"); e.IP != "2001:db8:7:7::1234" {
		t.Errorf("the log should keep the whole address: %s", e.IP)
	}
}

// TestOneOfficeOneAddress: people who share a connection do not use up each other's requests, and one
// person who asks without end is stopped.
func TestOneOfficeOneAddress(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	passed := func(name string, n int) (passed int) {
		b := w.as(name, authz.RoleOwner, "")
		for range n {
			if b.code("GET", "/api/v1/me", nil) != "too_fast" {
				passed++
			}
		}
		return passed
	}
	for i := range 5 {
		if n := passed(fmt.Sprint("Person ", i), 80); n != 80 {
			t.Errorf("person %d: %d of 80 passed", i, n)
		}
	}
	if n := passed("Too Fast", 150); n != 100 {
		t.Errorf("%d of 150 passed, want 100", n)
	}
}

func TestTheLimiterDoesNotGrow(t *testing.T) {
	_, c := testkit.Open(t, "")
	l := newLimiter(c.Now)
	for i := range 3 * maxBuckets {
		l.allow(fmt.Sprint("login|", i), 5, 1)
	}
	if n := l.buckets.Len(); n > maxBuckets {
		t.Errorf("%d buckets", n)
	}
	for range 5 {
		l.allow("login|me", 5, 0)
	}
	if l.allow("login|me", 5, 0) {
		t.Error("the limit is gone")
	}
}

func TestBadTextIsRefused(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		b := w.as("Rina Das", authz.RoleOwner, "")
		for name, x := range map[string]struct{ method, path, body, want string }{
			"NUL in an address at sign-in": {"POST", "/api/v1/login", `{"email":"a\u0000@example.org","password":"x"}`, "400 json_invalid"},
			"NUL in a name":                {"POST", "/api/v1/people", `{"name":"Ka\u0000rim"}`, "400 json_invalid"},
			"NUL in a property":            {"POST", "/api/v1/people", `{"name":"Karim","properties":{"a":"x\u0000"}}`, "400 json_invalid"},
			"NUL in a property's name":     {"POST", "/api/v1/people", `{"name":"Karim","properties":{"a\u0000":"x"}}`, "400 json_invalid"},
			"NUL deep inside":              {"POST", "/api/v1/people", `{"name":"Karim","roles":[{"role":"auditor\u0000"}]}`, "400 json_invalid"},
			"NUL in a project's text":      {"POST", "/api/v1/projects", `{"name":"Water","description":"\u0000"}`, "400 json_invalid"},
			"not UTF-8":                    {"POST", "/api/v1/projects", "{\"name\":\"Caf\xe9\"}", "400 json_invalid"},
			"a backslash is only text":     {"POST", "/api/v1/projects", `{"name":"C:\\u0000"}`, "200 "},
			"too large":                    {"POST", "/api/v1/projects", `{"name":"` + strings.Repeat("x", maxJSON) + `"}`, "413 too_large"},
			"too large for a stranger":     {"POST", "/api/v1/login", `{"email":"` + strings.Repeat("x", maxPublicJSON) + `"}`, "413 too_large"},
			"query that is not UTF-8":      {"GET", "/api/v1/audit?action=%ff", "", "400 text_invalid"},
			"query with NUL":               {"GET", "/api/v1/audit?action=%00", "", "400 text_invalid"},
			"name of a query with NUL":     {"GET", "/api/v1/audit?a%00=1", "", "400 text_invalid"},
			"path that is not UTF-8":       {"GET", "/api/v1/people/%ff", "", "400 text_invalid"},
			"path with NUL":                {"GET", "/api/v1/people/%00", "", "400 text_invalid"},
		} {
			status, out, _ := b.send(w.request(x.method, x.path, x.body))
			_, code, _ := strings.Cut(out, `"code":"`)
			code, _, _ = strings.Cut(code, `"`)
			if status == 200 {
				code = ""
			}
			if got := fmt.Sprintf("%d %s", status, code); got != x.want {
				t.Errorf("%s: %s, want %s (%.200s)", name, got, x.want, out)
			}
		}
		// Some browsers and proxies send names in old encodings. That is no reason to keep anyone out.
		r := w.request("POST", "/api/v1/login", `{"email":"rina.das@example.org","password":"`+testkit.Password+`"}`)
		r.Header.Set("User-Agent", "Caf\xe9Browser")
		if status, out, _ := w.browser().send(r); status != 200 {
			t.Errorf("an odd User-Agent: %d %s", status, out)
		}
	})
}

// Someone who sends the start of a request and then nothing must not keep the connection.
func TestUnfinishedRequestsAreLetGo(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	w.api.patience = 300 * time.Millisecond
	for _, start := range []string{"POST /api/v1/login", "POST /api/v1/projects", "GET /healthz", "POST /nothing"} {
		conn, err := net.Dial("tcp", w.srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fmt.Fprintf(conn, "%s HTTP/1.1\r\nHost: x\r\nX-Obhijatra: 1\r\nContent-Type: application/json\r\nContent-Length: 1000\r\n\r\n{", start)
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		answer, err := io.ReadAll(conn)
		if err != nil {
			t.Errorf("%s: still held after 5 seconds: %v", start, err)
		}
		if start == "POST /api/v1/login" && !strings.Contains(string(answer), "too_slow") {
			t.Errorf("%s: %s", start, answer)
		}
		_ = conn.Close()
	}
}

// A body that is too large is refused before it has been sent, with the real reason.
func TestTooLargeIsSaidAtOnce(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	conn, err := net.Dial("tcp", w.srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_, _ = fmt.Fprint(conn, "POST /api/v1/login HTTP/1.1\r\nHost: x\r\nX-Obhijatra: 1\r\nContent-Type: application/json\r\nContent-Length: 5000000\r\n\r\n{")
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if answer, err := io.ReadAll(conn); err != nil || !strings.Contains(string(answer), "too_large") {
		t.Errorf("%s %v", answer, err)
	}
}

func TestPatienceIsOnlyForTheBody(t *testing.T) {
	s, _ := testkit.Open(t, "")
	a := New(s)
	a.patience = 200 * time.Millisecond
	read := make(chan string, 1)
	h := a.Handler(map[string]http.Handler{
		"/upload": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n, err := io.Copy(io.Discard, r.Body)
			read <- fmt.Sprint(n > 1000, " ", err)
		}),
		"/busy": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(3 * a.patience)
			n, err := io.Copy(io.Discard, r.Body)
			read <- fmt.Sprint(n, " ", err)
		}),
		"/slow": http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			time.Sleep(3 * a.patience)
			read <- fmt.Sprint(r.Context().Err())
		}),
	})
	// sends n pieces of a size, with a pause after each
	pieces := func(n, size int, pause time.Duration) io.Reader {
		from, to := io.Pipe()
		go func() {
			for range n {
				if _, err := to.Write(make([]byte, size)); err != nil {
					return
				}
				time.Sleep(pause)
			}
			_ = to.Close()
		}()
		return from
	}
	for _, version := range []string{"HTTP/1.1", "HTTP/2.0"} {
		srv := httptest.NewUnstartedServer(h)
		srv.EnableHTTP2 = version == "HTTP/2.0"
		srv.StartTLS()
		post := func(path string, body io.Reader) string {
			t.Helper()
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			r, err := http.NewRequestWithContext(ctx, "POST", srv.URL+path, body)
			if err != nil {
				t.Fatal(err)
			}
			res, err := srv.Client().Do(r)
			if err == nil {
				if res.Proto != version {
					t.Fatal(res.Proto)
				}
				_ = res.Body.Close()
			}
			return <-read
		}
		// An upload may take many times longer, as long as data keeps coming.
		if got := post("/upload", pieces(10, 4096, a.patience/2)); got != "true <nil>" {
			t.Errorf("%s: a slow but steady upload: %s", version, got)
		}
		// Nor does the deadline cut off work that starts once everything has arrived.
		if got := post("/slow", strings.NewReader("x")); got != "<nil>" {
			t.Errorf("%s: a long answer: %s", version, got)
		}
		if got := post("/slow", nil); got != "<nil>" {
			t.Errorf("%s: a long answer to a request without a body: %s", version, got)
		}
		// Nor is it the visitor's fault when the server is busy before it looks at the body.
		if got := post("/busy", strings.NewReader(strings.Repeat("x", 100_000))); got != "100000 <nil>" {
			t.Errorf("%s: a busy server: %s", version, got)
		}
		// A trickle of single bytes is not progress.
		if got := post("/upload", pieces(500, 1, a.patience/10)); got != "false too_slow: " {
			t.Errorf("%s: a trickle: %s", version, got)
		}
		srv.Close()
	}
}

// Answers that a visitor asks for and never reads must not wait for ever.
func TestAnswersThatNobodyReadsAreLetGo(t *testing.T) {
	s, _ := testkit.Open(t, "")
	a := New(s)
	a.patience = 50 * time.Millisecond
	ended := make(chan error, 1)
	h := a.Handler(map[string]http.Handler{
		"/large": http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			var err error
			for i := 0; i < 1000 && err == nil; i++ {
				_, err = w.Write(make([]byte, 1<<18))
			}
			ended <- err
		}),
		"/slow": http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			for range 3 {
				_, _ = io.WriteString(w, "piece")
				_ = http.NewResponseController(w).Flush()
				time.Sleep(6 * a.patience)
			}
		}),
	})
	for _, version := range []string{"HTTP/1.1", "HTTP/2.0"} {
		srv := httptest.NewUnstartedServer(h)
		srv.EnableHTTP2 = version == "HTTP/2.0"
		srv.StartTLS()
		get := func(path string) *http.Response {
			t.Helper()
			r, err := http.NewRequestWithContext(t.Context(), "GET", srv.URL+path, nil)
			if err != nil {
				t.Fatal(err)
			}
			res, err := srv.Client().Do(r)
			if err != nil {
				t.Fatal(err)
			}
			if res.Proto != version {
				t.Fatal(res.Proto)
			}
			return res
		}
		// Work between two pieces may take long, also when the connection has been used before.
		for range 2 {
			res := get("/slow")
			if b, err := io.ReadAll(res.Body); string(b) != "piecepiecepiece" || err != nil {
				t.Errorf("%s: work between two pieces: %q %v", version, b, err)
			}
			_ = res.Body.Close()
		}
		res := get("/large")
		select {
		case err := <-ended:
			if err == nil {
				t.Errorf("%s: the test sends too little", version)
			}
		case <-time.After(10 * time.Second):
			t.Errorf("%s: still held after 10 seconds", version)
		}
		_ = res.Body.Close()
		srv.Close()
	}
}

// A proxy takes a large piece at once, and nothing more until a visitor on a slow line has all of it.
// That is not the same as nobody reading. Over HTTP/1.1 an answer holds up no others anyway.
func TestAnswersMayPauseForAProxy(t *testing.T) {
	s, _ := testkit.Open(t, "")
	a := New(s)
	a.TrustProxy, a.patience = true, 50*time.Millisecond
	const size = 32 << 20 // more than the system keeps on the way
	h := a.Handler(map[string]http.Handler{"/large": http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(make([]byte, size))
	})})
	for _, version := range []string{"HTTP/1.1", "HTTP/2.0"} {
		srv := httptest.NewUnstartedServer(h)
		srv.EnableHTTP2 = version == "HTTP/2.0"
		srv.StartTLS()
		r, err := http.NewRequestWithContext(t.Context(), "GET", srv.URL+"/large", nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("X-Forwarded-For", "203.0.113.9")
		r.Header.Set("X-Forwarded-Proto", "https")
		res, err := srv.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		n := int64(0)
		for err == nil {
			time.Sleep(2 * sharedPauses * a.patience)
			var m int64
			m, err = io.CopyN(io.Discard, res.Body, size/3)
			n += m
		}
		if n != size || !errors.Is(err, io.EOF) || res.Proto != version {
			t.Errorf("%s: %d bytes of %d arrived: %v", res.Proto, n, size, err)
		}
		_ = res.Body.Close()
		srv.Close()
	}
}

// Over HTTP/2 a visitor can say that they take no bytes at all. Then even "ok" waits.
func TestAnswersThatNobodyAcceptsAreLetGo(t *testing.T) {
	s, _ := testkit.Open(t, "")
	a := New(s)
	a.patience = 50 * time.Millisecond
	srv := httptest.NewUnstartedServer(a.Handler(nil))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	conf := srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	conf.NextProtos = []string{"h2"}
	c, err := tls.Dial("tcp", srv.Listener.Addr().String(), conf)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	frame := func(kind, flags byte, stream uint32, body string) {
		head := binary.BigEndian.AppendUint32(nil, uint32(len(body))<<8|uint32(kind))
		_, _ = io.WriteString(c, string(binary.BigEndian.AppendUint32(append(head, flags), stream))+body)
	}
	_, _ = io.WriteString(c, "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n")
	const settings, headers, reset = 4, 1, 3
	frame(settings, 0, 0, "\x00\x04\x00\x00\x00\x00") // the first window of every stream is 0 bytes
	const asked = 20
	for i := range uint32(asked) {
		frame(headers, 0x5, 2*i+1, "\x82\x87\x01\x01x\x04\x08/healthz") // GET https://x/healthz, and no body
	}
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	for given := 0; given < asked; {
		head := make([]byte, 9)
		if _, err := io.ReadFull(c, head); err != nil {
			t.Fatalf("%d of %d answers were let go: %v", given, asked, err)
		}
		if head[3] == reset {
			given++
		}
		if _, err := io.CopyN(io.Discard, c, int64(binary.BigEndian.Uint32(head)>>8)); err != nil {
			t.Fatal(err)
		}
	}
}
