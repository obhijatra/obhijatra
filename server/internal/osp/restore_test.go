// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/osp/osptest"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// restored does what the operator's command does after a backup was put back.
func restored(t *store.Tx, s *site.Site) error {
	_, err := osp.AfterRestore(t, s)
	return err
}

// backup is what a copy of the database knows of the changes and the starts of the server.
type backup struct{ change, start int64 }

func (w *world) backup() (b backup) {
	w.write(func(t *store.Tx) error {
		return t.Row(`SELECT COALESCE(MAX(CASE WHEN name = 'change' THEN value END), 0), COALESCE(MAX(CASE WHEN name = 'server_start' THEN value END), 0) FROM counters`,
			nil, &b.change, &b.start)
	})
	return b
}

// putBack makes the database forget what a backup did not know yet. The server stands still for that.
func (w *world) putBack(b backup, clients ...*osptest.Client) {
	w.t.Helper()
	w.write(func(t *store.Tx) error {
		for _, q := range []string{`DELETE FROM changes WHERE seq > ?`, `UPDATE counters SET value = ? WHERE name = 'change'`} {
			if _, err := t.Exec(q, b.change); err != nil {
				return err
			}
		}
		for _, q := range []string{`DELETE FROM server_starts WHERE n > ?`, `UPDATE counters SET value = ? WHERE name = 'server_start'`} {
			if _, err := t.Exec(q, b.start); err != nil {
				return err
			}
		}
		return nil
	})
	w.restart()
	for _, c := range clients {
		c.Base = w.srv.URL
	}
}

func under(o *osptest.Copy, prefix string) (out []string) {
	for k := range o.Objects {
		if strings.HasPrefix(k, prefix) {
			out = append(out, k)
		}
	}
	return out
}

// orders returns the orders to send again that the device holds, with the time they name.
func orders(t *testing.T, o *osptest.Copy) map[string]int64 {
	t.Helper()
	out := map[string]int64{}
	for _, k := range under(o, "command/") {
		var d struct {
			Type  string
			Since int64
		}
		if err := json.Unmarshal(o.Objects[k], &d); err != nil || d.Type != "resend" {
			t.Fatalf("%s %v", o.Objects[k], err)
		}
		out[k] = d.Since
	}
	return out
}

// The operator put a backup back and told nobody. However late a device comes that has seen what the
// backup does not know, the server finds out: here the numbers have long been given out a second time.
func TestAnOlderDatabaseIsNoticed(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		events := func() int64 { return w.count(`SELECT COUNT(*) FROM audit_log WHERE action = 'site.restored'`) }
		later := func(n int) {
			for range n {
				w.message(w.project, "", "Later")
			}
		}
		floor := func() (n int64) {
			w.write(func(t *store.Tx) (err error) { n, err = t.VersionFloor(); return err })
			return n
		}
		for name, oldStart := range map[string]bool{"the cursor names a start the backup knows": true, "a later start": false} {
			t.Log(name)
			c, other := w.device(w.person.ID), w.device(w.person.ID)
			var o, o2 osptest.Copy
			w.sync(other, &o2)
			before := w.backup()
			if !oldStart {
				w.restart()
				c.Base, other.Base = w.srv.URL, w.srv.URL
			}
			later(3)
			w.sync(c, &o)
			resets := o.Resets
			w.putBack(before, c, other)
			unused := w.code(w.person.ID)
			later(9)

			// This one has seen nothing that is gone. It goes on where it was.
			seen, known := o2.Resets, events()
			w.sync(other, &o2)
			if o2.Resets != seen || events() != known {
				t.Fatal("an ordinary cursor counts as one from a time that is gone")
			}
			was := floor()
			w.sync(c, &o)
			if o.Resets != resets+1 || events() != known+1 {
				t.Fatalf("%d resets, %d entries in the audit log", o.Resets-resets, events()-known)
			}
			if floor() < was+1_000_000 {
				t.Fatal("versions of rows are given out a second time")
			}
			wantCode(t, w.stranger().Enrol(ctx, unused, ""), "code_invalid")
			// Every device sends again what it has, whenever it was finished.
			w.sync(other, &o2)
			for _, copy := range []*osptest.Copy{&o, &o2} {
				if got := orders(t, copy); len(got) != 1 || got[under(copy, "command/")[0]] != 0 {
					t.Fatal(got)
				}
			}
			// Once is enough.
			for range 2 {
				w.sync(c, &o)
				w.sync(other, &o2)
			}
			if events() != known+1 || o.Resets != resets+1 {
				t.Fatal("found again")
			}
			w.exec(`UPDATE devices SET status = 'revoked' WHERE id = ?`, c.Device)
			w.exec(`UPDATE devices SET status = 'revoked' WHERE id = ?`, other.Device)
		}
	})
}

// A backup is put back twice, the second one from before the first time: the devices know an epoch that the
// database does not.
func TestAnOlderDatabaseThanTheLastTime(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c, other := w.device(w.person.ID), w.device(w.person.ID)
		var o, o2 osptest.Copy
		w.sync(c, &o)
		before := w.backup()
		w.write(func(t *store.Tx) error { return restored(t, w.s) })
		w.sync(c, &o)
		w.sync(other, &o2)
		w.exec(`DELETE FROM settings WHERE key = 'osp.epochs'`)
		w.putBack(before, c, other)
		for range 2 {
			w.sync(c, &o)
			w.sync(other, &o2)
		}
		if o.Resets != 3 || o2.Resets != 2 {
			t.Fatal(o.Resets, o2.Resets)
		}
		if n := w.count(`SELECT COUNT(*) FROM audit_log WHERE action = 'site.restored'`); n != 2 {
			t.Fatalf("%d entries in the audit log", n)
		}
	})
}

// With the operator's command nothing is left to find out, also when the server was running meanwhile and
// its present start is not in the backup.
func TestAfterRestore(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c, gone := w.device(w.person.ID), w.device(w.person.ID)
		var o osptest.Copy
		w.sync(c, &o)
		w.message(w.project, "", "Later")
		w.sync(c, &o)
		w.exec(`UPDATE devices SET status = 'revoked' WHERE id = ?`, gone.Device)
		w.exec(`DELETE FROM server_starts WHERE n = (SELECT MAX(n) FROM server_starts)`)
		var done osp.Restored
		w.write(func(t *store.Tx) (err error) { done, err = osp.AfterRestore(t, w.s); return err })
		if done != (osp.Restored{Devices: 1}) {
			t.Fatalf("%+v", done)
		}
		w.sync(c, &o)
		w.sync(c, &o) // the server still names a start that is not there: this puts it right
		w.sync(c, &o)
		if n := len(orders(t, &o)); n != 1 {
			t.Fatalf("%d orders", n)
		}
		resets := o.Resets
		w.sync(c, &o)
		if n := w.count(`SELECT COUNT(*) FROM audit_log WHERE action = 'site.restored'`); n > 2 || o.Resets != resets {
			t.Fatalf("%d entries in the audit log", n)
		}
	})
}

// The whole way with the real thing: a copy of the folder from before a record was sent. The phone has a
// receipt for it, and the office gets it all the same.
func TestARecordFromAfterTheBackupComesBack(t *testing.T) {
	s, clk := testkit.Open(t, "")
	w := newWorld(t, s, clk)
	c := w.device(w.person.ID)
	var o osptest.Copy
	w.sync(c, &o)
	early := w.pack(c, w.record("Early"))
	w.push(c, early, "accepted")

	data, folder := s.Config.Data, filepath.Join(t.TempDir(), "copy")
	reopen := func() {
		t.Helper()
		var err error
		if w.s, err = site.Open(ctx, s.Config); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = w.s.Close() })
		w.restart()
		c.Base = w.srv.URL
	}
	stop := func() {
		t.Helper()
		w.srv.Close()
		if err := w.s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	stop()
	if err := os.CopyFS(folder, os.DirFS(data)); err != nil {
		t.Fatal(err)
	}
	reopen()

	late := w.pack(c, w.record("Late", photo("a", 5000)))
	w.push(c, late, "accepted")
	w.sync(c, &o)
	stop()
	if err := os.RemoveAll(data); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(data, os.DirFS(folder)); err != nil {
		t.Fatal(err)
	}
	reopen()
	if n := w.count(`SELECT COUNT(*) FROM submissions`); n != 1 {
		t.Fatalf("%d records", n)
	}
	w.sync(c, &o)
	if len(orders(t, &o)) != 1 || o.Resets != 2 {
		t.Fatal(o.Resets, o.Objects)
	}
	w.push(c, early, "accepted") // the receipt from before
	w.push(c, late, "accepted")
	if n := w.count(`SELECT COUNT(*) FROM submissions`); n != 2 {
		t.Fatalf("%d records", n)
	}
}

// A webhook that the backup still has may have been deleted since, so it says nothing until a person lets it go on.
func TestWebhooksWaitAfterARestore(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		states := func() (out string) {
			w.write(func(t *store.Tx) error {
				hooks, err := t.Hooks(w.project)
				for _, h := range hooks {
					out += h.Name + ": " + h.Status + " " + h.StoppedWhy + "\n"
				}
				return err
			})
			return out
		}
		w.write(func(t *store.Tx) error {
			for _, name := range []string{"going", "paused", "gone"} {
				h := store.Hook{ID: id.New(), Project: w.project, Name: name, URL: "https://example.org/", Events: []string{"record.received"},
					Settings: json.RawMessage(`{}`), Headers: []byte{}, Secrets: []byte{}, Status: store.HookActive}
				if err := t.CreateHook(h); err != nil {
					return err
				}
				switch name {
				case "paused":
					h.Status = store.HookPaused
				case "gone":
					h.Status, h.StoppedWhy = store.HookStopped, "gone"
				}
				if err := t.SetHookState(h); err != nil {
					return err
				}
			}
			done, err := osp.AfterRestore(t, w.s)
			if done.Hooks != 1 {
				w.t.Errorf("%d webhooks stopped", done.Hooks)
			}
			return err
		})
		if got, want := states(), "going: stopped restored\npaused: paused \ngone: stopped gone\n"; got != want {
			t.Error(got)
		}
		if n := w.count(`SELECT COUNT(*) FROM hooks WHERE status = 'active'`); n != 0 {
			t.Error(n, "webhooks would still send")
		}
	})
}
