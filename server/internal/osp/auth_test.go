// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/osp/osptest"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// raw sends a request exactly as given and returns the status, the problem code and the headers.
func (w *world) raw(method, path, signed string, body []byte) (int, string, http.Header) {
	w.t.Helper()
	r, err := http.NewRequestWithContext(ctx, method, w.srv.URL+path, bytes.NewReader(body))
	if err != nil {
		w.t.Fatal(err)
	}
	if signed != "" {
		r.Header.Set("Obhijatra-Request", signed)
	}
	res, err := w.srv.Client().Do(r)
	if err != nil {
		w.t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		w.t.Fatal(err)
	}
	var p struct{ Code string }
	if res.StatusCode >= 400 {
		if err := json.Unmarshal(b, &p); err != nil {
			w.t.Fatalf("not a problem document: %s", b)
		}
	}
	return res.StatusCode, p.Code, res.Header
}

func TestHello(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	res, err := w.srv.Client().Get(w.srv.URL + "/osp/v1/hello")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	var h struct {
		OSP               []int
		Site, Name, Nonce string
		Fingerprints      []string
		Time              int64
	}
	if err := json.Unmarshal(b, &h); err != nil {
		t.Fatal(err)
	}
	if len(b) > 1024 || h.OSP[0] != 1 || h.Site != s.ID || !slices.Equal(h.Fingerprints, []string{s.Signer().KID()}) || h.Nonce == "" || h.Time == 0 {
		t.Fatalf("%s", b)
	}
	if res.Header.Get("Obhijatra-Nonce") == "" || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatal(res.Header)
	}
	if status, code, _ := w.raw("GET", "/osp/v1/other", "", nil); status != 404 || code != "not_found" {
		t.Fatal(status, code)
	}
	if status, code, _ := w.raw("DELETE", "/osp/v1/hello", "", nil); status != 404 || code != "not_found" {
		t.Fatal(status, code)
	}
}

func TestSiteDescribesItself(t *testing.T) {
	s, clk := testkit.Open(t, "")
	w := newWorld(t, s, clk)
	c := w.stranger()
	if err := c.Meet(ctx, s.Signer().KID()); err != nil {
		t.Fatal(err)
	}
	// Nobody has set an address, and the one a request came in on is never signed.
	if c.Site.ID != s.ID || c.Site.URL != "" || c.Site.Seal[0] != s.Recipients()[0] || c.Site.IAT == 0 {
		t.Fatalf("%+v", c.Site)
	}
	testkit.Settings(t, s, func(n *site.Settings) { n.URL = "https://survey.example.org" })
	if err := c.Meet(ctx, s.Signer().KID()); err != nil || c.Site.URL != "https://survey.example.org" {
		t.Fatal(c.Site.URL, err)
	}
	if err := c.Meet(ctx, id.Token(32)); err == nil {
		t.Fatal("another server was taken for this one")
	}
}

// Devices hear of a new address whether it was set on the website or with an option, and the server knows
// where a browser was connected.
func TestDevicesHearOfANewAddress(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		if d := w.deviceRow(c.Device); "http://"+d.Host != w.srv.URL {
			t.Fatal(d.Host)
		}
		var o osptest.Copy
		w.sync(c, &o)
		hears := func(want string) {
			t.Helper()
			delete(o.Objects, "site/"+w.s.ID)
			w.sync(c, &o)
			if o.Resets != 1 || c.Site.URL != want {
				t.Fatalf("the device knows the address %q, want %q", c.Site.URL, want)
			}
			if told := o.Objects["site/"+w.s.ID] != nil; !told {
				t.Fatal("not told")
			}
		}
		testkit.Settings(t, w.s, func(n *site.Settings) { n.URL = "https://survey.example.org" })
		hears("https://survey.example.org")
		testkit.Settings(t, w.s, func(n *site.Settings) { n.URL = "" })
		hears("")
		w.s.Config.PublicURL = "https://other.example.org:8443"
		w.restart()
		c.Base = w.srv.URL
		hears("https://other.example.org:8443")
		if d := w.deviceRow(w.device(w.person.ID).Device); d.Host != "other.example.org:8443" {
			t.Fatal(d.Host)
		}
		// The next start has nothing new to say.
		w.restart()
		c.Base = w.srv.URL
		p, err := c.Pull(ctx, o.Cursor, 0)
		if err != nil || len(p.Items) != 0 {
			t.Fatal(p.Items, err)
		}
	})
}

func TestSignedRequests(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		other := w.device(w.person.ID)
		stranger, err := osptest.New(w.srv.URL, w.srv.Client())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := stranger.Hello(ctx); err != nil {
			t.Fatal(err)
		}
		body := []byte(`{"unsent":1}`)
		const path = "/osp/v1/checkin"
		sign := func(c *osptest.Client, method, url string, b []byte) string {
			m, err := c.Sign(method, url, id.Token(16), b)
			if err != nil {
				t.Fatal(err)
			}
			return m
		}
		claims := func(kind string, change func(map[string]any)) string {
			var good map[string]any
			if err := crypto.Verify(sign(c, "POST", path, body), crypto.KindRequest, c.Request.JWK(), &good); err != nil {
				t.Fatal(err)
			}
			change(good)
			m, err := c.Request.Sign(kind, good)
			if err != nil {
				t.Fatal(err)
			}
			return m
		}
		none := func(map[string]any) {}
		for name, x := range map[string]struct {
			signed string
			body   []byte
			code   string
		}{
			"good":                         {sign(c, "POST", path, body), body, ""},
			"unsigned":                     {"", body, "bad_signature"},
			"not a message":                {"a.b.c", body, "bad_signature"},
			"another method":               {sign(c, "GET", path, body), body, "bad_signature"},
			"another path":                 {sign(c, "POST", "/osp/v1/packages", body), body, "bad_signature"},
			"another query":                {sign(c, "POST", path+"?x=1", body), body, "bad_signature"},
			"another body":                 {sign(c, "POST", path, body), []byte(`{"unsent":2}`), "bad_signature"},
			"body not signed":              {sign(c, "POST", path, nil), body, "bad_signature"},
			"body missing":                 {sign(c, "POST", path, body), nil, "bad_signature"},
			"for another server":           {claims(crypto.KindRequest, func(m map[string]any) { m["s"] = id.New() }), body, "bad_signature"},
			"for no server":                {claims(crypto.KindRequest, func(m map[string]any) { delete(m, "s") }), body, "bad_signature"},
			"another kind":                 {claims(crypto.KindPackage, none), body, "bad_signature"},
			"short request number":         {claims(crypto.KindRequest, func(m map[string]any) { m["j"] = "abc" }), body, "bad_signature"},
			"no request number":            {claims(crypto.KindRequest, func(m map[string]any) { delete(m, "j") }), body, "bad_signature"},
			"field in another case":        {claims(crypto.KindRequest, func(m map[string]any) { m["U"] = m["u"]; delete(m, "u") }), body, "bad_signature"},
			"made-up nonce":                {claims(crypto.KindRequest, func(m map[string]any) { m["n"] = id.Token(24) }), body, "nonce_expired"},
			"no nonce":                     {claims(crypto.KindRequest, func(m map[string]any) { delete(m, "n") }), body, "nonce_expired"},
			"never enrolled":               {sign(stranger, "POST", path, body), body, "unknown_device"},
			"far too long":                 {strings.Repeat("a", 40<<10), body, "bad_signature"},
			"good, time far in the future": {claims(crypto.KindRequest, func(m map[string]any) { m["t"] = int64(1) << 60 }), body, ""},
		} {
			status, code, h := w.raw("POST", path, x.signed, x.body)
			if code != x.code || x.code != "" && status != 401 || h.Get("Obhijatra-Nonce") == "" {
				t.Errorf("%s: %d %q, want %q", name, status, code, x.code)
			}
		}
		// The record key is no request key.
		m, err := c.Record.Sign(crypto.KindRequest, map[string]any{"s": w.s.ID, "m": "POST", "u": path, "n": "", "j": id.Token(16), "t": 1})
		if err != nil {
			t.Fatal(err)
		}
		if _, code, _ := w.raw("POST", path, m, nil); code != "unknown_device" {
			t.Error("record key:", code)
		}

		// The same request twice, at once and later.
		again := sign(c, "POST", path, body)
		if status, _, _ := w.raw("POST", path, again, body); status != 204 {
			t.Fatal(status)
		}
		if _, code, _ := w.raw("POST", path, again, body); code != "nonce_expired" {
			t.Error("replayed:", code)
		}
		// The client recovers from an old nonce by itself.
		w.clk.Add(11 * time.Minute)
		if _, code, _ := w.raw("POST", path, sign(c, "POST", path, body), body); code != "nonce_expired" {
			t.Error("old nonce:", code)
		}
		if err := c.CheckIn(ctx, map[string]int{"unsent": 1}); err != nil {
			t.Error(err)
		}

		// A captured request is worthless after a restart too, although the used numbers are forgotten.
		again = sign(c, "POST", path, body)
		if status, _, _ := w.raw("POST", path, again, body); status != 204 {
			t.Fatal(status)
		}
		w.restart()
		if _, code, _ := w.raw("POST", path, again, body); code != "nonce_expired" {
			t.Error("replayed after a restart:", code)
		}

		// Cut off, and switched off.
		w.exec(`UPDATE devices SET status = 'revoked' WHERE id = ?`, c.Device)
		c.Base, other.Base = w.srv.URL, w.srv.URL
		w.exec(`UPDATE accounts SET status = 'disabled' WHERE id = ?`, w.person.ID)
		for _, get := range []string{"/osp/v1/pull", "/osp/v1/blobs/" + crypto.Hex(body)} {
			_, err := c.Do(ctx, "GET", get, nil, nil)
			wantCode(t, err, "device_revoked")
			_, err = other.Do(ctx, "GET", get, nil, nil)
			wantCode(t, err, "account_disabled")
		}
	})
}

func TestClockSkewIsToldAndKept(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		skew := (72 * time.Hour).Milliseconds()
		c.Now = func() int64 { return w.clk.Now().UnixMilli() - skew }
		res, err := c.Do(ctx, "GET", "/osp/v1/pull", nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, err := strconv.ParseInt(res.Header.Get("Obhijatra-Clock-Skew"), 10, 64)
		if err != nil || got > -skew+1000 || got < -skew-1000 {
			t.Fatal(got, err)
		}
		var d store.Device
		w.write(func(t *store.Tx) (err error) { d, err = t.Device(c.Device); return err })
		if d.ClockSkew != got || d.LastSeenAt == 0 {
			t.Fatalf("%+v", d)
		}
		c.Now = func() int64 { return w.clk.Now().UnixMilli() - (24 * time.Hour).Milliseconds() }
		if res, err = c.Do(ctx, "GET", "/osp/v1/pull", nil, nil); err != nil || res.Header.Get("Obhijatra-Clock-Skew") != "" {
			t.Fatal("told about a small difference", err)
		}
		// Errors tell it too, or an app that only meets errors would never show it.
		c.Now = func() int64 { return 0 }
		_, err = c.Do(ctx, "GET", "/osp/v1/pull?limit=0", nil, nil)
		var p osptest.Problem
		if !errors.As(err, &p) || p.Code != "limit_invalid" || p.Header.Get("Obhijatra-Clock-Skew") == "" {
			t.Fatal(err)
		}
	})
}

func TestSpeedLimits(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	d, other := w.device(w.person.ID), w.device(w.person.ID)
	w.slow.Store(true)
	slowed := 0
	for range 80 {
		if err := d.CheckIn(ctx, map[string]int{}); err != nil {
			wantCode(t, err, "too_fast")
			slowed++
		}
	}
	if slowed < 15 || slowed > 25 {
		t.Fatalf("%d of 80 requests were slowed down, want about 20", slowed)
	}
	if err := other.CheckIn(ctx, map[string]int{}); err != nil {
		t.Fatal("another device had to wait:", err)
	}
	// Somebody who keeps guessing has to wait, and is told how long.
	for range 400 {
		status, code, h := w.raw("GET", "/osp/v1/pull", "a.b.c", nil)
		if code == "too_fast" {
			if status != 429 || h.Get("Retry-After") == "" {
				t.Fatal(status, h)
			}
			return
		}
	}
	t.Fatal("bad signatures can be sent without end")
}

func TestBodiesAreLimited(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	d := w.device(w.person.ID)
	_, err := d.Do(ctx, "POST", "/osp/v1/checkin", bytes.Repeat([]byte(" "), 65<<10), nil)
	wantCode(t, err, "too_large")
	_, err = d.Do(ctx, "POST", "/osp/v1/packages", bytes.Repeat([]byte(" "), 2<<20+1), nil)
	wantCode(t, err, "too_large")
	for _, body := range []string{"", "x", "[]", "null", `{"app":"\u0000"}`, "{\"app\":\"\xff\"}", `{"commands":[{"id":"a\u0000b","result":"done"}]}`, `{"unsent":"1"}`, `{"unsent":1,"unsent":1}`, `{"unsent":-1}`, `{} {}`, `{"unsent":1.5}`} {
		_, err := d.Do(ctx, "POST", "/osp/v1/checkin", []byte(body), nil)
		if osptest.Code(err) != "json_invalid" {
			t.Errorf("%q: %v", body, err)
		}
	}
}

// Text that the database cannot hold must never become a fault of the server.
func TestTextNobodyCanStore(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		sha := crypto.Hex([]byte("x"))
		for _, x := range []struct{ method, path, code string }{
			{"GET", "/osp/v1/blobs/%00", "not_found"},
			{"GET", "/osp/v1/blobs/%ff", "not_found"},
			{"GET", "/osp/v1/pull?limit=%00", "limit_invalid"},
			{"GET", "/osp/v1/pull?cursor=%00", ""},
			{"GET", "/osp/v1/pull?cursor=%ff%fe", ""},
			{"PATCH", "/osp/v1/packages/%00/blobs/" + sha, "not_found"},
			{"PATCH", "/osp/v1/packages/" + id.New() + "/blobs/%ff", "not_found"},
		} {
			if _, err := c.Do(ctx, x.method, x.path, nil, nil); osptest.Code(err) != x.code || x.code == "" && err != nil {
				t.Errorf("%s %s: %v", x.method, x.path, err)
			}
		}
		// The ID of a key is looked up before the signature can be checked.
		head := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"ES256","kid":"a\u0000b","typ":"obhijatra-request+jws"}`))
		if status, code, _ := w.raw("GET", "/osp/v1/pull", head+".e30."+strings.Repeat("A", 86), nil); status != 401 || code != "bad_signature" {
			t.Error(status, code)
		}
	})
}
