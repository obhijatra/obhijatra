// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package forms_test

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

func TestPublish(t *testing.T) {
	each(t, func(d *desk) {
		f := d.create(wells)
		d.read(func(tx *store.Tx) error {
			v, err := tx.FormDraft(f.ID)
			if err != nil {
				return err
			}
			_, _, _, err = d.f.Version(tx, v.ID)
			d.is(err, store.ErrNotFound) // a draft is not a version yet
			return nil
		})
		since := d.cursor()
		v, err := d.f.Publish(ctx, f.ID, forms.Publication{Draft: d.draftAt(f.ID), Notes: "for the\x00 field\n"}, d.by)
		if err != nil {
			d.t.Fatal(err)
		}
		if v.State != "published" || v.Notes != "for the field" || v.PublishedBy != d.by.Who.Account || v.PublishedAt != d.s.Clock.Ms() {
			d.t.Errorf("%+v", v)
		}
		if got := d.form(f.ID); got.Status != forms.StatusOpen || got.CurrentVersion != v.ID {
			d.t.Errorf("%+v", got)
		}
		if d.heard(f.ID, since) != "put" {
			d.t.Error("devices were not told")
		}
		_, err = d.f.Publish(ctx, f.ID, forms.Publication{Draft: 1}, d.by)
		d.is(err, forms.ErrNoDraft)
		for range 2 { // the second time from the cache
			d.read(func(tx *store.Tx) error {
				form, version, schema, err := d.f.Version(tx, v.ID)
				if err != nil {
					return err
				}
				if _, ok := schema.Field("depth"); !ok || form.ID != f.ID || version.Version != "1" || schema.ID != "wells" {
					d.t.Errorf("%+v %+v", form, version)
				}
				return nil
			})
		}

		// A second version, saved while the first is in use.
		d.clk.Add(time.Hour)
		if err := d.save(f.ID, wells); err != nil {
			d.t.Fatal(err)
		}
		if b := d.check(f.ID).Blocks; !slices.Equal(b, []string{"version_taken"}) {
			d.t.Error(b)
		}
		_, err = d.f.Publish(ctx, f.ID, forms.Publication{Draft: d.draftAt(f.ID)}, d.by)
		d.invalid(err, "version", "version_taken")
		if err := d.save(f.ID, with(wells, "", "depth int", "owner string")); err != nil {
			d.t.Fatal(err)
		}
		_, err = d.f.Publish(ctx, f.ID, forms.Publication{Draft: d.draftAt(f.ID)}, d.by)
		d.invalid(err, "version", "version_needed")
		if err := d.save(f.ID, with(wells, "2", "depth int", "owner string", "colour string")); err != nil {
			d.t.Fatal(err)
		}
		if c := d.check(f.ID).Changes; len(c) != 1 || c[0].Code != "added" || c[0].Level != xform.Safe {
			d.t.Errorf("%+v", c)
		}
		_, err = d.f.Publish(ctx, f.ID, forms.Publication{Draft: d.draftAt(f.ID), Notes: strings.Repeat("a", 2001)}, d.by)
		d.invalid(err, "notes", "length")
		second, err := d.f.Publish(ctx, f.ID, forms.Publication{Draft: d.draftAt(f.ID)}, d.by)
		if err != nil {
			d.t.Fatal(err)
		}
		d.read(func(tx *store.Tx) error {
			vs, err := tx.FormVersions(f.ID)
			if len(vs) != 2 || vs[0].ID != second.ID || vs[1].ID != v.ID {
				d.t.Errorf("%+v", vs)
			}
			return err
		})
	})
}

func TestDangersAreAccepted(t *testing.T) {
	each(t, func(d *desk) {
		f := d.create(wells)
		d.publish(f.ID)
		try := func(p forms.Publication) error {
			p.Draft = d.draftAt(f.ID)
			_, err := d.f.Publish(ctx, f.ID, p, d.by)
			return err
		}
		if err := d.save(f.ID, with(wells, "2", "depth int")); err != nil { // owner is gone
			d.t.Fatal(err)
		}
		if err := try(forms.Publication{}); err != nil {
			d.t.Error("a question less is safe:", err)
		}
		if err := d.save(f.ID, with(wells, "3", "depth string")); err != nil {
			d.t.Fatal(err)
		}
		d.is(try(forms.Publication{}), forms.ErrWarnings)
		if err := try(forms.Publication{AcceptWarnings: true}); err != nil {
			d.t.Error(err)
		}
		if err := d.save(f.ID, with(wells, "4", "depth date")); err != nil {
			d.t.Fatal(err)
		}
		d.is(try(forms.Publication{AcceptWarnings: true}), forms.ErrDangers)
		if err := try(forms.Publication{AcceptDangers: true}); err != nil {
			d.t.Error(err)
		}
		var details string
		d.read(func(tx *store.Tx) error {
			return tx.Row(`SELECT details FROM audit_log WHERE object_id = ? ORDER BY seq DESC LIMIT 1`, []any{f.ID}, &details)
		})
		if !strings.Contains(details, "accepted_dangers") || !strings.Contains(details, "depth: string → date") {
			d.t.Error(details)
		}
	})
}

// A name that comes back finds the answers of earlier versions in its place, whatever the current
// version says.
func TestNamesThatComeBack(t *testing.T) {
	each(t, func(d *desk) {
		f := d.create(with(wells, "1", "depth int", "owner string", "crew repeat"))
		d.publish(f.ID)
		save := func(version string, questions ...string) string {
			if err := d.save(f.ID, with(wells, version, questions...)); err != nil {
				d.t.Fatal(err)
			}
			var said []string
			for _, c := range d.check(f.ID).Changes {
				said = append(said, fmt.Sprintf("%s %s %s %s>%s", c.Level, c.Path, c.Code, c.From, c.To))
			}
			return strings.Join(said, "\n")
		}
		save("2", "depth int")
		d.publish(f.ID)
		if got := save("3", "depth int", "owner repeat", "crew date", "new int"); got != `safe owner added >
safe owner/x added >
safe crew added >
safe new added >
danger owner shape value>repeat
danger crew shape repeat>value` {
			d.t.Error(got)
		}
		_, err := d.f.Publish(ctx, f.ID, forms.Publication{Draft: d.draftAt(f.ID)}, d.by)
		d.is(err, forms.ErrDangers)
		// What was accepted once is not asked again: only the newest version with the name counts.
		if _, err := d.f.Publish(ctx, f.ID, forms.Publication{Draft: d.draftAt(f.ID), AcceptDangers: true}, d.by); err != nil {
			d.t.Fatal(err)
		}
		save("4", "depth int")
		d.publish(f.ID)
		if got := save("5", "depth int", "owner repeat", "new decimal"); got != `safe owner added >
safe owner/x added >
safe new added >
warn new type_wider int>decimal` {
			d.t.Error(got)
		}
	})
}

// unreadable gives a version a schema that cannot be read, apart from the paths of its fields.
func unreadable(tx *store.Tx, v store.FormVersion, fields ...xform.Field) error {
	schema := store.JSON(map[string]any{"id": 5, "fields": fields})
	return tx.MustChange(`UPDATE form_versions SET schema = `+tx.Kind().JSONParam()+` WHERE id = ?`, schema, v.ID)
}

// version publishes a version past the service, which therefore does not know its schema yet.
func (d *desk) version(f store.Form, text string, fields ...xform.Field) store.FormVersion {
	return datatest.Version(d.t, d.s, f, &xform.Schema{ID: f.XMLFormID, Version: text, Fields: fields})
}

var (
	depth = xform.Field{Path: "depth", Kind: xform.KindValue, Type: "int", Label: xform.Text{"": "depth"}}
	owner = xform.Field{Path: "owner", Kind: xform.KindValue, Type: "string", Label: xform.Text{"": "owner"}}
)

// TestEarlierVersionsAreReadForNamesThatComeBackOnly makes reading certain versions fail: with a long
// list of choices and many versions it would take seconds.
func TestEarlierVersionsAreReadForNamesThatComeBackOnly(t *testing.T) {
	each(t, func(d *desk) {
		f := datatest.Form(d.t, d.s, d.project, wells.id, "")
		first, last, without := d.version(f, "1", depth, owner), d.version(f, "2", depth, owner), d.version(f, "3", depth)
		d.version(f, "4", depth)
		d.write(func(tx *store.Tx) error {
			return errors.Join(unreadable(tx, first, depth, owner), unreadable(tx, without, depth))
		})
		changes := func(questions ...string) string {
			if err := d.save(f.ID, with(wells, "5", questions...)); err != nil {
				d.t.Fatal(err)
			}
			var said []string
			for _, c := range d.check(f.ID).Changes {
				said = append(said, c.Level+" "+c.Path+" "+c.Code)
			}
			return strings.Join(said, ", ")
		}
		if got := changes("depth int"); got != "" {
			d.t.Error(got)
		}
		if got := changes("depth int", "new int"); got != "safe new added" {
			d.t.Error(got)
		}
		if got := changes("depth int", "owner int", "new int"); got != "safe owner added, safe new added, danger owner type" {
			d.t.Error(got)
		}
		if forms.Known(last.ID) {
			d.t.Error("a version that no record needs takes room in the cache")
		}
	})
}

// TestPublishingComparesFirst: nobody can save anything while a form is being published, so what may take
// long is done before.
func TestPublishingComparesFirst(t *testing.T) {
	each(t, func(d *desk) {
		publish := func(meanwhile func(*store.Tx, store.Form, store.FormVersion) error) error {
			f := datatest.Form(d.t, d.s, d.project, id.New(), "")
			current := d.version(f, "1", depth)
			form := with(wells, "2", "depth int")
			form.id = f.XMLFormID
			if err := d.save(f.ID, form); err != nil {
				d.t.Fatal(err)
			}
			p := forms.Publication{Draft: d.draftAt(f.ID)}
			done := make(chan error, 1)
			d.write(func(tx *store.Tx) error {
				go func() {
					_, err := d.f.Publish(ctx, f.ID, p, d.by)
					done <- err
				}()
				for until := time.Now().Add(10 * time.Second); !forms.Known(current.ID); time.Sleep(time.Millisecond) {
					if time.Now().After(until) {
						d.t.Error("publishing waits for its turn before it compares")
						return nil
					}
				}
				return meanwhile(tx, f, current)
			})
			return <-done
		}
		if err := publish(func(tx *store.Tx, f store.Form, current store.FormVersion) error {
			draft, err := tx.FormDraft(f.ID)
			if err != nil {
				return err
			}
			return errors.Join(unreadable(tx, current), unreadable(tx, draft))
		}); err != nil {
			d.t.Error("a schema was read again:", err)
		}
		// What was compared does not count when the form has another version by now.
		d.is(publish(func(tx *store.Tx, f store.Form, _ store.FormVersion) error {
			return tx.MustChange(`UPDATE forms SET current_version_id = NULL WHERE id = ?`, f.ID)
		}), forms.ErrDraftChanged)
	})
}

func TestMissingFiles(t *testing.T) {
	each(t, func(d *desk) {
		form := wells
		form.files = []string{"types.csv", "villages.csv", "logo.png"}
		villages, csv := d.sharedList("villages"), d.upload("name,label\n")
		f := d.create(form, forms.File{Name: "logo.png", SHA: csv}, forms.File{Name: "extra.pdf", SHA: csv})
		want := []forms.NeededFile{{Name: "types.csv"}, {Name: "villages.csv", List: villages}}
		if c := d.check(f.ID); !slices.Equal(c.Missing, want) || !slices.Equal(c.Blocks, []string{"files_missing"}) {
			d.t.Errorf("%+v", c.Missing)
		}
		_, err := d.f.Publish(ctx, f.ID, forms.Publication{Draft: d.draftAt(f.ID), AcceptDangers: true}, d.by)
		var p forms.Problem
		if !errors.As(err, &p) || p.Code != "files_missing" || !maps.Equal(p.Fields, map[string]string{"types.csv": "missing", "villages.csv": "missing"}) {
			d.t.Errorf("%v %v", err, p.Fields)
		}
		files := []forms.File{{Name: "types.csv", SHA: csv}, {Name: "villages.csv", List: villages}, {Name: "logo.png", SHA: csv}}
		if err := d.save(f.ID, form, files...); err != nil {
			d.t.Fatal(err)
		}
		// Someone deletes the list between choosing it and publishing.
		remove := func(at any) {
			d.write(func(tx *store.Tx) error {
				return tx.MustChange(`UPDATE lists SET deleted_at = ? WHERE id = ?`, at, villages)
			})
		}
		remove(5)
		if c := d.check(f.ID); !slices.Equal(c.Missing, []forms.NeededFile{{Name: "villages.csv"}}) {
			d.t.Errorf("%+v", c.Missing)
		}
		remove(nil)
		d.publish(f.ID)

		// Another list than the one with this name is most likely a slip.
		files[1].List = d.sharedList("trees")
		if err := d.save(f.ID, form, files...); err != nil {
			d.t.Fatal(err)
		}
		if c := d.check(f.ID); !slices.Equal(c.Warnings, []forms.DraftWarning{{Code: "list_other_name", About: "villages.csv"}}) {
			d.t.Errorf("%+v", c.Warnings)
		}
		remove(5)
		if c := d.check(f.ID); len(c.Warnings) > 0 {
			d.t.Errorf("%+v", c.Warnings)
		}
	})
}

func TestWarnings(t *testing.T) {
	each(t, func(d *desk) {
		form := wells
		form.key, form.list = "bm90IGEgcmVhbCBrZXk=", "trees"
		f := d.create(form)
		want := []forms.DraftWarning{{Code: "odk_encryption"}, {Code: "list_new", About: "trees"}}
		if c := d.check(f.ID); !slices.Equal(c.Warnings, want) {
			d.t.Errorf("%+v", c.Warnings)
		}
		_, err := d.f.Publish(ctx, f.ID, forms.Publication{Draft: d.draftAt(f.ID)}, d.by)
		d.is(err, forms.ErrWarnings)
		d.sharedList("trees")
		if c := d.check(f.ID); !slices.Equal(c.Warnings, want[:1]) {
			d.t.Errorf("%+v", c.Warnings)
		}
		d.publish(f.ID)
	})
}

// TestPublishMakesLists publishes a form that writes to three lists that do not exist, and reads one
// of them.
func TestPublishMakesLists(t *testing.T) {
	each(t, func(d *desk) {
		raw, err := os.ReadFile("../xform/testdata/lists.xml")
		if err != nil {
			d.t.Fatal(err)
		}
		f, err := d.f.Create(ctx, d.project, "", forms.Draft{XForm: d.upload(string(raw))}, d.by)
		if err != nil {
			d.t.Fatal(err)
		}
		if c := d.check(f.ID); len(c.Blocks) != 0 || len(c.Missing) != 0 || len(c.Warnings) != 3 {
			d.t.Fatalf("%v %+v %+v", c.Blocks, c.Missing, c.Warnings)
		}
		rights := d.rights()
		v := d.publish(f.ID)
		lists := map[string]store.List{}
		d.read(func(tx *store.Tx) error {
			ls, err := tx.Lists([]string{d.project}, false)
			for _, l := range ls {
				lists[l.Name] = l
			}
			return err
		})
		if len(lists) != 3 || !slices.Equal(lists["people"].Properties, []string{"age", "full_name", "skills"}) || !slices.Equal(lists["households"].Properties, []string{"head_name"}) {
			d.t.Errorf("%+v", lists)
		}
		if !slices.Equal(d.audited(lists["wells"].ID), []string{"list.created"}) {
			d.t.Error("the audit log does not say where the list came from")
		}
		var files []store.FormFile
		d.read(func(tx *store.Tx) (err error) { files, err = tx.FormFiles(v.ID); return err })
		if len(files) != 1 || files[0] != (store.FormFile{Name: "households.csv", Type: "text/csv", List: lists["households"].ID}) {
			d.t.Errorf("%+v", files)
		}
		if d.rights() == rights {
			d.t.Error("devices do not ask which lists they may have now")
		}

		// The next version fills one more property of a list that is there. No other list is new, so
		// devices need not start over.
		next := strings.NewReplacer(`version="3"`, `version="4"`, `<bind nodeset="/data/member/hello"`, `<bind nodeset="/data/member/hello" entities:saveto="greeting"`).Replace(string(raw))
		if err := d.f.SaveDraft(ctx, f.ID, forms.Draft{XForm: d.upload(next)}, d.by); err != nil {
			d.t.Fatal(err)
		}
		rights = d.rights()
		d.publish(f.ID)
		d.read(func(tx *store.Tx) error {
			l, err := tx.List(lists["people"].ID)
			if !slices.Equal(l.Properties, []string{"age", "full_name", "skills", "greeting"}) {
				d.t.Error(l.Properties)
			}
			return err
		})
		if d.rights() != rights {
			d.t.Error("devices start over although they may see the same lists")
		}
	})
}

// TestUnfitLists tries to publish forms whose lists cannot be made.
func TestUnfitLists(t *testing.T) {
	each(t, func(d *desk) {
		d.sharedList("Trees")
		form := wells
		form.list = "trees"
		f := d.create(form)
		if c := d.check(f.ID); !slices.Equal(c.Blocks, []string{"lists_unfit"}) || !slices.Contains(c.Warnings, forms.DraftWarning{Code: "list_name_taken", About: "trees"}) {
			d.t.Errorf("%v %+v", c.Blocks, c.Warnings)
		}
		_, err := d.f.Publish(ctx, f.ID, forms.Publication{Draft: d.draftAt(f.ID), AcceptDangers: true}, d.by)
		d.is(err, forms.Problem{Code: "lists_unfit", Fields: map[string]string{"trees": "list_name_taken"}})
	})
}

// TestEncryptedLists looks for forms that change lists in records the server cannot read.
func TestEncryptedLists(t *testing.T) {
	each(t, func(d *desk) {
		key, err := crypto.NewSealer()
		if err != nil {
			d.t.Fatal(err)
		}
		encrypt := func(f string) error {
			return d.f.SetEncryption(ctx, f, store.FormEncryption{Mode: forms.ModeE2EE, Recipients: []string{key.Recipient()}}, d.by)
		}
		form := wells
		form.list = "trees"
		f := d.create(form)
		if err := encrypt(f.ID); err != nil { // so far there is only a draft, which may still change
			d.t.Fatal(err)
		}
		if c := d.check(f.ID); !slices.Equal(c.Blocks, []string{"lists_encrypted"}) {
			d.t.Error(c.Blocks)
		}
		_, err = d.f.Publish(ctx, f.ID, forms.Publication{Draft: d.draftAt(f.ID), AcceptDangers: true}, d.by)
		d.is(err, forms.ErrListsEncrypted)
		if err := d.f.SetEncryption(ctx, f.ID, store.FormEncryption{Mode: forms.ModeSealed}, d.by); err != nil {
			d.t.Fatal(err)
		}
		d.publish(f.ID)
		d.is(encrypt(f.ID), forms.ErrListsEncrypted)
		// A phone may have begun a record with this version and finish it long after the next one came.
		next := wells
		next.version = "2"
		if err := d.save(f.ID, next); err != nil {
			d.t.Fatal(err)
		}
		d.publish(f.ID)
		d.is(encrypt(f.ID), forms.ErrListsEarlier)
	})
}

// TestPublishAtOnce lets several people publish the same draft at the same moment.
func TestPublishAtOnce(t *testing.T) {
	each(t, func(d *desk) {
		f := d.create(wells)
		at := d.draftAt(f.ID)
		errs := make([]error, 5)
		var wg sync.WaitGroup
		for i := range errs {
			wg.Go(func() { _, errs[i] = d.f.Publish(ctx, f.ID, forms.Publication{Draft: at}, d.by) })
		}
		wg.Wait()
		done := 0
		for _, err := range errs {
			if err == nil {
				done++
			} else {
				d.is(err, forms.ErrNoDraft)
			}
		}
		if done != 1 {
			d.t.Errorf("published %d times", done)
		}
	})
}
