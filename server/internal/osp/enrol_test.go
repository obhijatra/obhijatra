// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp_test

import (
	"bytes"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/osp/osptest"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func (w *world) stranger() *osptest.Client {
	w.t.Helper()
	c, err := osptest.New(w.srv.URL, w.srv.Client())
	if err != nil {
		w.t.Fatal(err)
	}
	c.Now = func() int64 { return w.clk.Now().UnixMilli() }
	return c
}

func TestEnrol(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		print := w.s.Signer().KID()
		code := w.code(w.person.ID)
		c := w.stranger()
		wantCode(t, c.Enrol(ctx, "AAAAAAAAAA", print), "code_invalid")
		// People type codes in lower case, with a hyphen and O for 0.
		typed := strings.ReplaceAll(strings.ToLower(code[:5]+"-"+code[5:]), "0", "o")
		if err := c.Enrol(ctx, typed, print); err != nil {
			t.Fatal(err)
		}
		if c.Account != w.person.ID || c.Name != w.person.Name || c.Site.ID != w.s.ID || c.Site.URL != "" || c.Site.Seal[0] != w.s.Recipients()[0] {
			t.Fatalf("%+v", c)
		}
		if n := w.count(`SELECT COUNT(*) FROM audit_log WHERE action = 'device.enrolled' AND actor_id = ? AND object_id = ?`, c.Device, w.person.ID); n != 1 {
			t.Fatal("not in the audit log")
		}

		// The answer got lost: the same device may ask again, nobody else may.
		first := c.Device
		if err := c.Enrol(ctx, typed, print); err != nil || c.Device != first {
			t.Fatal(c.Device, err)
		}
		wantCode(t, w.stranger().Enrol(ctx, code, print), "code_invalid")
		thief := w.stranger()
		thief.Record = c.Record
		wantCode(t, thief.Enrol(ctx, code, print), "code_invalid")
		w.exec(`UPDATE devices SET status = 'revoked' WHERE id = ?`, c.Device)
		wantCode(t, c.Enrol(ctx, code, print), "code_invalid")

		// A key stays with its first device, and the code is not lost by trying.
		code = w.code(w.person.ID)
		wantCode(t, c.Enrol(ctx, code, print), "key_in_use")
		if err := w.stranger().Enrol(ctx, code, print); err != nil {
			t.Fatal(err)
		}

		code = w.code(w.person.ID)
		w.clk.Add(25 * time.Hour)
		wantCode(t, w.stranger().Enrol(ctx, code, print), "code_invalid")
		code = w.code(w.person.ID)
		w.exec(`UPDATE accounts SET status = 'disabled' WHERE id = ?`, w.person.ID)
		wantCode(t, w.stranger().Enrol(ctx, code, print), "code_invalid")
	})
}

func TestOneCodeOneDevice(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		code := w.code(w.person.ID)
		var ok atomic.Int64
		var wg sync.WaitGroup
		for range 8 {
			c := w.stranger()
			wg.Go(func() {
				if err := c.Enrol(ctx, code, ""); err == nil {
					ok.Add(1)
				} else if osptest.Code(err) != "code_invalid" {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if ok.Load() != 1 {
			t.Fatalf("one code connected %d devices", ok.Load())
		}
	})
}

func TestEnrolmentMustFitTogether(t *testing.T) {
	s, clk := testkit.Open(t, "")
	w := newWorld(t, s, clk)
	code := w.code(w.person.ID)
	c, other := w.stranger(), w.stranger()
	if err := c.Meet(ctx, ""); err != nil {
		t.Fatal(err)
	}
	// good is a sound enrolment; each case spoils one thing.
	good := func(change func(signed, body m)) []byte {
		signed := m{"v": 1, "site": w.s.ID, "code": code, "request_kid": c.Request.KID(), "record_jwk": c.Record.JWK()}
		body := m{"code": code, "request_jwk": c.Request.JWK(), "device": m{"platform": "web"}}
		change(signed, body)
		if body["enrolment"] == nil {
			e, err := c.Record.Sign(crypto.KindEnrol, signed)
			if err != nil {
				t.Fatal(err)
			}
			body["enrolment"] = e
		}
		return seal(t, []byte(store.JSON(body)), c.Site.Seal...)
	}
	none := func(_, _ m) {}
	for name, x := range map[string]struct {
		body []byte
		code string
	}{
		"not sealed":            {[]byte(`{"code":"` + code + `"}`), "json_invalid"},
		"sealed to nobody here": {seal(t, []byte(`{}`), otherSealer(t)), "cannot_open"},
		"not an age file":       {[]byte(`{"sealed":"` + strings.Repeat("A", 100) + `"}`), "cannot_open"},
		"damaged":               {bytes.Replace(good(none), []byte(`"}`), []byte(`AAAA"}`), 1), "cannot_open"},
		"not base64url":         {[]byte(`{"sealed":"a+b"}`), "json_invalid"},
		"not JSON inside":       {seal(t, []byte("x"), c.Site.Seal...), "json_invalid"},
		"zero character inside": {seal(t, []byte(`{"code":"\u0000"}`), c.Site.Seal...), "json_invalid"},
	} {
		if _, err := c.Do(ctx, "POST", "/osp/v1/enrol", x.body, nil); osptest.Code(err) != x.code {
			t.Errorf("%s: %v, want %s", name, err, x.code)
		}
	}
	for name, x := range map[string]struct {
		change func(signed, body m)
		code   string
	}{
		"record key of someone else":  {func(signed, _ m) { signed["record_jwk"] = other.Record.JWK() }, "bad_signature"},
		"signed for another device":   {func(signed, _ m) { signed["request_kid"] = other.Request.KID() }, "bad_signature"},
		"signed for another server":   {func(signed, _ m) { signed["site"] = c.Request.KID() }, "bad_signature"},
		"signed for a later version":  {func(signed, _ m) { signed["v"] = 2 }, "bad_signature"},
		"signed for another code":     {func(signed, _ m) { signed["code"] = "AAAAAAAAAA" }, "bad_signature"},
		"request key of someone else": {func(_, body m) { body["request_jwk"] = other.Request.JWK() }, "bad_signature"},
		"key not on the curve": {func(_, body m) {
			k := c.Request.JWK()
			k.Y = k.X
			body["request_jwk"] = k
		}, "bad_signature"},
		"no enrolment":     {func(_, body m) { body["enrolment"] = "x" }, "bad_signature"},
		"unknown platform": {func(_, body m) { body["device"] = m{"platform": "<b>"} }, "json_invalid"},
		"too large":        {func(_, body m) { body["device"] = m{"platform": "web", "os": strings.Repeat("x", 40<<10)} }, "too_large"},
	} {
		_, err := c.Do(ctx, "POST", "/osp/v1/enrol", good(x.change), nil)
		if osptest.Code(err) != x.code {
			t.Errorf("%s: %v, want %s", name, err, x.code)
		}
	}
	// None of that has spent the code. Long and odd texts are cut and cleaned.
	_, err := c.Do(ctx, "POST", "/osp/v1/enrol", good(func(_, body m) {
		body["device"] = m{"platform": "android", "os": "Android 13", "model": "A\t phone\n" + strings.Repeat("\u0995", 200)}
	}), nil)
	if err != nil {
		t.Fatal(err)
	}
	var d store.Device
	w.write(func(t *store.Tx) (err error) { d, err = t.DeviceByKey(c.Request.KID()); return err })
	if d.Platform != "android" || d.OS != "Android 13" || !strings.HasPrefix(d.Model, "A phone\u0995") || len([]rune(d.Model)) != 100 {
		t.Fatalf("%+v", d)
	}
}

func seal(t *testing.T, plain []byte, to ...string) []byte {
	t.Helper()
	b, err := osptest.Seal(plain, to)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func otherSealer(t *testing.T) string {
	t.Helper()
	k, err := crypto.NewSealer()
	if err != nil {
		t.Fatal(err)
	}
	return k.Recipient()
}

// The same signed request again, from someone who listens on the way, gets nothing.
func TestEnrolmentCannotBeReplayed(t *testing.T) {
	s, clk := testkit.Open(t, "")
	w := newWorld(t, s, clk)
	c := w.stranger()
	if err := c.Meet(ctx, ""); err != nil {
		t.Fatal(err)
	}
	body, err := c.SealEnrolment(w.code(w.person.ID))
	if err != nil {
		t.Fatal(err)
	}
	signed, err := c.Sign("POST", "/osp/v1/enrol", id.Token(16), body)
	if err != nil {
		t.Fatal(err)
	}
	if status, code, _ := w.raw("POST", "/osp/v1/enrol", signed, body); status != 200 {
		t.Fatal(status, code)
	}
	if status, code, _ := w.raw("POST", "/osp/v1/enrol", signed, body); status != 401 || code != "nonce_expired" {
		t.Fatal(status, code)
	}
}

func TestGuessingCodesIsSlow(t *testing.T) {
	s, clk := testkit.Open(t, "")
	w := newWorld(t, s, clk)
	w.slow.Store(true)
	print := s.Signer().KID()
	// Many devices from one office are not held up, because their codes are right.
	for range 30 {
		if err := w.stranger().Enrol(ctx, w.code(w.person.ID), print); err != nil {
			t.Fatal(err)
		}
	}
	code := w.code(w.person.ID)
	c := w.stranger()
	for range 20 {
		wantCode(t, c.Enrol(ctx, "AAAAAAAAAA", print), "code_invalid")
	}
	wantCode(t, c.Enrol(ctx, code, print), "too_many_attempts")
	clk.Add(time.Minute)
	if err := c.Enrol(ctx, code, print); err != nil {
		t.Fatal(err)
	}
}
