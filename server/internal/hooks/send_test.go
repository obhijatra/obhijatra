// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package hooks

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

var ctx = context.Background()

// inside is the name by which the tests reach the programs that stand in for the other side.
const inside = "inside.example"

// message is what another program received.
type message struct {
	method, host, path, body string
	header                   http.Header
}

// receiver is another program.
type receiver struct {
	*httptest.Server
	mu  sync.Mutex
	got []message
	// answer, if it is not nil, answers a message; otherwise it is 204.
	answer http.HandlerFunc
}

func receive(t *testing.T, answer http.HandlerFunc) *receiver {
	r := prepare(answer)
	r.Start()
	t.Cleanup(r.Close)
	return r
}

func prepare(answer http.HandlerFunc) *receiver {
	r := &receiver{answer: answer}
	r.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		b, _ := io.ReadAll(q.Body)
		r.mu.Lock()
		r.got = append(r.got, message{q.Method, q.Host, q.RequestURI, string(b), q.Header})
		answer := r.answer
		r.mu.Unlock()
		if answer == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		answer(w, q)
	}))
	r.Config.ErrorLog = log.New(io.Discard, "", 0)
	return r
}

func (r *receiver) messages() []message {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.got)
}

func (r *receiver) answers(answer http.HandlerFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.answer = answer
}

// at is the address of the receiver under a name.
func (r *receiver) at(host, path string) string {
	u, _ := url.Parse(r.URL)
	return u.Scheme + "://" + net.JoinHostPort(host, u.Port()) + path
}

func status(code int, text string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
		_, _ = io.WriteString(w, text)
	}
}

// opened is a service that may reach the receivers of a test by the name inside.
func opened(t *testing.T, s *site.Site) *Service {
	t.Helper()
	testkit.Settings(t, s, func(n *site.Settings) { n.Outside.HookHosts = []string{inside} })
	h := New(s)
	h.Lookup = names(map[string][]string{inside: {"127.0.0.1"}, "outside.example": {"127.0.0.1"}})
	h.patience = 5 * time.Second
	return h
}

func letterTo(t *testing.T, address string) letter {
	t.Helper()
	u, err := readAddress(address)
	if err != nil {
		t.Fatal(err)
	}
	return letter{to: u, id: "01a2ce90-0000-7000-8000-000000000002", content: []byte(`{"type":"test"}`), secrets: []secret{{Key: bytes.Repeat([]byte{7}, 32)}}}
}

func TestSendingAMessage(t *testing.T) {
	proxy := receive(t, nil)
	for _, v := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy"} {
		t.Setenv(v, proxy.URL)
	}
	s, c := testkit.Open(t, "")
	h := opened(t, s)
	r := receive(t, func(w http.ResponseWriter, _ *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "seen", Value: "1"})
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, " thank you\n")
	})
	l := letterTo(t, r.at(inside, "/in/here?key=1&b=%2F"))
	l.headers = []Header{{"X-Password", "open sesame"}, {"Authorization", "Bearer abc"}}
	for range 2 {
		got := h.post(ctx, l)
		if got.status != 202 || got.answer != "thank you" || got.problem != "" || got.took <= 0 {
			t.Fatalf("%+v", got)
		}
	}
	at := strconv.FormatInt(c.Now().Unix(), 10)
	want := http.Header{
		"Content-Type": {"application/json"}, "User-Agent": {"Obhijatra-Webhook/1"}, "Content-Length": {"15"}, "X-Password": {"open sesame"}, "Authorization": {"Bearer abc"},
		"Connection": {"close"}, "Webhook-Id": {l.id}, "Webhook-Timestamp": {at}, "Webhook-Signature": {signature(t, l.secrets[0].text(), l.id, at, `{"type":"test"}`)},
	}
	all := r.messages()
	for _, m := range all {
		if m.method != "POST" || m.path != "/in/here?key=1&b=%2F" || m.body != `{"type":"test"}` || m.host != strings.TrimPrefix(r.at(inside, ""), "http://") {
			t.Errorf("%+v", m)
		}
		for name, v := range m.header {
			if !slices.Equal(v, want[name]) {
				t.Errorf("%s: %q, want %q", name, v, want[name])
			}
		}
		if len(m.header) != len(want) {
			t.Errorf("headers: %v", m.header)
		}
	}
	if len(all) != 2 || len(proxy.messages()) != 0 {
		t.Errorf("%d messages, %d over a proxy", len(all), len(proxy.messages()))
	}
}

func TestARedirectIsNotFollowed(t *testing.T) {
	s, _ := testkit.Open(t, "")
	h := opened(t, s)
	other := receive(t, nil)
	for _, code := range []int{301, 302, 303, 307, 308} {
		r := receive(t, func(w http.ResponseWriter, q *http.Request) { http.Redirect(w, q, other.at(inside, "/"), code) })
		if got := h.post(ctx, letterTo(t, r.at(inside, "/"))); got.status != code || got.ok() || got.unreachable() {
			t.Errorf("%d: %+v", code, got)
		}
	}
	if n := len(other.messages()); n != 0 {
		t.Errorf("%d messages went to where the redirect said", n)
	}
}

func TestAnswersThatTakeTooLongOrHaveNoEnd(t *testing.T) {
	s, _ := testkit.Open(t, "")
	h := opened(t, s)
	h.patience, h.textWait = 2*time.Second, 200*time.Millisecond
	gone := func(q *http.Request) { <-q.Context().Done() }
	flush := func(w http.ResponseWriter) { w.(http.Flusher).Flush() }
	for name, x := range map[string]struct {
		answer  http.HandlerFunc
		status  int
		problem string
		starts  string
		quick   bool
	}{
		"no answer": {func(_ http.ResponseWriter, q *http.Request) { gone(q) }, 0, noTime, "", false},
		"the text stops": {func(w http.ResponseWriter, q *http.Request) {
			_, _ = io.WriteString(w, "so far")
			flush(w)
			gone(q)
		}, 200, "", "so far", true},
		"a text without end": {func(w http.ResponseWriter, q *http.Request) {
			for q.Context().Err() == nil {
				_, _ = io.WriteString(w, strings.Repeat("ab", 500))
			}
		}, 200, "", "abab", true},
		"headers without end": {func(w http.ResponseWriter, _ *http.Request) {
			for i := range 100 {
				w.Header().Set("X-"+strconv.Itoa(i), strings.Repeat("a", 1000))
			}
		}, 0, noConnection, "", true},
		"early hints without end": {func(w http.ResponseWriter, q *http.Request) {
			for q.Context().Err() == nil {
				w.WriteHeader(http.StatusEarlyHints)
			}
		}, 0, "", "", false},
	} {
		t.Run(name, func(t *testing.T) {
			r := receive(t, x.answer)
			began := time.Now()
			got := h.post(ctx, letterTo(t, r.at(inside, "/")))
			if x.problem == "" && x.status == 0 {
				x.problem = got.problem // either reason will do; it must come to an end
			}
			if got.status != x.status || got.problem != x.problem || !strings.HasPrefix(got.answer, x.starts) || utf8.RuneCountInString(got.answer) > answerMost {
				t.Errorf("%+v", got)
			}
			if took := time.Since(began); took > testkit.Allowed(5*time.Second) || x.quick && took >= h.patience && testkit.Allowed(1) == 1 {
				t.Errorf("took %v", took)
			}
		})
	}
}

func TestWhyNoAnswerCame(t *testing.T) {
	s, _ := testkit.Open(t, "")
	h := opened(t, s)
	h.Lookup = names(map[string][]string{inside: {"127.0.0.1"}, "example.com": {"127.0.0.1"}, "outside.example": {"127.0.0.1"}})
	testkit.Settings(t, s, func(n *site.Settings) { n.Outside.HookHosts = []string{inside, "example.com", "nowhere.example"} })

	plain := receive(t, nil)
	secure := prepare(nil)
	secure.StartTLS()
	t.Cleanup(secure.Close)
	old := prepare(nil)
	old.TLS = &tls.Config{MaxVersion: tls.VersionTLS11, MinVersion: tls.VersionTLS10} //nolint:gosec // the other side is out of date
	old.StartTLS()
	t.Cleanup(old.Close)
	closed := prepare(nil)
	closed.Start()
	closed.Close()
	breaks := receive(t, func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })

	known := x509.NewCertPool()
	known.AddCert(secure.Certificate())
	for _, x := range []struct {
		name, address string
		trust         *tls.Config
		want          string
	}{
		{"everything is fine", secure.at("example.com", "/"), &tls.Config{RootCAs: known}, ""},
		{"a certificate that nobody knows", secure.at("example.com", "/"), nil, noCertificate},
		{"a certificate for another name", secure.at(inside, "/"), &tls.Config{RootCAs: known}, noCertificate},
		{"no certificate at all", strings.Replace(plain.at(inside, "/"), "http:", "https:", 1), nil, noCertificate},
		{"encryption from long ago", old.at("example.com", "/"), &tls.Config{RootCAs: known}, noCertificate},
		{"nobody listens", closed.at(inside, "/"), nil, noConnection},
		{"it hangs up", breaks.at(inside, "/"), nil, noConnection},
		{"a name that nobody has", plain.at("nowhere.example", "/"), nil, "hook_name"},
		{"a computer inside the network that nobody has opened", plain.at("outside.example", "/"), nil, "hook_inside"},
		{"its address", plain.at("127.0.0.1", "/"), nil, "hook_inside"},
		{"its address, securely", secure.at("127.0.0.1", "/"), &tls.Config{RootCAs: known}, "hook_inside"},
	} {
		h.trust = x.trust
		got := h.post(ctx, letterTo(t, x.address))
		if got.problem != x.want || (got.status == 204) != (x.want == "") || got.answer != "" {
			t.Errorf("%s: %+v, want %q", x.name, got, x.want)
		}
	}
	if n := len(plain.messages()) + len(old.messages()); n != 0 {
		t.Errorf("%d messages went where they must not go", n)
	}
	if n := len(secure.messages()); n != 1 {
		t.Errorf("%d messages arrived securely", n)
	}
}

// A container can lack the list of those who vouch for certificates. Then none is good, and the other side is not to
// blame.
func TestAServerThatKnowsNobody(t *testing.T) {
	s, _ := testkit.Open(t, "")
	h := opened(t, s)
	secure := prepare(nil)
	secure.StartTLS()
	t.Cleanup(secure.Close)
	l := letterTo(t, secure.at(inside, "/"))
	for knows, want := range map[bool]string{true: noCertificate, false: noAuthorities} {
		h.authorities = func() bool { return knows }
		if got := h.post(ctx, l); got.problem != want {
			t.Errorf("%v: %+v", knows, got)
		}
	}
	if !hasAuthorities() {
		t.Error("this computer knows nobody")
	}
}

// Whoever owns a name can give it another address after the webhook was saved, also one inside our network.
func TestANameThatMovesInside(t *testing.T) {
	s, _ := testkit.Open(t, "")
	h := opened(t, s)
	r := receive(t, nil)
	now := "8.8.8.8"
	h.Lookup = func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr(now)}, nil
	}
	l := letterTo(t, strings.Replace(r.at("moving.example", "/"), "http:", "https:", 1))
	if err := h.mayGoTo(ctx, l.to); err != nil {
		t.Fatal(err)
	}
	for _, now = range []string{"127.0.0.1", "::1", "::ffff:127.0.0.1", "169.254.169.254", "fe80::1", "0.0.0.0", "10.0.0.1"} {
		got := h.post(ctx, l)
		if got.problem == noConnection && strings.Contains(now, ":") {
			continue // this computer has no IPv6, and says so before anybody asks; TestTheLastCheck has these too
		}
		if got.problem != "hook_inside" {
			t.Errorf("%s: %+v", now, got)
		}
	}
	// A computer that an administrator has opened, until they close it again.
	l = letterTo(t, r.at(inside, "/"))
	now = "127.0.0.1"
	if got := h.post(ctx, l); got.status != 204 {
		t.Errorf("open: %+v", got)
	}
	now = "169.254.169.254"
	if got := h.post(ctx, l); got.problem != "hook_inside" {
		t.Errorf("open, but on this cable: %+v", got)
	}
	now = "127.0.0.1"
	testkit.Settings(t, s, func(n *site.Settings) { n.Outside.HookHosts = []string{} })
	if got := h.post(ctx, l); got.problem != "hook_inside" {
		t.Errorf("closed: %+v", got)
	}
	if n := len(r.messages()); n != 1 {
		t.Errorf("%d messages arrived", n)
	}
}

// What counts is the address that the system is about to connect to.
func TestTheLastCheck(t *testing.T) {
	to := letterTo(t, "https://example.org").to
	check := guardFor([]string{"10.0.0.0/8", "::/0"}).control(to)
	for address, want := range map[string]error{
		"8.8.8.8:443": nil, "[2606:4700::1]:443": nil, "10.1.2.3:443": nil, "127.0.0.1:443": errInside, "169.254.169.254:443": errInside, "[::1]:443": nil,
		"[fe80::1%eth0]:443": errInside, "[::ffff:127.0.0.1]:443": errInside, "": errInside, "example.org:443": errInside,
	} {
		if err := check("tcp", address, nil); err != want { //nolint:errorlint // it is never wrapped
			t.Errorf("%q: %v", address, err)
		}
	}
}

// The first address of a name may be out of order.
func TestTheNextAddressOfAName(t *testing.T) {
	s, _ := testkit.Open(t, "")
	h := opened(t, s)
	r := receive(t, nil) // listens at 127.0.0.1 only
	h.Lookup = names(map[string][]string{inside: {"127.0.0.2", "127.0.0.1"}})
	if got := h.post(ctx, letterTo(t, r.at(inside, "/"))); got.status != 204 {
		t.Errorf("%+v", got)
	}
}

func TestReadableAnswers(t *testing.T) {
	for _, x := range []struct{ in, want string }{
		{"", ""}, {"ok\r\n", "ok"}, {"a\tb\nc", "a\tb\nc"}, {"a\x00b\x1b[31m\u0085", "ab[31m"}, {"পেয়েছি", "পেয়েছি"}, {"\xff\xfeok", "\uFFFDok"},
		{strings.Repeat("ক", 1500), strings.Repeat("ক", 1000)},
	} {
		if got := readable([]byte(x.in)); got != x.want {
			t.Errorf("%.20q: %.40q, want %.40q", x.in, got, x.want)
		}
	}
}
