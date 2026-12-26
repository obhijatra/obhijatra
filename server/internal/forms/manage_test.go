// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package forms_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestUpdate(t *testing.T) {
	each(t, func(d *desk) {
		f := d.create(wells)
		good := forms.Change{Name: " All  wells ", Status: forms.StatusDraft, Access: forms.AccessProject, Settings: forms.Settings{KeepSentDays: 7, AllowEditSent: true}}
		if err := d.f.Update(ctx, f.ID, good, d.by); err != nil {
			d.t.Fatal(err)
		}
		got := d.form(f.ID)
		if s, err := forms.SettingsOf(got); err != nil || s != good.Settings || got.Name != "All wells" {
			d.t.Errorf("%+v %v", got, err)
		}
		if d.heard(f.ID, 0) != "" {
			d.t.Error("devices heard about a form that was never published")
		}
		open := good
		open.Status = forms.StatusOpen
		d.is(d.f.Update(ctx, f.ID, open, d.by), forms.ErrNotPublished)
		d.publish(f.ID)
		d.invalid(d.f.Update(ctx, f.ID, good, d.by), "status", "choice") // back to draft
		for _, status := range []string{forms.StatusClosing, forms.StatusClosed, forms.StatusOpen} {
			since, c := d.cursor(), open
			c.Status = status
			if err := d.f.Update(ctx, f.ID, c, d.by); err != nil || d.form(f.ID).Status != status || d.heard(f.ID, since) != "put" {
				d.t.Error(status, err)
			}
		}
		for _, x := range []struct {
			change      func(*forms.Change)
			field, code string
		}{
			{func(c *forms.Change) { c.Name = " \x00 " }, "name", "name_invalid"},
			{func(c *forms.Change) { c.Name = strings.Repeat("a", 201) }, "name", "name_invalid"},
			{func(c *forms.Change) { c.Access = "everyone" }, "access", "choice"},
			{func(c *forms.Change) { c.Status = "" }, "status", "choice"},
			{func(c *forms.Change) { c.Settings.KeepSentDays = -1 }, "settings.keep_sent_days", "range"},
			{func(c *forms.Change) { c.Settings.KeepSentDays = 3651 }, "settings.keep_sent_days", "range"},
		} {
			c := open
			x.change(&c)
			d.invalid(d.f.Update(ctx, f.ID, c, d.by), x.field, x.code)
		}
		d.is(d.f.Update(ctx, id.New(), open, d.by), store.ErrNotFound)
	})
}

func TestEncryption(t *testing.T) {
	each(t, func(d *desk) {
		key := func() string {
			k, err := crypto.NewSealer()
			if err != nil {
				d.t.Fatal(err)
			}
			return k.Recipient()
		}
		f, one, two := d.create(wells), key(), key()
		set := func(mode string, keys ...string) error {
			return d.f.SetEncryption(ctx, f.ID, store.FormEncryption{Mode: mode, Recipients: keys}, d.by)
		}
		if e := d.f.Encryption(d.form(f.ID)); e.Mode != forms.ModeSealed || e.Recipients != nil { // a device uses the server's own keys
			d.t.Errorf("%+v", e)
		}
		d.invalid(set("plain"), "mode", "choice")
		d.invalid(set(forms.ModeSealed, one), "recipients", "not_used")
		d.invalid(set(forms.ModeE2EE), "recipients", "count")
		d.invalid(set(forms.ModeE2EE, make([]string, 10)...), "recipients", "count")
		d.invalid(set(forms.ModeE2EE, one, " "+one), "recipients", "twice")
		d.invalid(set(forms.ModeE2EE, "age1"+strings.Repeat("q", 58)), "recipients", "key_invalid")
		named := func(mode string, names []string, keys ...string) error {
			return d.f.SetEncryption(ctx, f.ID, store.FormEncryption{Mode: mode, Recipients: keys, Holders: names}, d.by)
		}
		d.invalid(named(forms.ModeSealed, []string{"Asha Roy"}), "holders", "not_used")
		d.invalid(named(forms.ModeE2EE, []string{"Asha Roy"}, one, two), "holders", "count")
		d.invalid(named(forms.ModeE2EE, []string{"Asha Roy", " "}, one, two), "holders", "name_invalid")
		d.publish(f.ID)
		since := d.cursor()
		if err := named(forms.ModeE2EE, []string{" Asha  Roy ", "Bina Sen"}, " "+one+"\n", two); err != nil {
			d.t.Fatal(err)
		}
		if e := d.form(f.ID).Encryption; !slices.Equal(e.Holders, []string{"Asha Roy", "Bina Sen"}) {
			d.t.Errorf("%+v", e)
		}
		// Phones get the keys, not the names.
		if e := d.f.Encryption(d.form(f.ID)); e.Mode != forms.ModeE2EE || !slices.Equal(e.Recipients, []string{one, two}) || e.Holders != nil || d.heard(f.ID, since) != "put" {
			d.t.Errorf("%+v", e)
		}
		if err := set(forms.ModeSealed); err != nil { // no records yet
			d.t.Error(err)
		}
		if err := set(forms.ModeE2EE, one); err != nil {
			d.t.Error(err)
		}
		d.record(d.form(f.ID))
		d.write(func(tx *store.Tx) error { // even a deleted record was promised to be unreadable
			return tx.MustChange(`UPDATE submissions SET deleted_at = 1 WHERE form_id = ?`, f.ID)
		})
		d.is(set(forms.ModeSealed), forms.ErrEncryptionFixed)
		if err := set(forms.ModeE2EE, two); err != nil { // exchanging a key stays possible
			d.t.Error(err)
		}
		var details string
		d.read(func(tx *store.Tx) error {
			return tx.Row(`SELECT details FROM audit_log WHERE object_id = ? ORDER BY seq DESC LIMIT 1`, []any{f.ID}, &details)
		})
		if strings.Contains(details, two) || !strings.Contains(details, `"keys_were":["`+crypto.Fingerprint(one)+`"]`) {
			d.t.Error(details)
		}
	})
}

func TestPeople(t *testing.T) {
	each(t, func(d *desk) {
		f := d.create(wells)
		d.publish(f.ID)
		on, off := d.person("Asha Roy", "collector", d.project), d.person("Bina Sen", "collector", d.project)
		everywhere := d.person("Head Office", "owner", "")
		stranger := d.person("Else Where", "collector", testkit.Project(d.t, d.s, "Schools"))
		for _, wrong := range []string{stranger.Account, id.New(), "", "x\x00"} {
			d.invalid(d.f.SetPeople(ctx, f.ID, forms.AccessListed, []string{on.Account, wrong}, d.by), "people", "not_in_team")
		}
		since := d.cursor()
		if err := d.f.SetPeople(ctx, f.ID, forms.AccessListed, []string{on.Account, everywhere.Account, on.Account}, d.by); err != nil {
			d.t.Fatal(err)
		}
		if d.heard(f.ID, since) != "put" {
			d.t.Error("devices were not told")
		}
		may := func(who authz.Principal, want bool) {
			d.t.Helper()
			d.read(func(tx *store.Tx) error {
				if got, err := d.f.MayFill(tx, who, d.form(f.ID)); got != want || err != nil {
					d.t.Errorf("%s: %v %v", who.Name, got, err)
				}
				return nil
			})
		}
		may(off, false)
		// For a form that everybody gets, the list is neither looked at nor changed.
		if err := d.f.SetPeople(ctx, f.ID, forms.AccessProject, []string{stranger.Account}, d.by); err != nil {
			d.t.Fatal(err)
		}
		may(off, true)
		d.invalid(d.f.SetPeople(ctx, f.ID, "all", nil, d.by), "access", "choice")
		if err := d.f.Update(ctx, f.ID, forms.Change{Name: "W", Status: forms.StatusOpen, Access: forms.AccessListed}, d.by); err != nil {
			d.t.Fatal(err)
		}
		may(on, true) // the list is still there
		may(off, false)
		may(everywhere, true)
		may(stranger, false)
		link := authz.Principal{Kind: "link", Only: []authz.Cap{authz.SubmissionCreate}, Grants: []authz.Grant{{Project: d.project, Caps: []authz.Cap{authz.SubmissionCreate}, Rows: authz.AllRows}}}
		may(link, true)
		viewer := d.person("Only Looks", "viewer", d.project)
		if err := d.f.SetPeople(ctx, f.ID, forms.AccessListed, []string{viewer.Account}, d.by); err != nil {
			d.t.Fatal(err)
		}
		may(viewer, false) // being on the list gives no rights
		may(on, false)
	})
}

// TestListsMove changes who may fill in a form that reads a list. Their devices must ask again which
// rows they may have; for a form without lists that would be a waste.
func TestListsMove(t *testing.T) {
	each(t, func(d *desk) {
		with, without := wells, xf{id: "plain", version: "1", questions: []string{"a string"}}
		with.files = []string{"villages.csv"}
		list, plain := d.create(with, forms.File{Name: "villages.csv", List: d.sharedList("villages")}), d.create(without)
		d.publish(list.ID)
		d.publish(plain.ID)
		person := d.person("Asha Roy", "collector", d.project).Account
		open := forms.Change{Name: "W", Status: forms.StatusOpen, Access: forms.AccessProject}
		change := func(edit func(*forms.Change)) func(string) error {
			return func(form string) error {
				edit(&open)
				return d.f.Update(ctx, form, open, d.by)
			}
		}
		asked := func(what, form string, want bool, do func(form string) error) {
			d.t.Helper()
			before := d.rights()
			if err := do(form); err != nil {
				d.t.Fatal(what, err)
			}
			if (d.rights() != before) != want {
				d.t.Errorf("%s: devices ask again: %v, want %v", what, !want, want)
			}
		}
		for _, x := range []struct {
			name  string
			do    func(form string) error
			moves bool
		}{
			{"another name", change(func(c *forms.Change) { c.Name = "X" }), false},
			{"closing", change(func(c *forms.Change) { c.Status = forms.StatusClosing }), false},
			{"closed", change(func(c *forms.Change) { c.Status = forms.StatusClosed }), true},
			{"open", change(func(c *forms.Change) { c.Status = forms.StatusOpen }), true},
			{"listed", change(func(c *forms.Change) { c.Access = forms.AccessListed }), true},
			{"people", func(form string) error { return d.f.SetPeople(ctx, form, forms.AccessListed, []string{person}, d.by) }, true},
		} {
			asked(x.name, plain.ID, false, x.do)
			asked(x.name, list.ID, x.moves, x.do)
		}
		changed := func(string) error {
			return d.s.DB.Write(ctx, func(tx *store.Tx) error { return d.f.ProjectChanged(tx, d.project) })
		}
		remove := func(form string) error { return d.f.Delete(ctx, form, d.by) }
		asked("archived", "", true, changed)
		asked("deleted", plain.ID, false, remove)
		asked("deleted", list.ID, true, remove)
		asked("archived without lists", "", false, changed)
	})
}

// TestArchivedProject tries every change to the forms of a project that is archived.
func TestArchivedProject(t *testing.T) {
	each(t, func(d *desk) {
		f := d.create(wells)
		d.publish(f.ID)
		if err := d.save(f.ID, with(wells, "2", "depth int")); err != nil {
			d.t.Fatal(err)
		}
		draft := forms.Draft{XForm: d.upload(xf{id: "other", version: "1"}.String())}
		set := func(status string) {
			d.write(func(tx *store.Tx) error {
				return tx.MustChange(`UPDATE projects SET status = ? WHERE id = ?`, status, d.project)
			})
		}
		set("archived")
		since := d.cursor()
		_, _, err := d.f.Upload(ctx, d.project, strings.NewReader("x"), d.by)
		d.is(err, forms.ErrArchived)
		_, err = d.f.Create(ctx, d.project, "", draft, d.by)
		d.is(err, forms.ErrArchived)
		_, err = d.f.Publish(ctx, f.ID, forms.Publication{Draft: d.draftAt(f.ID), AcceptDangers: true}, d.by)
		d.is(err, forms.ErrArchived)
		for name, err := range map[string]error{
			"save":       d.f.SaveDraft(ctx, f.ID, draft, d.by),
			"discard":    d.f.DiscardDraft(ctx, f.ID, d.by),
			"update":     d.f.Update(ctx, f.ID, forms.Change{Name: "W", Status: forms.StatusClosed, Access: forms.AccessProject}, d.by),
			"people":     d.f.SetPeople(ctx, f.ID, forms.AccessListed, nil, d.by),
			"encryption": d.f.SetEncryption(ctx, f.ID, store.FormEncryption{Mode: forms.ModeSealed}, d.by),
			"delete":     d.f.Delete(ctx, f.ID, d.by),
		} {
			if !errors.Is(err, forms.ErrArchived) {
				d.t.Errorf("%s: %v", name, err)
			}
		}
		if d.cursor() != since || d.form(f.ID).Status != forms.StatusOpen {
			d.t.Error("something changed")
		}
		set("active")
		d.publish(f.ID)
	})
}

func TestDelete(t *testing.T) {
	each(t, func(d *desk) {
		f, never := d.create(wells), d.create(xf{id: "never", version: "1"})
		v := d.publish(f.ID)
		if err := d.f.Delete(ctx, f.ID, d.by); err != nil {
			d.t.Fatal(err)
		}
		if d.heard(f.ID, 0) != "delete" {
			d.t.Error("devices were not told")
		}
		d.is(d.f.Delete(ctx, f.ID, d.by), store.ErrNotFound)
		d.is(d.f.SaveDraft(ctx, f.ID, forms.Draft{XForm: d.upload(wells.String())}, d.by), store.ErrNotFound)
		d.read(func(tx *store.Tx) error {
			// Records that were begun before can still arrive.
			f, _, schema, err := d.f.Version(tx, v.ID)
			if err != nil || !f.Deleted || schema == nil {
				d.t.Error("the version of a deleted form cannot be read", err)
			}
			return nil
		})
		if err := d.f.Delete(ctx, never.ID, d.by); err != nil || d.heard(never.ID, 0) != "" {
			d.t.Error(err, "devices heard about a form they never had")
		}
		d.clk.Add(48 * 3600e9)
		if n, err := d.f.CleanUploads(ctx); n != 0 || err != nil {
			d.t.Error("files of a deleted form, which has records, were removed", n, err)
		}
	})
}

func TestDevices(t *testing.T) {
	each(t, func(d *desk) {
		form := wells
		form.files = []string{"logo.png", "villages.csv"}
		logo, list := d.upload("a picture"), d.sharedList("villages")
		f := d.create(form, forms.File{Name: "logo.png", SHA: logo}, forms.File{Name: "villages.csv", List: list})
		asha, viewer := d.person("Asha Roy", "collector", d.project), d.person("Only Looks", "viewer", d.project)
		stranger := d.person("Else Where", "collector", testkit.Project(d.t, d.s, "Schools"))
		xformSHA := d.check(f.ID).Draft.XFormSHA
		sees := func(who authz.Principal, want bool) {
			d.t.Helper()
			d.read(func(tx *store.Tx) error {
				data, ok, err := d.f.ForDevice(tx, who, f.ID)
				if ok != want || err != nil || (data != nil) != want {
					d.t.Errorf("%s: %v %s %v", who.Name, ok, data, err)
				}
				ids, err := d.f.VisibleTo(tx, who)
				if slices.Contains(ids, f.ID) != want || ids == nil || err != nil {
					d.t.Errorf("%s: %v %v", who.Name, ids, err)
				}
				for _, sha := range []string{logo, xformSHA} {
					if ok, err := d.f.MayReadFile(tx, who, sha); ok != want || err != nil {
						d.t.Errorf("%s: file %v %v", who.Name, ok, err)
					}
				}
				return nil
			})
		}
		sees(asha, false)
		v := d.publish(f.ID)
		sees(asha, true)
		sees(d.by.Who, true)
		sees(viewer, false)
		sees(stranger, false)
		sees(authz.Principal{}, false)

		var got, want any
		d.read(func(tx *store.Tx) error {
			data, _, err := d.f.ForDevice(tx, asha, f.ID)
			if err != nil {
				return err
			}
			if ok, err := d.f.MayReadFile(tx, asha, strings.Repeat("0", 64)); ok || err != nil {
				d.t.Error("a file nobody knows can be read", err)
			}
			return json.Unmarshal(data, &got)
		})
		if err := json.Unmarshal([]byte(`{"project":"`+d.project+`","xml_form_id":"wells","name":"Wells 1","titles":{"":"Wells 1"},"version_id":"`+v.ID+`","version":"1","state":"open",
			"xform":{"sha256":"`+xformSHA+`","size":`+store.JSON(len(form.String()))+`},
			"attachments":[{"name":"logo.png","sha256":"`+logo+`","size":9,"type":"image/png"},{"name":"villages.csv","list":"`+list+`"}],
			"encryption":{"mode":"sealed"},"settings":{"auto_send":true,"keep_sent_days":30,"allow_edit_sent":false}}`), &want); err != nil {
			d.t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			d.t.Errorf("\n%s\n%s", store.JSON(got), store.JSON(want))
		}

		update := func(status, access string) {
			d.t.Helper()
			if err := d.f.Update(ctx, f.ID, forms.Change{Name: "W", Status: status, Access: access}, d.by); err != nil {
				d.t.Fatal(err)
			}
		}
		update(forms.StatusClosing, forms.AccessProject)
		sees(asha, true)
		update(forms.StatusClosed, forms.AccessProject)
		sees(asha, false)
		update(forms.StatusOpen, forms.AccessListed)
		sees(asha, false)
		if err := d.f.SetPeople(ctx, f.ID, forms.AccessListed, []string{asha.Account}, d.by); err != nil {
			d.t.Fatal(err)
		}
		sees(asha, true)

		since := d.cursor()
		d.write(func(tx *store.Tx) error {
			if err := tx.MustChange(`UPDATE projects SET status = 'archived' WHERE id = ?`, d.project); err != nil {
				return err
			}
			return d.f.ProjectChanged(tx, d.project)
		})
		sees(asha, false)
		if d.heard(f.ID, since) != "put" {
			d.t.Error("devices were not told that the project was archived")
		}
		d.write(func(tx *store.Tx) error {
			return tx.MustChange(`UPDATE projects SET status = 'active' WHERE id = ?`, d.project)
		})
		sees(asha, true)
		if err := d.f.Delete(ctx, f.ID, d.by); err != nil {
			d.t.Fatal(err)
		}
		sees(asha, false)
	})
}

// TestNewVersionReplacesFiles checks that devices can read only what the current version uses.
func TestNewVersionReplacesFiles(t *testing.T) {
	each(t, func(d *desk) {
		first, second := d.upload("first"), d.upload("second")
		f := d.create(wells, forms.File{Name: "a.csv", SHA: first})
		d.publish(f.ID)
		if err := d.save(f.ID, with(wells, "2", "depth int", "owner string"), forms.File{Name: "a.csv", SHA: second}); err != nil {
			d.t.Fatal(err)
		}
		reads := func(sha string, want bool) {
			d.t.Helper()
			d.read(func(tx *store.Tx) error {
				if ok, err := d.f.MayReadFile(tx, d.by.Who, sha); ok != want || err != nil {
					d.t.Error(ok, err)
				}
				return nil
			})
		}
		reads(first, true)
		reads(second, false)
		d.publish(f.ID)
		reads(first, false)
		reads(second, true)
	})
}
