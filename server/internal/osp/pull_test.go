// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/osp/osptest"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// has checks which objects of a kind a device holds.
func has(t *testing.T, o *osptest.Copy, kind string, want ...string) {
	t.Helper()
	got := []string{}
	for k := range o.Objects {
		if n, ok := strings.CutPrefix(k, kind+"/"); ok {
			got = append(got, n)
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("%s: device has %v, want %v", kind, got, want)
	}
}

func (w *world) message(project, account, title string) string {
	w.t.Helper()
	m := id.New()
	w.write(func(t *store.Tx) error {
		var to any
		if project != "" {
			to = project
		}
		_, err := t.Exec(`INSERT INTO messages (id, project_id, title, body, created_at, created_by) VALUES (?, ?, ?, 'Text', ?, ?)`, m, to, title, w.clk.Now().UnixMilli(), w.person.ID)
		if err == nil && account != "" {
			_, err = t.Exec(`UPDATE messages SET audience = 'people' WHERE id = ?`, m)
		}
		if err == nil && account != "" {
			_, err = t.Exec(`INSERT INTO message_people (message_id, account_id) VALUES (?, ?)`, m, account)
		}
		if err != nil {
			return err
		}
		return t.Changed("message", m, project, "")
	})
	return m
}

// A device has a message once it asks for what comes after it, not when the message was sent to it.
func TestWhoHasAMessage(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		mina := w.otherPerson("Mina")
		c, hers := w.device(w.person.ID), w.device(mina.ID)
		var o, second, h osptest.Copy
		old := w.message(w.project, "", "Before the first contact")
		w.sync(c, &o)
		w.sync(hers, &h)
		all, one := w.message(w.project, "", "For the project"), w.message(w.project, w.person.ID, "For one")
		type got struct{ people, received int64 }
		check := func(m string, want got) {
			t.Helper()
			var g got
			w.write(func(t *store.Tx) error {
				x, err := t.Message(m, w.clk.Now().UnixMilli())
				g = got{x.People, x.Received}
				return err
			})
			if g != want {
				t.Fatalf("%+v, want %+v", g, want)
			}
		}
		_, owner := testkit.Person(t, w.s, "Rina Das", authz.RoleOwner, "")
		office := scope(t, owner, w.project)
		at := func(m string) (at int64) {
			w.write(func(t *store.Tx) error {
				x, err := t.Message(m, w.clk.Now().UnixMilli())
				if err != nil {
					return err
				}
				to, err := t.Receivers(office, x, w.clk.Now().UnixMilli())
				for _, r := range to {
					if r.Account == w.person.ID {
						at = r.ReceivedAt
					}
				}
				return err
			})
			return at
		}

		page, err := c.Pull(ctx, o.Cursor, 0)
		if err != nil || len(page.Items) != 2 {
			t.Fatal(page, err)
		}
		check(all, got{2, 0}) // the answer may have been lost on its way
		check(old, got{2, 1})
		if err := o.Apply(page); err != nil {
			t.Fatal(err)
		}
		w.clk.Add(time.Minute)
		first := w.clk.Now().UnixMilli()
		w.sync(c, &o)
		check(all, got{2, 1})
		check(one, got{1, 1})
		has(t, &o, "message", old, all, one)

		// A second device changes nothing, and somebody else hears nothing of a message to one person.
		w.clk.Add(time.Minute)
		w.sync(w.device(w.person.ID), &second)
		w.sync(hers, &h)
		w.sync(hers, &h)
		has(t, &h, "message", old, all)
		check(all, got{2, 2})
		check(one, got{1, 1})
		if got := at(all); got < first || got > first+30_000 {
			t.Fatal(got, first)
		}
		// A message that was taken back is taken from every device, and nothing is left of it.
		w.write(func(t *store.Tx) error {
			return errors.Join(t.DeleteMessage(all), t.Removed("message", all, w.project, ""))
		})
		w.sync(hers, &h)
		has(t, &h, "message", old)
	})
}

func TestPullFromTheBeginning(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		list := w.addList(w.project, "villages", 3)
		w.useList(w.form, w.version, w.project, list)
		unused := w.addList(w.project, "unused", 2)
		elsewhere := testkit.Project(t, w.s, "Schools")
		w.addForm(elsewhere, "school")
		mine := w.message(w.project, "", "For the project")
		w.message(elsewhere, "", "For another project")
		all := w.message("", "", "For everyone")
		w.message("", w.otherPerson("Mina").ID, "For someone else")

		c := w.device(w.person.ID)
		var o osptest.Copy
		w.sync(c, &o)
		has(t, &o, "site", w.s.ID)
		has(t, &o, "account", w.person.ID)
		has(t, &o, "project", w.project)
		has(t, &o, "form", w.form)
		has(t, &o, "list", list)
		has(t, &o, "message", mine, all)
		if _, ok := o.Objects["list/"+unused]; ok || o.Resets != 1 || len(o.Objects) != 1+1+1+1+1+3+2 {
			t.Fatalf("%d objects, %d resets", len(o.Objects), o.Resets)
		}
		var st struct {
			Name       string
			Languages  []string
			Policy     map[string]any
			Descriptor string
		}
		if err := json.Unmarshal(o.Objects["site/"+w.s.ID], &st); err != nil {
			t.Fatal(err)
		}
		if d, err := osptest.ReadSite(st.Descriptor, w.s.Signer().KID()); err != nil || d.ID != w.s.ID || st.Policy["pin_min"] != 6.0 || len(st.Languages) != 2 {
			t.Fatal(st, err)
		}
		var acc, project struct {
			ID, Name     string
			Capabilities []string
			Properties   map[string]string
		}
		if err := json.Unmarshal(o.Objects["account/"+w.person.ID], &acc); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(o.Objects["project/"+w.project], &project); err != nil {
			t.Fatal(err)
		}
		if acc.ID != w.person.ID || acc.Capabilities == nil || acc.Properties == nil || !slices.Contains(project.Capabilities, "submission.create") {
			t.Fatal(acc, project)
		}

		// Nothing new: an empty page that is not a reset.
		p, err := c.Pull(ctx, o.Cursor, 0)
		if err != nil || p.Reset || p.More || len(p.Items) != 0 {
			t.Fatalf("%+v %v", p, err)
		}
		// Small pages give the same in the end.
		var small osptest.Copy
		if err := c.Sync(ctx, &small, 1); err != nil {
			t.Fatal(err)
		}
		if small.Resets != 1 || small.Pages < len(o.Objects) {
			t.Fatal(small.Resets, small.Pages)
		}
		sameObjects(t, &small, &o)
	})
}

func (w *world) otherPerson(name string) store.Account {
	w.t.Helper()
	a, _ := testkit.Person(w.t, w.s, name, "collector", w.project)
	return a
}

// sameObjects compares two copies, except for the descriptor, which is signed anew every time.
func sameObjects(t *testing.T, got, want *osptest.Copy) {
	t.Helper()
	for k, v := range want.Objects {
		if g, ok := got.Objects[k]; !ok || string(g) != string(v) && !strings.HasPrefix(k, "site/") {
			t.Fatalf("%s: %s, want %s", k, g, v)
		}
	}
	for k := range got.Objects {
		if _, ok := want.Objects[k]; !ok {
			t.Fatalf("%s should be gone", k)
		}
	}
}

func TestPullChanges(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		list := w.addList(w.project, "villages", 3)
		w.useList(w.form, w.version, w.project, list)
		c := w.device(w.person.ID)
		var o osptest.Copy
		w.sync(c, &o)
		next := func(kinds ...string) osptest.Page {
			t.Helper()
			p, err := c.Pull(ctx, o.Cursor, 0)
			if err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, i := range p.Items {
				got = append(got, i.Op+" "+i.Kind)
			}
			if p.Reset || p.More || !slices.Equal(got, kinds) {
				t.Fatalf("got %v (reset %v, more %v), want %v", got, p.Reset, p.More, kinds)
			}
			if err := o.Apply(p); err != nil {
				t.Fatal(err)
			}
			return p
		}

		// Two changes to one object are one item, in its newest state.
		w.exec(`UPDATE forms SET name = 'One' WHERE id = ?`, w.form)
		w.changed("form", w.form, w.project, "")
		w.exec(`UPDATE forms SET name = 'Two' WHERE id = ?`, w.form)
		w.changed("form", w.form, w.project, "")
		if p := next("put form"); !strings.Contains(string(p.Items[0].Data), "Two") {
			t.Fatal(string(p.Items[0].Data))
		}

		// A form for listed people only.
		w.exec(`UPDATE forms SET access = 'listed' WHERE id = ?`, w.form)
		w.changed("form", w.form, w.project, "")
		next("delete list", "delete form")
		has(t, &o, "entity")
		w.write(func(t *store.Tx) error {
			if _, err := t.Exec(`INSERT INTO form_access (form_id, account_id) VALUES (?, ?)`, w.form, w.person.ID); err != nil {
				return err
			}
			return t.Changed("form", w.form, w.project, "")
		})
		// The rows are older than the cursor, and still come before the form.
		next("put list", "put entity", "put entity", "put entity", "put form")

		// Rows of a list the device has, and of one it does not have.
		other := w.addList(w.project, "unused", 2)
		next()
		w.write(func(t *store.Tx) error {
			if _, err := addRow(t, w.project, list, "New"); err != nil {
				return err
			}
			_, err := addRow(t, w.project, other, "Not needed")
			return err
		})
		p := next("put entity")
		// The row goes to someone else, so it leaves this device.
		w.exec(`UPDATE entities SET owner_id = ? WHERE id = ?`, "x", p.Items[0].ID)
		w.changed("entity", p.Items[0].ID, w.project, "")
		next("delete entity")
		w.write(func(t *store.Tx) error { return t.Removed("entity", id.New(), w.project, "") })
		next("delete entity")

		hello := w.message("", w.person.ID, "Hello")
		next("put message")
		w.write(func(t *store.Tx) error {
			return errors.Join(t.DeleteMessage(hello), t.Removed("message", hello, "", ""))
		})
		next("delete message")

		// Someone else's things pass by.
		w.changed("account", w.otherPerson("Mina").ID, "", "x")
		elsewhere := testkit.Project(t, w.s, "Schools")
		w.addForm(elsewhere, "school")
		next()

		testkit.Settings(t, w.s, func(st *site.Settings) { st.Name = "Test Trust" })
		next("put site")

		// Later kinds, unknown to this version, do no harm.
		w.changed("something", id.New(), w.project, "")
		next()

		w.exec(`UPDATE forms SET status = 'closed' WHERE id = ?`, w.form)
		w.changed("form", w.form, w.project, "")
		next("delete list", "delete form")
	})
}

// The rows of a list come once, however many forms use it, and afterwards only those that have changed.
func TestListOfSeveralForms(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		list := w.addList(w.project, "villages", 300)
		w.useList(w.form, w.version, w.project, list)
		second, version := w.addForm(w.project, "second")
		w.useList(second, version, w.project, list)
		c := w.device(w.person.ID)
		var o osptest.Copy
		came := func(kind string) (n int) {
			t.Helper()
			for more := true; more; {
				p, err := c.Pull(ctx, o.Cursor, 0)
				if err != nil {
					t.Fatal(err)
				}
				for _, i := range p.Items {
					if i.Kind == kind {
						n++
					}
				}
				if err := o.Apply(p); err != nil {
					t.Fatal(err)
				}
				more = p.More
			}
			return n
		}
		if n := came("entity"); n != 300 {
			t.Fatalf("%d rows came for two forms", n)
		}
		has(t, &o, "form", w.form, second)

		third, version := w.addForm(w.project, "third")
		w.useList(third, version, w.project, list)
		if n := came("entity"); n != 0 {
			t.Fatalf("%d rows came again with another form", n)
		}
		has(t, &o, "form", w.form, second, third)

		row := strings.TrimPrefix(first(&o, "entity/"), "entity/")
		w.exec(`UPDATE entities SET label = 'New name' WHERE id = ?`, row)
		w.changed("entity", row, w.project, "")
		if n := came("entity"); n != 1 || !strings.Contains(string(o.Objects["entity/"+row]), "New name") {
			t.Fatalf("%d rows came after one was changed: %s", n, o.Objects["entity/"+row])
		}

		// The list stays as long as one form needs it.
		w.exec(`UPDATE forms SET status = 'closed' WHERE id <> ?`, third)
		w.changed("form", w.form, w.project, "")
		w.changed("form", second, w.project, "")
		if n := came("list"); n != 0 {
			t.Fatal("the list went with a form")
		}
		has(t, &o, "form", third)
		has(t, &o, "list", list)
	})
}

func first(o *osptest.Copy, prefix string) string {
	for k := range o.Objects {
		if strings.HasPrefix(k, prefix) {
			return k
		}
	}
	return ""
}

func TestPullStartsAgain(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c, other := w.device(w.person.ID), w.device(w.person.ID)
		var o osptest.Copy
		w.sync(c, &o)
		resets := func(want bool, why string) {
			t.Helper()
			p, err := c.Pull(ctx, o.Cursor, 0)
			if err != nil {
				t.Fatal(err)
			}
			if p.Reset != want {
				t.Fatalf("%s: reset is %v", why, p.Reset)
			}
			if err := o.Apply(p); err != nil {
				t.Fatal(err)
			}
		}
		resets(false, "nothing happened")

		if p, err := other.Pull(ctx, o.Cursor, 0); err != nil || !p.Reset {
			t.Fatal("the cursor of another device was taken", err)
		}
		for _, bad := range []string{"x", "%00", o.Cursor + "A", o.Cursor[:len(o.Cursor)-4], strings.Repeat("A", 5000)} {
			if p, err := c.Pull(ctx, bad, 0); err != nil || !p.Reset {
				t.Fatalf("cursor %.10q: %v", bad, err)
			}
		}

		second := testkit.Project(t, w.s, "Schools")
		form2, _ := w.addForm(second, "school")
		_, owner := testkit.Person(t, w.s, "Rina Das", authz.RoleOwner, "")
		svc := people.Service{Site: w.s}
		g, err := svc.Give(ctx, owner, w.person.ID, people.RoleGift{Role: "collector", Project: second, Rows: authz.AllRows, ExpiresAt: w.clk.Now().Add(time.Hour).UnixMilli()}, people.Origin{})
		if err != nil {
			t.Fatal(err)
		}
		resets(true, "a new role")
		has(t, &o, "form", w.form, form2)
		w.clk.Add(2 * time.Hour)
		resets(true, "the role ran out by itself")
		has(t, &o, "form", w.form)
		has(t, &o, "project", w.project)
		if err := svc.Take(ctx, owner, g.ID, people.Origin{}); err != nil {
			t.Fatal(err)
		}
		resets(true, "a role was taken")

		w.exec(`UPDATE projects SET status = 'archived' WHERE id = ?`, w.project)
		w.changed("project", w.project, w.project, "")
		resets(true, "the project was closed")
		has(t, &o, "form")
		has(t, &o, "project")
		w.exec(`UPDATE projects SET status = 'active' WHERE id = ?`, w.project)
		resets(true, "the project was opened")
		has(t, &o, "form", w.form)

		w.write(func(t *store.Tx) error { return restored(t, w.s) })
		resets(true, "the database was restored")
		w.exec(`UPDATE counters SET value = value - 1 WHERE name = 'change'`)
		resets(true, "the cursor is ahead of the server")
		w.restart()
		c.Base = w.srv.URL
		resets(false, "the program was restarted")
	})
}

// TestClosedProject checks that nothing of a closed project reaches a device, whatever its person's
// role.
func TestClosedProject(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		boss, _ := testkit.Person(t, w.s, "Rina Das", authz.RoleOwner, "")
		w.message(w.project, "", "For the project")
		for _, person := range []string{w.person.ID, boss.ID} {
			c := w.device(person)
			w.push(c, w.pack(c, w.record("Rina")), "accepted")
			var o osptest.Copy
			w.sync(c, &o)
			if first(&o, "submission/") == "" || first(&o, "message/") == "" {
				t.Fatal("the device did not get everything")
			}
			w.exec(`UPDATE projects SET status = 'archived' WHERE id = ?`, w.project)
			w.changed("project", w.project, w.project, "")
			w.sync(c, &o)
			if len(o.Objects) != 2 { // the site and the account
				t.Fatalf("%v", o.Objects)
			}
			// What still happens there goes unheard.
			w.message(w.project, "", "Too late")
			w.message(w.project, person, "Too late as well")
			w.changed("submission", w.recordOf(person), "", person)
			p, err := c.Pull(ctx, o.Cursor, 0)
			if err != nil || p.Reset || slices.ContainsFunc(p.Items, func(i osptest.Item) bool { return i.Op != "delete" }) {
				t.Fatalf("%+v %v", p, err)
			}
			w.exec(`UPDATE projects SET status = 'active' WHERE id = ?`, w.project)
			w.sync(c, &o)
			if first(&o, "submission/") == "" || first(&o, "message/") == "" {
				t.Fatal("the device did not get everything back")
			}
		}
	})
}

func (w *world) recordOf(account string) string {
	w.t.Helper()
	var sub string
	w.write(func(t *store.Tx) error {
		return t.Row(`SELECT id FROM submissions WHERE account_id = ?`, []any{account}, &sub)
	})
	return sub
}

func TestPullAfterALongTime(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		c, away := w.device(w.person.ID), w.device(w.person.ID)
		list := w.addList(w.project, "villages", 1)
		w.useList(w.form, w.version, w.project, list)
		var o, old osptest.Copy
		w.sync(c, &o)
		w.sync(away, &old)
		row := first(&o, "entity/")[len("entity/"):]
		w.exec(`UPDATE entities SET deleted_at = 1 WHERE id = ?`, row)
		w.write(func(t *store.Tx) error { return t.Removed("entity", row, w.project, "") })
		for range 100 {
			w.clk.Add(24 * time.Hour)
			if err := w.osp.Clean(ctx); err != nil {
				t.Fatal(err)
			}
			w.sync(c, &o)
		}
		has(t, &o, "entity")
		if o.Resets != 1 {
			t.Fatal("a device that kept in touch had to start again")
		}
		if n := w.count(`SELECT COUNT(*) FROM changes WHERE op = 'delete'`); n != 0 {
			t.Fatalf("%d old notes are left", n)
		}
		w.sync(away, &old)
		has(t, &old, "entity")
		if old.Resets != 2 {
			t.Fatal("a device that was away too long was not started again")
		}
	})
}

// TestNothingIsLost changes things at random between the pages of devices that pull at different
// speeds. In the end every device must hold exactly what a new device gets.
func TestNothingIsLost(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		rnd := rand.New(rand.NewPCG(1, uint64(w.s.DB.Kind())))
		var lists, forms, versions []string
		for i := range 4 {
			lists = append(lists, w.addList(w.project, fmt.Sprintf("list%d", i), 5))
			f, v := w.addForm(w.project, fmt.Sprintf("form%d", i))
			forms, versions = append(forms, f), append(versions, v)
		}
		pick := func(from []string) string { return from[rnd.IntN(len(from))] }
		change := func() {
			switch rnd.IntN(8) {
			case 0: // a new row, anywhere in the order
				l := pick(lists)
				w.write(func(t *store.Tx) error { _, err := addRow(t, w.project, l, "Added"); return err })
			case 1, 2: // a row changes, goes, or gets an owner
				set := pick([]string{`label = 'Changed'`, `deleted_at = 1`, `owner_id = 'x'`, `owner_id = NULL`})
				w.write(func(t *store.Tx) error {
					rows, err := ids(t, `SELECT id FROM entities ORDER BY id`)
					if err != nil {
						return err
					}
					row := rows[rnd.IntN(len(rows))]
					if err := t.MustChange(`UPDATE entities SET `+set+` WHERE id = ?`, row); err != nil {
						return err
					}
					return t.Changed("entity", row, w.project, "")
				})
			case 3: // a form begins to use a list, or stops
				i, l := rnd.IntN(len(forms)), pick(lists)
				w.write(func(t *store.Tx) error {
					n, err := t.Exec(`DELETE FROM form_files WHERE version_id = ? AND name = ?`, versions[i], l+".csv")
					if err == nil && n == 0 {
						_, err = t.Exec(`INSERT INTO form_files (version_id, name, type, list_id) VALUES (?, ?, 'text/csv', ?)`, versions[i], l+".csv", l)
					}
					if err != nil {
						return err
					}
					return t.Changed("form", forms[i], w.project, "")
				})
			case 4: // a form opens or closes
				f := pick(forms)
				w.exec(`UPDATE forms SET status = ? WHERE id = ?`, pick([]string{"open", "closing", "closed"}), f)
				w.changed("form", f, w.project, "")
			case 5:
				w.message(w.project, "", "News")
			case 6: // rights change now and then
				if rnd.IntN(4) == 0 {
					w.write(func(t *store.Tx) error {
						if err := t.RightsChanged(w.person.ID); err != nil {
							return err
						}
						return t.Changed("account", w.person.ID, "", w.person.ID)
					})
				}
			case 7:
				if rnd.IntN(4) == 0 {
					w.exec(`UPDATE projects SET status = ? WHERE id = ?`, pick([]string{"active", "active", "archived"}), w.project)
					w.changed("project", w.project, w.project, "")
				}
			}
		}
		type device struct {
			c     *osptest.Client
			o     osptest.Copy
			limit int
		}
		var ds []*device
		for _, limit := range []int{1, 3, 7, 50} {
			ds = append(ds, &device{c: w.device(w.person.ID), limit: limit})
		}
		for range 400 {
			change()
			d := ds[rnd.IntN(len(ds))]
			p, err := d.c.Pull(ctx, d.o.Cursor, d.limit)
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Items) > d.limit {
				t.Fatalf("%d items on a page of %d", len(p.Items), d.limit)
			}
			if rnd.IntN(10) == 0 {
				continue // the answer got lost
			}
			if err := d.o.Apply(p); err != nil {
				t.Fatal(err)
			}
		}
		w.exec(`UPDATE projects SET status = 'active' WHERE id = ?`, w.project)
		var want osptest.Copy
		w.sync(w.device(w.person.ID), &want)
		for _, d := range ds {
			if err := d.c.Sync(ctx, &d.o, d.limit); err != nil {
				t.Fatal(err)
			}
			sameObjects(t, &d.o, &want)
		}
		if len(want.Objects) < 10 {
			t.Fatal("the test ended with too little to compare")
		}
	})
}

// TestChangesWhilePulling is the same with real concurrency: several writers commit at once while
// devices pull.
func TestChangesWhilePulling(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		w.slow.Store(true) // the clock is moved by hand below
		list := w.addList(w.project, "villages", 200)
		w.useList(w.form, w.version, w.project, list)
		var rows []string
		w.write(func(t *store.Tx) (err error) { rows, err = ids(t, `SELECT id FROM entities ORDER BY id`); return err })
		devices := []*osptest.Client{w.device(w.person.ID), w.device(w.person.ID)}

		var writers, readers sync.WaitGroup
		var done atomic.Bool
		for n := range 4 {
			writers.Go(func() {
				for i := range 60 {
					w.clk.Add(50 * time.Millisecond)
					row := rows[(n*60+i*7)%len(rows)]
					err := w.s.DB.Write(ctx, func(t *store.Tx) error {
						if i%3 == 0 {
							_, err := addRow(t, w.project, list, "Added")
							return err
						}
						if err := t.MustChange(`UPDATE entities SET label = ?, owner_id = ? WHERE id = ?`, fmt.Sprint(n, i), []any{nil, "x"}[i%2], row); err != nil {
							return err
						}
						return t.Changed("entity", row, w.project, "")
					})
					if err != nil {
						t.Error(err)
						return
					}
				}
			})
		}
		copies := make([]osptest.Copy, len(devices))
		for n, c := range devices {
			readers.Go(func() {
				for !done.Load() {
					w.clk.Add(50 * time.Millisecond)
					p, err := c.Pull(ctx, copies[n].Cursor, 5+n*20)
					if osptest.Code(err) == "too_fast" {
						continue
					}
					if err == nil {
						err = copies[n].Apply(p)
					}
					if err != nil {
						t.Error(err)
						return
					}
				}
			})
		}
		writers.Wait()
		done.Store(true)
		readers.Wait()
		w.slow.Store(false)
		var want osptest.Copy
		w.sync(w.device(w.person.ID), &want)
		for n, c := range devices {
			w.sync(c, &copies[n])
			sameObjects(t, &copies[n], &want)
			if copies[n].Resets != 1 {
				t.Fatal("started again without need")
			}
		}
	})
}

func TestManyLists(t *testing.T) {
	s, clk := testkit.Open(t, "")
	w := newWorld(t, s, clk)
	c := w.device(w.person.ID)
	var o osptest.Copy
	w.sync(c, &o)
	var lists []string
	for i := range 101 {
		l := w.addList(w.project, fmt.Sprintf("l%d", i), 1)
		w.useList(w.form, w.version, w.project, l)
		lists = append(lists, l)
		if i == 99 {
			w.sync(c, &o)
			has(t, &o, "list", lists...)
			if o.Resets != 1 {
				t.Fatal("started again without need")
			}
		}
	}
	w.sync(c, &o)
	has(t, &o, "list", lists...)
	if len(o.Cursor) > 4000 {
		t.Fatalf("cursor of %d characters", len(o.Cursor))
	}
	w.write(func(t *store.Tx) error { _, err := addRow(t, w.project, lists[0], "New"); return err })
	w.sync(c, &o)
	w.exec(`DELETE FROM form_files WHERE list_id = ?`, lists[0])
	w.changed("form", w.form, w.project, "")
	w.sync(c, &o)
	has(t, &o, "list", lists[1:]...)
	var want osptest.Copy
	w.sync(w.device(w.person.ID), &want)
	sameObjects(t, &o, &want)
}

func TestPagesAreBounded(t *testing.T) {
	s, clk := testkit.Open(t, "")
	w := newWorld(t, s, clk)
	list := w.addList(w.project, strings.Repeat("a long label ", 200), 300)
	w.useList(w.form, w.version, w.project, list)
	c := w.device(w.person.ID)
	var o osptest.Copy
	for {
		p, err := c.Pull(ctx, o.Cursor, 1000)
		if err != nil {
			t.Fatal(err)
		}
		size := 0
		for _, i := range p.Items {
			size += len(i.Data)
		}
		if size > 270<<10 {
			t.Fatalf("page of %d bytes", size)
		}
		if err := o.Apply(p); err != nil {
			t.Fatal(err)
		}
		if !p.More {
			break
		}
	}
	if o.Pages < 3 || len(o.Objects) < 300 {
		t.Fatal(o.Pages, len(o.Objects))
	}
	for _, bad := range []string{"0", "1001", "-1", "x"} {
		_, err := c.Do(ctx, "GET", "/osp/v1/pull?limit="+bad, nil, nil)
		wantCode(t, err, "limit_invalid")
	}
	// Pages travel compressed when the device can read that. The signature is over the plain body.
	path := "/osp/v1/pull"
	signed, err := c.Sign("GET", path, id.Token(16), nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := http.NewRequestWithContext(ctx, "GET", w.srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Obhijatra-Request", signed)
	r.Header.Set("Accept-Encoding", "gzip")
	res, err := w.srv.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.Header.Get("Content-Encoding") != "gzip" {
		t.Fatal("not compressed")
	}
}

func TestBlobs(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		body := strings.Repeat("0123456789", 20_000)
		sha, _, err := w.s.Blobs.Put(ctx, strings.NewReader(body), 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		c := w.device(w.person.ID)
		_, err = c.Blob(ctx, sha, 0)
		wantCode(t, err, "not_found") // it exists, but belongs to nothing this device may have
		w.forms.files[sha] = w.form
		if b, err := c.Blob(ctx, sha, 0); err != nil || string(b) != body {
			t.Fatal(len(b), err)
		}
		if b, err := c.Blob(ctx, sha, 150_003); err != nil || string(b) != body[150_003:] {
			t.Fatal(len(b), err)
		}
		// A device whose half of a file is longer than the file must start again.
		_, err = c.Blob(ctx, sha, 200_000)
		wantCode(t, err, "range_invalid")
		var pr osptest.Problem
		if !errors.As(err, &pr) || pr.Status != 416 || pr.Header.Get("Content-Range") != "bytes */200000" || pr.Header.Get("Content-Type") != "application/problem+json" {
			t.Fatal(err)
		}
		_, err = c.Blob(ctx, "../../keys.json", 0)
		wantCode(t, err, "not_found")
		_, err = c.Blob(ctx, strings.Repeat("0", 64), 0)
		wantCode(t, err, "not_found")
		w.exec(`UPDATE forms SET status = 'closed' WHERE id = ?`, w.form)
		_, err = c.Blob(ctx, sha, 0)
		wantCode(t, err, "not_found")
	})
}

// While a device fetches everything, somebody publishes a form with a list of its own. The connection can
// break after any page, and the device must never have the form without the list.
func TestFormWithAListAddedDuringACompleteState(t *testing.T) {
	each(t, func(t *testing.T, w *world) {
		w.useList(w.form, w.version, w.project, w.addList(w.project, "villages", 17))
		for i := range 11 {
			w.addForm(w.project, fmt.Sprintf("form%d", i))
		}
		c := w.device(w.person.ID)
		for changeAt := range 14 { // so that every stage has its turn
			var o osptest.Copy
			form, list := "", ""
			for more := true; more; {
				if o.Pages == changeAt {
					list = w.addList(w.project, fmt.Sprintf("list%d", changeAt), 6)
					f, version := w.addForm(w.project, fmt.Sprintf("added%d", changeAt))
					w.useList(f, version, w.project, list)
					form = f
				}
				p, err := c.Pull(ctx, o.Cursor, 5)
				if err != nil {
					t.Fatal(err)
				}
				if err := o.Apply(p); err != nil {
					t.Fatal(err)
				}
				more = p.More
				rows := 0
				for k, v := range o.Objects {
					if strings.HasPrefix(k, "entity/") && strings.Contains(string(v), list) {
						rows++
					}
				}
				if o.Objects["form/"+form] != nil && (o.Objects["list/"+list] == nil || rows != 6) {
					t.Fatalf("published before page %d: after page %d the device has the form, and %d of the 6 rows of its list", changeAt+1, o.Pages, rows)
				}
			}
			if o.Resets != 1 || o.Objects["form/"+form] == nil || len(under(&o, "form/")) != 13+changeAt {
				t.Fatalf("published before page %d: %d resets, %d forms", changeAt+1, o.Resets, len(under(&o, "form/")))
			}
		}
	})
}
