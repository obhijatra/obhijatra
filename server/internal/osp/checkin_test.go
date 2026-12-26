// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/osp/osptest"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

type m = map[string]any

func (w *world) deviceRow(device string) (d store.Device) {
	w.t.Helper()
	w.write(func(t *store.Tx) (err error) { d, err = t.Device(device); return err })
	return d
}

// scope gives a person's right to look after devices, in a project or on the whole site.
func scope(t *testing.T, who authz.Principal, project string) authz.Scope {
	t.Helper()
	c := authz.DevicesManage
	if project == "" {
		c = authz.PeopleManage
	}
	s, err := authz.Decide(who, c, project)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCheckIn(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		if err := c.CheckIn(ctx, m{"app": "0.2.0", "os": "", "unsent": 3, "oldest_unsent": 1000, "drafts": 2, "free_bytes": 5e9, "later": true}); err != nil {
			t.Fatal(err)
		}
		d := w.deviceRow(c.Device)
		if d.App != "0.2.0" || d.OS != "Test OS 1" || d.Checkin.Unsent != 3 || d.Checkin.OldestUnsent != 1000 || d.Checkin.Drafts != 2 || d.Checkin.FreeBytes != 5e9 || d.Checkin.At == 0 {
			t.Fatalf("%+v", d)
		}
		// What is left out keeps its value, and a report can hold nothing but the time.
		if err := c.CheckIn(ctx, m{"drafts": 0}); err != nil {
			t.Fatal(err)
		}
		if err := c.CheckIn(ctx, m{}); err != nil {
			t.Fatal(err)
		}
		if d := w.deviceRow(c.Device); d.App != "0.2.0" || d.Checkin.Unsent != 3 || d.Checkin.Drafts != 0 || d.Checkin.FreeBytes != 5e9 {
			t.Fatalf("%+v", d)
		}
		for name, bad := range map[string]any{
			"negative": m{"unsent": -1}, "text": m{"unsent": "3"}, "huge": m{"drafts": 1 << 60}, "list": []int{1},
			"many reports": m{"commands": make([]m, 101)},
		} {
			if err := c.CheckIn(ctx, bad); osptest.Code(err) != "json_invalid" {
				t.Errorf("%s: %v", name, err)
			}
		}
	})
}

// commands returns what a pull hands out, as type by ID.
func commands(t *testing.T, c *osptest.Client, o *osptest.Copy) map[string]string {
	t.Helper()
	p, err := c.Pull(ctx, o.Cursor, 1)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, i := range p.Items {
		if i.Kind == "command" {
			var d struct{ Type string }
			if err := json.Unmarshal(i.Data, &d); err != nil {
				t.Fatal(err)
			}
			out[i.ID] = d.Type
		}
	}
	return out
}

func TestCommands(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c, other := w.device(w.person.ID), w.device(w.person.ID)
		_, boss := testkit.Person(t, w.s, "Rina Das", "supervisor", w.project)
		sc := scope(t, boss, w.project)
		ds := osp.Devices{Site: w.s}
		var o, o2 osptest.Copy
		w.sync(c, &o)
		w.sync(other, &o2)
		send := func(o osp.Order) store.Command {
			t.Helper()
			x, err := ds.Send(ctx, sc, c.Device, o, people.Origin{IP: "203.0.113.5"})
			if err != nil {
				t.Fatal(err)
			}
			return x
		}
		for _, bad := range []osp.Order{{Type: "explode"}, {}, {Type: "lock", Since: 5}, {Type: "lock", Records: "send"}, {Type: "wipe", Since: 5},
			{Type: "wipe", Records: "hold"}, {Type: "resend", Since: -1}, {Type: "resend", Records: "drop"}} {
			if _, err := ds.Send(ctx, sc, c.Device, bad, people.Origin{}); !errors.Is(err, osp.ErrCommand) {
				t.Fatal(err)
			}
		}
		first := send(osp.Order{Type: "resend", Since: 5000})
		second := send(osp.Order{Type: "resend", Since: 4000}) // takes the place of the one before
		lock := send(osp.Order{Type: "lock"})
		// They are handed out until the device reports, and only to that device.
		for range 2 {
			if got := commands(t, c, &o); len(got) != 2 || got[second.ID] != "resend" || got[lock.ID] != "lock" {
				t.Fatal(got)
			}
		}
		if got := commands(t, other, &o2); len(got) != 0 {
			t.Fatal(got)
		}
		if n := w.count(`SELECT COUNT(*) FROM device_commands WHERE delivered_at IS NOT NULL`); n != 2 {
			t.Fatalf("%d handed out", n)
		}
		// Another device cannot report for this one. Reports may be repeated.
		if err := other.CheckIn(ctx, m{"commands": []m{{"id": lock.ID, "result": "done"}}}); err != nil {
			t.Fatal(err)
		}
		if len(commands(t, c, &o)) != 2 {
			t.Fatal("another device reported on it")
		}
		for range 2 {
			if err := c.CheckIn(ctx, m{"commands": []m{{"id": lock.ID, "result": "done"}, {"id": second.ID, "result": "<b>odd</b>"}, {"id": "x", "result": "done"}}}); err != nil {
				t.Fatal(err)
			}
		}
		if len(commands(t, c, &o)) != 0 {
			t.Fatal("orders come back after the report")
		}
		var cs map[string][]store.Command
		w.write(func(t *store.Tx) (err error) { cs, err = t.LatestCommands([]string{c.Device}, 5); return err })
		got := map[string]string{}
		for _, x := range cs[c.Device] {
			got[x.ID] = x.Result
		}
		if got[first.ID] != "replaced" || got[second.ID] != "failed" || got[lock.ID] != "done" {
			t.Fatal(got)
		}
		if n := w.count(`SELECT COUNT(*) FROM audit_log WHERE action IN ('device.command', 'device.command_done', 'device.command_failed')`); n != 5 {
			t.Fatalf("%d entries in the audit log", n)
		}

		// A wiped device is cut off once it says it is done, not before: it has records to send first.
		p := w.pack(c, w.record("Rina"))
		wipe := send(osp.Order{Type: "wipe"})
		commands(t, c, &o)
		w.push(c, p, "accepted")
		if err := c.CheckIn(ctx, m{"commands": []m{{"id": wipe.ID, "result": "done"}}}); err != nil {
			t.Fatal(err)
		}
		// The answer to that report can be lost, and then it comes again.
		if err := c.CheckIn(ctx, m{"commands": []m{{"id": wipe.ID, "result": "done"}}}); err != nil {
			t.Fatal(err)
		}
		_, err := c.Pull(ctx, o.Cursor, 0)
		wantCode(t, err, "device_revoked")
		if _, err := ds.Send(ctx, sc, c.Device, osp.Order{Type: "lock"}, people.Origin{}); !errors.Is(err, osp.ErrRevoked) {
			t.Fatal(err)
		}
	})
}

// wipes returns the orders to wipe on a page, as what becomes of the records by ID.
func wipes(t *testing.T, p osptest.Page) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, i := range p.Items {
		var d struct{ Type, Records string }
		if err := json.Unmarshal(i.Data, &d); err != nil || i.Kind != "command" || d.Type != "wipe" {
			t.Fatalf("%s %s", i.Kind, i.Data)
		}
		out[i.ID] = d.Records
	}
	return out
}

// A device that was wiped keeps finished records unless it was told to drop them, and hands them in as
// a revoked one. Until then it can still be told to drop them.
func TestWipe(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		_, boss := testkit.Person(t, w.s, "Rina Das", "supervisor", w.project)
		sc, ds, from := scope(t, boss, w.project), osp.Devices{Site: w.s}, people.Origin{IP: "203.0.113.5"}
		send := func(c *osptest.Client, records string) string {
			t.Helper()
			x, err := ds.Send(ctx, sc, c.Device, osp.Order{Type: "wipe", Records: records}, from)
			if err != nil {
				t.Fatal(err)
			}
			return x.ID
		}
		revoke := func(c *osptest.Client, late osp.Late) {
			t.Helper()
			if err := ds.Revoke(ctx, sc, c.Device, late, from); err != nil {
				t.Fatal(err)
			}
		}
		// hears wants a page with one order to wipe and nothing else, and returns the order.
		hears := func(c *osptest.Client, cursor, records string) string {
			t.Helper()
			p, err := c.Pull(ctx, cursor, 0)
			if err != nil {
				t.Fatal(err)
			}
			got := wipes(t, p)
			if p.Reset || p.More || p.Cursor != cursor || len(got) != 1 {
				t.Fatalf("%+v", p)
			}
			for id, r := range got {
				if r == records {
					return id
				}
			}
			t.Fatal(got)
			return ""
		}
		done := func(c *osptest.Client, id string) error {
			return c.CheckIn(ctx, m{"commands": []m{{"id": id, "result": "done"}}})
		}

		c := w.device(w.person.ID)
		var o osptest.Copy
		w.sync(c, &o)
		p := w.pack(c, w.record("Rina"))
		p2 := w.pack(c, w.record("Karim"))
		wipe := send(c, "")
		page, err := c.Pull(ctx, o.Cursor, 0)
		if err != nil || wipes(t, page)[wipe] != "send" {
			t.Fatal(page, err)
		}
		if err := done(c, wipe); err != nil {
			t.Fatal(err)
		}
		// It is cut off now, and what it had finished is still taken.
		_, err = c.Pull(ctx, o.Cursor, 0)
		wantCode(t, err, "device_revoked")
		w.push(c, p, "quarantined device_revoked")
		// Told to drop the rest, it still hears that, with the place it had, whatever that says.
		drop := send(c, "drop")
		if hears(c, o.Cursor, "drop") != drop || hears(c, "", "drop") != drop || hears(c, "no cursor of ours", "drop") != drop {
			t.Fatal("another order")
		}
		if err := done(c, drop); err != nil {
			t.Fatal(err)
		}
		_, err = c.Pull(ctx, o.Cursor, 0)
		wantCode(t, err, "device_revoked")
		w.push(c, p2, "quarantined device_revoked") // the order did not say that the server refuses anything

		// A stolen phone: its records are refused, so an order that waits becomes one to drop them, and
		// every later one is that too.
		stolen := w.device(w.person.ID)
		w.sync(stolen, &osptest.Copy{})
		first := send(stolen, "send")
		revoke(stolen, osp.LateRefused)
		second := hears(stolen, "", "drop")
		if second == first {
			t.Fatal("a device that has carried out the first order would pass over the second")
		}
		third := send(stolen, "send")
		if hears(stolen, "", "drop") != third {
			t.Fatal("not replaced")
		}
		// The choice was a mistake: the records are to be taken after all, so they must not be deleted.
		revoke(stolen, osp.LateHeld)
		fourth := hears(stolen, "", "send")
		revoke(stolen, osp.LateRefused)
		fifth := hears(stolen, "", "drop")
		if fourth == third || fifth == fourth {
			t.Fatal("not replaced")
		}
		// Nothing is taken from it but its report on the order, also a second time.
		wantCode(t, stolen.CheckIn(ctx, m{"unsent": 1}), "device_revoked")
		wantCode(t, done(stolen, "x"), "device_revoked")
		for range 2 {
			if err := done(stolen, fifth); err != nil {
				t.Fatal(err)
			}
		}
		_, err = stolen.Pull(ctx, "", 0)
		wantCode(t, err, "device_revoked")

		// Someone told a phone to drop its records and then only cuts it off: the order stays.
		lost := w.device(w.person.ID)
		id := send(lost, "drop")
		revoke(lost, osp.LateAsBefore)
		if hears(lost, "", "drop") != id {
			t.Fatal("the order changed")
		}
		// The device of an account that is switched off hears its order too, and goes on where it was
		// when the account is switched on again.
		off := w.device(w.person.ID)
		var o2 osptest.Copy
		w.sync(off, &o2)
		id = send(off, "")
		w.exec(`UPDATE accounts SET status = 'disabled' WHERE id = ?`, w.person.ID)
		if hears(off, o2.Cursor, "send") != id {
			t.Fatal("another order")
		}
	})
}

func TestRevoke(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c, own := w.device(w.person.ID), w.device(w.person.ID)
		_, boss := testkit.Person(t, w.s, "Rina Das", "supervisor", w.project)
		_, stranger := testkit.Person(t, w.s, "Mina", "supervisor", testkit.Project(t, w.s, "Schools"))
		manager, _ := testkit.Person(t, w.s, "Karim", "project-manager", w.project)
		ds := osp.Devices{Site: w.s}
		elsewhere, err := authz.Decide(stranger, authz.DevicesManage, stranger.Grants[0].Project)
		if err != nil {
			t.Fatal(err)
		}
		if err := ds.Revoke(ctx, elsewhere, c.Device, osp.LateAsBefore, people.Origin{}); !errors.Is(err, store.ErrNotFound) {
			t.Fatal(err)
		}
		// A supervisor looks after collectors, not after the manager.
		sc := scope(t, boss, w.project)
		phone := w.device(manager.ID)
		if err := ds.Revoke(ctx, sc, phone.Device, osp.LateAsBefore, people.Origin{}); !errors.Is(err, authz.ErrDenied) {
			t.Fatal(err)
		}
		if _, err := ds.Send(ctx, sc, phone.Device, osp.Order{Type: "wipe"}, people.Origin{}); !errors.Is(err, authz.ErrDenied) {
			t.Fatal(err)
		}
		if _, err := ds.Send(ctx, sc, c.Device, osp.Order{Type: "lock"}, people.Origin{}); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err := ds.Revoke(ctx, sc, c.Device, osp.LateAsBefore, people.Origin{IP: "203.0.113.5"}); err != nil {
				t.Fatal(err)
			}
		}
		_, err = c.Pull(ctx, "", 0)
		wantCode(t, err, "device_revoked")
		if n := w.count(`SELECT COUNT(*) FROM device_commands WHERE result = 'cancelled'`); n != 1 {
			t.Fatal("the waiting order was not cancelled")
		}

		me := authz.Principal{Kind: "account", Account: w.person.ID}
		if err := ds.RevokeOwn(ctx, me, phone.Device, people.Origin{}); !errors.Is(err, store.ErrNotFound) {
			t.Fatal(err)
		}
		if err := ds.RevokeOwn(ctx, me, own.Device, people.Origin{}); err != nil {
			t.Fatal(err)
		}
		_, err = own.Pull(ctx, "", 0)
		wantCode(t, err, "device_revoked")
		if n := w.count(`SELECT COUNT(*) FROM audit_log WHERE action = 'device.revoked'`); n != 2 {
			t.Fatalf("%d entries in the audit log", n)
		}
		if err := phone.CheckIn(ctx, m{}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestCleanUp(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c := w.device(w.person.ID)
		old, busy := w.pack(c, w.record("Rina", photo("a", 20_000))), w.pack(c, w.record("Karim", photo("b", 20_000)))
		for _, p := range []osptest.Package{old, busy} {
			w.offer(c, true, p)
			if _, err := c.Upload(ctx, p.Manifest.Package, p.Files[0].SHA, 0, p.Sealed[p.Files[0].SHA][:9000]); err != nil {
				t.Fatal(err)
			}
		}
		stray := filepath.Join(w.s.Blobs.Incoming(), "chunk-1")
		orphan := w.osp.PartPath(store.PackageKey{Device: c.Device, ID: id.New()}, old.Files[0].SHA)
		for _, f := range []string{stray, orphan} {
			if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		// The test's clock starts at a fixed date, and files carry the real one.
		clean := func(want int, fresh string) {
			t.Helper()
			for _, f := range w.incoming() {
				at := w.clk.Now().Add(-25 * time.Hour)
				if f == fresh {
					at = w.clk.Now()
				}
				if err := os.Chtimes(f, at, at); err != nil {
					t.Fatal(err)
				}
			}
			if err := w.osp.Clean(ctx); err != nil {
				t.Fatal(err)
			}
			if left := w.incoming(); len(left) != want {
				t.Fatalf("%d files left, want %d: %v", len(left), want, left)
			}
		}
		clean(5, stray) // the orphan goes; the fresh stray may belong to a request that is still running
		w.clk.Add(20 * 24 * time.Hour)
		clean(4, "")
		if _, err := c.Upload(ctx, busy.Manifest.Package, busy.Files[0].SHA, 9000, busy.Sealed[busy.Files[0].SHA][9000:10_000]); err != nil {
			t.Fatal(err)
		}
		w.clk.Add(11 * 24 * time.Hour)
		clean(2, "")
		// The device was not told to forget anything, so it sends the files again.
		if res := w.offer(c, false, old); len(res.Missing) != 2 || res.Missing[0].Have != 0 {
			t.Fatalf("%+v", res)
		}
		w.push(c, old, "accepted")
		w.push(c, busy, "accepted")
	})
}
