// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/osp/osptest"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// changeKey does what the operator's command does: it opens the same data beside the running server.
func (w *world) changeKey(stolen bool) site.KeyChange {
	w.t.Helper()
	s, err := site.Open(ctx, w.s.Config)
	if err != nil {
		w.t.Fatal(err)
	}
	defer s.Close()
	out, err := s.ChangeSigningKey(ctx, stolen)
	if err != nil {
		w.t.Fatal(err)
	}
	return out
}

// fingerprints are the keys the running server says it signs with.
func (w *world) fingerprints() (out []string) {
	w.t.Helper()
	h, err := w.stranger().Hello(ctx)
	if err != nil {
		w.t.Fatal(err)
	}
	for _, f := range h["fingerprints"].([]any) {
		out = append(out, f.(string))
	}
	return out
}

func trusts(c *osptest.Client) (out []string) {
	out = []string{c.Site.JWK.Thumbprint()}
	if c.Site.NextJWK != nil {
		out = append(out, c.Site.NextJWK.Thumbprint())
	}
	return out
}

func signedBy(t *testing.T, receipt string) string {
	t.Helper()
	kid, err := crypto.KIDOf(receipt, crypto.KindReceipt)
	if err != nil {
		t.Fatal(err)
	}
	return kid
}

// The server changes its key while phones are out in the field. Each hears of the new key in a message
// signed with the one it knows, whenever it comes back, and nothing is signed with the new one before.
func TestChangeOfTheSigningKey(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c, away, cut := w.device(w.person.ID), w.device(w.person.ID), w.device(w.person.ID)
		var o, oAway osptest.Copy
		w.sync(c, &o)
		w.sync(away, &oAway)
		sent := w.pack(c, w.record("Rina"))
		before := w.push(c, sent, "accepted")
		unused, typed := w.code(w.person.ID), w.stranger()
		if err := typed.Meet(ctx, ""); err != nil {
			t.Fatal(err)
		}

		change := w.changeKey(false)
		old, next := change.Old, change.New
		if old != trusts(c)[0] || next == old || change.Devices != 3 || !slices.Equal(change.Codes, []string{w.person.Name}) {
			t.Fatalf("%+v", change)
		}
		if got := w.fingerprints(); !slices.Equal(got, []string{next, old}) {
			t.Fatal(got)
		}
		// Whoever connects now gets the new key, and no code from before.
		wantCode(t, typed.Enrol(ctx, unused, ""), "code_invalid")
		fresh := w.stranger()
		if err := fresh.Enrol(ctx, w.code(w.person.ID), next); err != nil {
			t.Fatal(err)
		}
		if err := w.stranger().Meet(ctx, old); err == nil {
			t.Fatal("the server still describes itself with the old key")
		}

		// receipts returns who signs the receipt of a new record, and of the one from before.
		receipts := func(c *osptest.Client) (out []string) {
			t.Helper()
			p := w.pack(c, w.record("Someone"))
			for _, x := range []osptest.Package{p, p, sent} {
				if x.Manifest.Device != c.Device {
					continue
				}
				rs, err := c.Offer(ctx, true, x)
				if err != nil {
					t.Fatal(err)
				}
				r, err := c.ReadReceipt(x, rs[0].Receipt)
				if err != nil {
					t.Fatal(err)
				}
				if x.Manifest.Package == sent.Manifest.Package && r != before {
					t.Fatalf("%+v, before %+v", r, before)
				}
				out = append(out, signedBy(t, rs[0].Receipt))
			}
			return slices.Compact(out)
		}
		if got := receipts(c); !slices.Equal(got, []string{old}) || !slices.Equal(trusts(c), []string{old}) {
			t.Fatal(got, trusts(c))
		}
		// The first page after the change is signed with the old key and names the new one.
		p, err := c.Pull(ctx, o.Cursor, 0)
		if err != nil || !slices.Equal(trusts(c), []string{old, next}) {
			t.Fatal(trusts(c), err)
		}
		if got := receipts(c); !slices.Equal(got, []string{old}) {
			t.Fatal(got)
		}
		// The app was closed before it had saved that page: it asks from where it was, and hears it again.
		if p, err = c.Pull(ctx, o.Cursor, 0); err != nil || !slices.Equal(trusts(c), []string{old, next}) {
			t.Fatal(trusts(c), err)
		}
		if err := o.Apply(p); err != nil {
			t.Fatal(err)
		}
		// It asks for the page after that, so it has the new key. The answer is lost, and the receipts are
		// signed with the new key all the same.
		if _, err := c.Do(ctx, "GET", "/osp/v1/pull?cursor="+o.Cursor, nil, nil); err != nil {
			t.Fatal(err)
		}
		if got := receipts(c); !slices.Equal(got, []string{next}) || len(trusts(c)) != 2 {
			t.Fatal(got, trusts(c))
		}
		w.sync(c, &o)
		if !slices.Equal(trusts(c), []string{next}) || o.Resets != 1 {
			t.Fatal(trusts(c), o.Resets)
		}
		if got := receipts(c); !slices.Equal(got, []string{next}) {
			t.Fatal(got)
		}

		// A phone that was cut off meanwhile has only the old key, and must be able to trust its receipts.
		p2 := w.pack(cut, w.record("Late"))
		w.exec(`UPDATE devices SET status = 'revoked' WHERE id = ?`, cut.Device)
		w.push(cut, p2, "quarantined device_revoked")

		// The next change comes while a phone has not even heard of this one. It gets the newest at once.
		w.clk.Add(40 * 24 * time.Hour)
		third := w.changeKey(false)
		if got := w.fingerprints(); third.Old != next || !slices.Equal(got, []string{third.New, next, old}) {
			t.Fatal(got)
		}
		w.sync(away, &oAway)
		if !slices.Equal(trusts(away), []string{old, third.New}) {
			t.Fatal(trusts(away))
		}
		w.sync(away, &oAway)
		if !slices.Equal(trusts(away), []string{third.New}) || oAway.Resets != 1 {
			t.Fatal(trusts(away))
		}

		// An old key goes when no device needs it any more, and not before.
		clean := func(want ...string) {
			t.Helper()
			if err := w.osp.Clean(ctx); err != nil {
				t.Fatal(err)
			}
			if got := w.fingerprints(); !slices.Equal(got, want) {
				t.Fatalf("%q, want %q", got, want)
			}
		}
		clean(third.New, next, old) // c, fresh: next; cut: old
		for _, c := range []*osptest.Client{c, fresh} {
			o := osptest.Copy{}
			w.sync(c, &o) // from the beginning, which brings the news as well
			w.sync(c, &o)
			if !slices.Equal(trusts(c), []string{third.New}) {
				t.Fatal(trusts(c))
			}
		}
		clean(third.New, old)
		w.exec(`DELETE FROM packages WHERE device_id = ?`, cut.Device)
		w.exec(`DELETE FROM devices WHERE id = ?`, cut.Device)
		clean(third.New)
		if n := w.count(`SELECT COUNT(*) FROM audit_log WHERE action = 'site.signing_key'`); n != 2 {
			t.Fatalf("%d entries in the audit log", n)
		}
	})
}

// A backup from the middle of a change says of devices that they know only the old key, though some have
// forgotten that one since. The cursor a device brings shows which keys it trusts.
func TestBackupFromDuringAChangeOfTheKey(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		moved, away, told := w.device(w.person.ID), w.device(w.person.ID), w.device(w.person.ID)
		copies := map[*osptest.Client]*osptest.Copy{moved: {}, away: {}, told: {}}
		for c, o := range copies {
			w.sync(c, o)
		}
		change := w.changeKey(false)
		b := w.backup()
		w.sync(moved, copies[moved])
		w.sync(moved, copies[moved])
		w.sync(told, copies[told]) // this one trusts both when the backup is put back
		if !slices.Equal(trusts(moved), []string{change.New}) || !slices.Equal(trusts(told), []string{change.Old, change.New}) {
			t.Fatal(trusts(moved), trusts(told))
		}

		w.putBack(b, moved, away, told)
		w.exec(`UPDATE devices SET sign_kid = ?`, change.Old)
		w.write(func(t *store.Tx) error {
			r, err := osp.AfterRestore(t, w.s)
			if err == nil && r != (osp.Restored{Devices: 3, OnOldKey: 3}) {
				err = fmt.Errorf("%+v", r)
			}
			return err
		})
		for c, o := range copies {
			w.sync(c, o)
			w.push(c, w.pack(c, w.record("Rina")), "accepted")
			w.sync(c, o)
			w.push(c, w.pack(c, w.record("Karim")), "accepted")
			if !slices.Equal(trusts(c), []string{change.New}) || len(orders(t, o)) != 1 {
				t.Fatal(trusts(c), len(orders(t, o)))
			}
		}
		if n := w.count(`SELECT COUNT(*) FROM devices WHERE sign_kid <> ?`, change.New); n != 0 {
			t.Fatalf("%d devices still count on the old key", n)
		}
	})
}

// The same for a device that hears nothing any more but the order to wipe itself.
func TestOrderToWipeAfterABackupFromDuringAChangeOfTheKey(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		var o osptest.Copy
		w.sync(c, &o)
		change := w.changeKey(false)
		b := w.backup()
		w.sync(c, &o)
		w.sync(c, &o)
		w.putBack(b, c)
		w.exec(`UPDATE devices SET sign_kid = ?`, change.Old)
		w.write(func(t *store.Tx) error {
			return t.ReplaceCommand(store.Command{ID: id.New(), Device: c.Device, Type: "wipe", Payload: json.RawMessage(`{}`)})
		})
		w.exec(`UPDATE devices SET status = 'revoked' WHERE id = ?`, c.Device)
		w.sync(c, &o)
		if n := len(under(&o, "command/")); n != 1 {
			t.Fatalf("%d orders", n)
		}
		w.push(c, w.pack(c, w.record("Rina")), "quarantined device_revoked")
	})
}

// The server's clock was a month ahead, and somebody put it right. What the server says about itself since
// then must not look older to the devices than what it said before.
func TestClockPutBackBeforeAChange(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		w.clk.Add(30 * 24 * time.Hour)
		testkit.Settings(t, w.s, func(n *site.Settings) { n.Name = "Survey office" })
		c := w.device(w.person.ID)
		var o osptest.Copy
		w.sync(c, &o)
		w.clk.Add(-30 * 24 * time.Hour)

		testkit.Settings(t, w.s, func(n *site.Settings) { n.URL = "https://new.example.org" })
		w.sync(c, &o)
		if c.Site.URL != "https://new.example.org" {
			t.Fatal("the device does not know the new address:", c.Site.URL)
		}
		change := w.changeKey(false)
		w.sync(c, &o)
		if !slices.Equal(trusts(c), []string{change.Old, change.New}) {
			t.Fatal(trusts(c))
		}
		w.sync(c, &o)
		w.push(c, w.pack(c, w.record("Rina")), "accepted")
		if !slices.Equal(trusts(c), []string{change.New}) {
			t.Fatal(trusts(c))
		}
	})
}

// The answer to an enrolment was lost, and the key changed before the device asked again. It has kept the
// old key, so the answer must be signed with that.
func TestChangeOfTheKeyDuringEnrolment(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		code, c := w.code(w.person.ID), w.stranger()
		if err := c.Enrol(ctx, code, w.s.Signer().KID()); err != nil {
			t.Fatal(err)
		}
		device := c.Device
		change := w.changeKey(false)
		body, err := c.SealEnrolment(code)
		if err != nil {
			t.Fatal(err)
		}
		c.Device = ""
		if err := c.FinishEnrolment(ctx, body); err != nil || c.Device != device {
			t.Fatal(c.Device, err)
		}
		var o osptest.Copy
		w.sync(c, &o)
		w.sync(c, &o)
		if !slices.Equal(trusts(c), []string{change.New}) {
			t.Fatal(trusts(c))
		}
	})
}

// Somebody has the server's key. From that moment nothing is signed with it, so every device must be
// connected again. What it had finished under its old ID is taken as before, with receipts signed by the
// new key, which the app trusts for that too.
func TestStolenSigningKey(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		var o osptest.Copy
		w.sync(c, &o)
		p := w.pack(c, w.record("Rina"))
		w.code(w.person.ID)
		change := w.changeKey(true)
		if change.Devices != 1 || len(change.Codes) != 1 {
			t.Fatalf("%+v", change)
		}
		if got := w.fingerprints(); !slices.Equal(got, []string{change.New}) {
			t.Fatal(got)
		}
		if _, err := c.Pull(ctx, o.Cursor, 0); !errors.Is(err, crypto.ErrSignature) {
			t.Fatal("a device that trusts only the old key takes a page", err)
		}
		again := w.stranger()
		if err := again.Enrol(ctx, w.code(w.person.ID), change.New); err != nil {
			t.Fatal(err)
		}
		c.Site = again.Site
		w.push(c, p, "accepted")
		if n := w.count(`SELECT COUNT(*) FROM site_keys WHERE purpose = 'sign'`); n != 1 {
			t.Fatal("the stolen key is still here")
		}
	})
}

// longName is the longest name a server may have, in letters that take three bytes each.
var longName = strings.Repeat("অ", 100)

// The list of keys in the answer to hello must stay small, so there is an end to changes that no device
// has followed.
func TestTooManySigningKeys(t *testing.T) {
	s, clk := testkit.Open(t, "")
	w := newWorld(t, s, clk)
	for range 7 {
		w.device(w.person.ID)
		w.changeKey(false)
	}
	w.device(w.person.ID)
	testkit.Settings(t, s, func(n *site.Settings) { n.Name = longName })
	if _, err := s.ChangeSigningKey(ctx, false); !errors.Is(err, site.ErrManyKeys) {
		t.Fatal(err)
	}
	res, err := w.srv.Client().Get(w.srv.URL + "/osp/v1/hello")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if n := len(w.fingerprints()); n != 8 || res.ContentLength > 1024 {
		t.Fatalf("%d keys, %d bytes", n, res.ContentLength)
	}
	if _, err := s.ChangeSigningKey(ctx, true); err != nil || len(w.fingerprints()) != 1 {
		t.Fatal(err)
	}
}
