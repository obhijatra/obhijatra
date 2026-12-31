// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package forms_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

var ctx = context.Background()

var wells = xf{id: "wells", version: "1", questions: []string{"depth int", "owner string"}}

func with(f xf, version string, questions ...string) xf {
	f.version, f.questions = version, questions
	return f
}

func TestCreate(t *testing.T) {
	each(t, func(d *desk) {
		csv := d.upload("name,label\na,A\n")
		workbook := `{"sheets":[{"name":"survey \u00e9 \ud83d\ude00"}]}`
		f, err := d.f.Create(ctx, d.project, "  Wells\n of   the\x00 north ", forms.Draft{
			XForm: d.upload(wells.String()), Source: d.upload("sheet"), SourceName: " Wells.xlsx ", Workbook: d.upload(workbook),
			Converter: forms.Converter{Name: "converter", Version: "1.2", Warnings: []string{"no label", strings.Repeat("x", 2000)}},
			Files:     []forms.File{{Name: "types.csv", SHA: csv}, {Name: "photo.JPG", SHA: csv}, {Name: "odd.html", SHA: csv}}, Notes: "first\n",
		}, d.by)
		if err != nil {
			d.t.Fatal(err)
		}
		if f.Name != "Wells of the north" || f.XMLFormID != "wells" || f.Status != forms.StatusDraft || f.Access != forms.AccessProject || f.Encryption.Mode != forms.ModeSealed {
			d.t.Errorf("%+v", f)
		}
		if s, err := forms.SettingsOf(d.form(f.ID)); err != nil || s != forms.DefaultSettings() {
			d.t.Error(s, err)
		}
		c := d.check(f.ID)
		if v := c.Draft; v.Version != "1" || v.Title != "Wells 1" || v.SourceName != "Wells.xlsx" || v.Notes != "first" || v.CreatedBy != d.by.Who.Account || v.State != "draft" || !c.HasWorkbook {
			d.t.Errorf("%+v", v)
		}
		if conv := string(c.Draft.Converter); len(conv) > 1300 || !strings.Contains(conv, "no label") {
			d.t.Errorf("%d %s", len(conv), conv)
		}
		types := map[string]string{}
		for _, a := range c.Files {
			types[a.Name] = a.Type
		}
		if types["types.csv"] != "text/csv" || types["photo.JPG"] != "image/jpeg" || types["odd.html"] != "application/octet-stream" {
			d.t.Error(types)
		}
		if len(c.Schema.Fields) == 0 || len(c.Changes)+len(c.Blocks)+len(c.Warnings)+len(c.Missing) != 0 {
			d.t.Errorf("%+v", c)
		}
		if d.heard(f.ID, 0) != "" {
			d.t.Error("devices heard about a draft")
		}
		if a := d.audited(f.ID); !slices.Equal(a, []string{"form.created"}) {
			d.t.Error(a)
		}
		_, err = d.f.Create(ctx, d.project, "", forms.Draft{XForm: d.upload(wells.String())}, d.by)
		d.is(err, forms.ErrFormIDTaken)
		if err := d.f.Delete(ctx, f.ID, d.by); err != nil {
			d.t.Error(err)
		}
		if again := d.create(wells); again.Name != "Wells 1" {
			d.t.Errorf("a form without a name is called %q", again.Name)
		}
	})
}

func TestDraftIsChecked(t *testing.T) {
	each(t, func(d *desk) {
		good, csv := d.upload(wells.String()), d.upload("a")
		elsewhere := testkit.Project(d.t, d.s, "Schools")
		foreign, _, err := d.f.Upload(ctx, elsewhere, strings.NewReader("from another project"), d.by)
		if err != nil {
			d.t.Fatal(err)
		}
		list := d.sharedList("villages")
		many := make([]forms.File, 1001)
		for name, c := range map[string]struct {
			d           forms.Draft
			field, code string
		}{
			"no form":              {forms.Draft{}, "xform", "upload_missing"},
			"unknown upload":       {forms.Draft{XForm: strings.Repeat("0", 64)}, "xform", "upload_missing"},
			"hostile hash":         {forms.Draft{XForm: "../../etc/passwd\x00"}, "xform", "upload_missing"},
			"another project":      {forms.Draft{XForm: foreign}, "xform", "upload_missing"},
			"another's attachment": {forms.Draft{XForm: good, Files: []forms.File{{Name: "a.csv", SHA: foreign}}}, "files", "upload_missing"},
			"another's source":     {forms.Draft{XForm: good, Source: foreign, SourceName: "a.xlsx"}, "source", "upload_missing"},
			"another's workbook":   {forms.Draft{XForm: good, Workbook: foreign}, "workbook", "upload_missing"},
			"not a form":           {forms.Draft{XForm: csv}, "xform", "not_xml"},
			"source without name":  {forms.Draft{XForm: good, Source: csv}, "source", "file_name"},
			"source with a path":   {forms.Draft{XForm: good, Source: csv, SourceName: "../a.xlsx"}, "source", "file_name"},
			"workbook not JSON":    {forms.Draft{XForm: good, Workbook: csv}, "workbook", "json_invalid"},
			"workbook a list":      {forms.Draft{XForm: good, Workbook: d.upload("[]")}, "workbook", "json_invalid"},
			"workbook with NUL":    {forms.Draft{XForm: good, Workbook: d.upload(`{"a":"\u0000"}`)}, "workbook", "json_invalid"},
			"workbook half pair":   {forms.Draft{XForm: good, Workbook: d.upload(`{"a":"\ud83d"}`)}, "workbook", "json_invalid"},
			"no newer workbook":    {forms.Draft{XForm: good, Unfinished: true}, "workbook", "upload_missing"},
			"workbook low half":    {forms.Draft{XForm: good, Workbook: d.upload(`{"a":"\\\ude00"}`)}, "workbook", "json_invalid"},
			"long notes":           {forms.Draft{XForm: good, Notes: strings.Repeat("ক", 2001)}, "notes", "length"},
			"too many files":       {forms.Draft{XForm: good, Files: many}, "files", "too_many"},
			"file with a path":     {forms.Draft{XForm: good, Files: []forms.File{{Name: `a\b.csv`, SHA: csv}}}, "files", "file_name"},
			"hidden file":          {forms.Draft{XForm: good, Files: []forms.File{{Name: ".htaccess", SHA: csv}}}, "files", "file_name"},
			"file twice":           {forms.Draft{XForm: good, Files: []forms.File{{Name: "a.csv", SHA: csv}, {Name: "a.csv", List: list}}}, "files", "file_twice"},
			"file and list":        {forms.Draft{XForm: good, Files: []forms.File{{Name: "a.csv", SHA: csv, List: list}}}, "files", "file_or_list"},
			"neither":              {forms.Draft{XForm: good, Files: []forms.File{{Name: "a.csv"}}}, "files", "file_or_list"},
			"unknown list":         {forms.Draft{XForm: good, Files: []forms.File{{Name: "a.csv", List: "x\x00"}}}, "files", "list_missing"},
		} {
			_, err := d.f.Create(ctx, d.project, "", c.d, d.by)
			var p forms.Problem
			if !errors.As(err, &p) || p.Code != "invalid" || p.Fields[c.field] != c.code {
				d.t.Errorf("%s: %v %v", name, err, p.Fields)
			}
		}
		_, err = d.f.Create(ctx, d.project, strings.Repeat("a", 201), forms.Draft{XForm: good}, d.by)
		d.invalid(err, "name", "name_invalid")
		_, _, err = d.f.Upload(ctx, d.project, strings.NewReader(""), d.by)
		d.invalid(err, "file", "empty")
		d.read(func(tx *store.Tx) error {
			if fs, err := tx.FormSummaries(d.project); len(fs) != 0 || err != nil {
				d.t.Error("a refused form was kept", len(fs), err)
			}
			return nil
		})
	})
}

func TestTwoDesigners(t *testing.T) {
	each(t, func(d *desk) {
		f := d.create(wells)
		base := d.draftAt(f.ID)
		d.is(d.f.SaveDraft(ctx, f.ID, forms.Draft{XForm: d.upload(wells.String())}, d.by), forms.ErrDraftChanged)
		first := forms.Draft{Base: base, XForm: d.upload(with(wells, "1", "a string").String())}
		if err := d.f.SaveDraft(ctx, f.ID, first, d.by); err != nil { // the clock has not moved
			d.t.Fatal(err)
		}
		d.is(d.f.SaveDraft(ctx, f.ID, first, d.by), forms.ErrDraftChanged)
		_, err := d.f.Publish(ctx, f.ID, forms.Publication{Draft: base}, d.by)
		d.is(err, forms.ErrDraftChanged)
		d.is(d.f.SaveDraft(ctx, "00000000-0000-7000-8000-000000000000", first, d.by), store.ErrNotFound)
	})
}

// A colleague has taken a picture out, and the server has cleaned it up. Whoever still has it in the form hears of
// the colleague, not of a file that did not arrive.
func TestAnOlderDraftIsNoMissingFile(t *testing.T) {
	each(t, func(d *desk) {
		f := d.create(wells)
		picture := forms.File{Name: "b.png", SHA: d.upload("picture")}
		if err := d.save(f.ID, wells, picture); err != nil {
			d.t.Fatal(err)
		}
		base := d.draftAt(f.ID)
		d.clk.Add(time.Second)
		if err := d.save(f.ID, wells); err != nil {
			d.t.Fatal(err)
		}
		d.clk.Add(26 * time.Hour)
		if n, err := d.f.CleanUploads(ctx); n == 0 || err != nil {
			d.t.Fatal(n, err)
		}
		mine := forms.Draft{Base: base, XForm: d.upload(wells.String()), Files: []forms.File{picture}}
		d.is(d.f.SaveDraft(ctx, f.ID, mine, d.by), forms.ErrDraftChanged)
		mine.Base = d.draftAt(f.ID)
		d.invalid(d.f.SaveDraft(ctx, f.ID, mine, d.by), "files", "upload_missing")
		// A copy is refused as well, and hears which file it is.
		_, err := d.f.Create(ctx, d.project, "", mine, d.by)
		var p forms.Problem
		if d.invalid(err, "files", "upload_missing"); !errors.As(err, &p) || p.Detail != "b.png" {
			d.t.Error(p.Detail)
		}
	})
}

func TestAFirstDraftKnowsWhereItBegan(t *testing.T) {
	each(t, func(d *desk) {
		f := d.create(wells)
		d.publish(f.ID)
		inUse := func() (v string) {
			d.read(func(tx *store.Tx) error {
				f, err := tx.Form(f.ID)
				v = f.CurrentVersion
				return err
			})
			return v
		}
		first := forms.Draft{From: inUse(), XForm: d.upload(with(wells, "3", "a string").String())}
		// In the same moment a colleague publishes.
		if err := d.save(f.ID, with(wells, "2", "b string")); err != nil {
			d.t.Fatal(err)
		}
		d.publish(f.ID)
		d.is(d.f.SaveDraft(ctx, f.ID, first, d.by), forms.ErrDraftChanged)
		first.From = inUse()
		if err := d.f.SaveDraft(ctx, f.ID, first, d.by); err != nil {
			d.t.Fatal(err)
		}
	})
}

// The letter য় can be typed as one sign or as two that look alike. Whatever made the form, everything in it
// has one spelling when it is kept: apps compare its rules, its lists and the answers letter for letter.
func TestFormsAreKeptInOneSpelling(t *testing.T) {
	const one, two = "ম\u09dfমনসিংহ", "ম\u09af\u09bcমনসিংহ"
	each(t, func(d *desk) {
		typed := xf{id: two, version: "1", questions: []string{two + " string"}, files: []string{two + ".csv"}, list: two}
		kept := func(sha, want string) {
			d.t.Helper()
			got, err := d.s.Blobs.Read(sha)
			if err != nil || string(got) != want {
				d.t.Errorf("%+q, want %+q, %v", got, want, err)
			}
		}
		texts := map[string]string{two + ".csv": "name,label\n%s,A\n", "b.xml": "<root><item><name>%s</name></item></root>", "c.GeoJSON": `{"features":[{"id":"%s"}]}`}
		others := map[string]string{"d.csv": two + "\xff", "e.png": two, "f.txt": two}
		var files []forms.File
		for name, text := range texts {
			files = append(files, forms.File{Name: name, SHA: d.upload(fmt.Sprintf(text, two))})
		}
		for name, text := range others {
			files = append(files, forms.File{Name: name, SHA: d.upload(text)})
		}
		f, err := d.f.Create(ctx, d.project, "", forms.Draft{XForm: d.upload(typed.String()), Workbook: d.upload(`{"n":1}`), Files: files}, d.by)
		if err != nil {
			d.t.Fatal(err)
		}
		c, form := d.check(f.ID), strings.ReplaceAll(typed.String(), two, one)
		kept(c.Draft.XFormSHA, form)
		if f.XMLFormID != one || c.Schema.Fields[0].Path != one || c.Draft.XFormSize != int64(len(form)) || len(c.Missing) > 0 {
			d.t.Errorf("%+q, %+q, %d bytes, without %v", f.XMLFormID, c.Schema.Fields[0].Path, c.Draft.XFormSize, c.Missing)
		}
		for _, a := range c.Files {
			want, plain := others[a.Name], true
			for name, text := range texts {
				if a.Name == strings.ReplaceAll(name, two, one) {
					want, plain = fmt.Sprintf(text, one), false
				}
			}
			if kept(a.SHA, want); a.Size != int64(len(want)) || plain && want == "" {
				d.t.Errorf("%+q has %d bytes, want %d", a.Name, a.Size, len(want))
			}
		}

		// The same form again, with a file of the draft: nothing of it is new.
		if err := d.save(f.ID, typed, forms.File{Name: two + ".csv", SHA: c.Files[0].SHA}); err != nil {
			d.t.Fatal(err)
		}
		if again := d.check(f.ID); again.Draft.XFormSHA != c.Draft.XFormSHA || !again.HasWorkbook {
			d.t.Error("the form is another one, or has lost its workbook")
		}
		if err := d.save(f.ID, typed, forms.File{Name: two + ".csv", SHA: files[0].SHA}, forms.File{Name: one + ".csv", SHA: files[0].SHA}); err == nil {
			d.t.Error("two files have the same name")
		}
		d.publish(f.ID)
		d.read(func(tx *store.Tx) error {
			if lists, err := tx.Lists([]string{d.project}, false); err != nil || len(lists) != 1 || lists[0].Name != one {
				d.t.Errorf("%+v, %v", lists, err)
			}
			return nil
		})
	})
}

// A range of letters, such as [ড়-য়], is broken when its letters are taken apart: the app would refuse the form,
// or ordinary names.
func TestARangeOfLettersInAPatternStays(t *testing.T) {
	const kept = "'^[ক-হ\u09dc-\u09dfা-ৌ ]+$'"
	each(t, func(d *desk) {
		for i, typed := range []string{kept, "'^[ক-হ\u09a1\u09bc-\u09af\u09bcা-ৌ ]+$'"} {
			text := func(pattern string) string {
				f := xf{id: fmt.Sprint("names", i), version: "1", questions: []string{"name string"}}.String()
				return strings.Replace(f, `type="string"`, `type="string" constraint="regex(., `+pattern+`)"`, 1)
			}
			f, err := d.f.Create(ctx, d.project, "", forms.Draft{XForm: d.upload(text(typed))}, d.by)
			if err != nil {
				d.t.Fatal(err)
			}
			if got, err := d.s.Blobs.Read(d.check(f.ID).Draft.XFormSHA); err != nil || string(got) != text(kept) {
				d.t.Errorf("%+q is kept as %+q, %v", typed, got, err)
			}
			d.publish(f.ID)
		}
	})
}

// Some programs write Bangla in XML and JSON as codes, and say of the XML that it is ASCII.
func TestAFileNamedInCodesIsFound(t *testing.T) {
	each(t, func(d *desk) {
		for i, code := range []string{"&#2527;", "&#x9DF;", "&#x9AF;&#x9BC;"} {
			f := xf{id: fmt.Sprint("unions", i), version: "1", questions: []string{"name string"}, files: []string{"ইউনি" + code + "ন.csv", "map.geojson"}}
			text := strings.Replace(f.String(), `"1.0"`, `"1.0" encoding="us-ascii"`, 1)
			files := []forms.File{{Name: "ইউনি\u09af\u09bcন.csv", SHA: d.upload("name,label\n")}, {Name: "map.geojson", SHA: d.upload(`{"name":"\u09af\u09bc"}`)}}
			form, err := d.f.Create(ctx, d.project, "", forms.Draft{XForm: d.upload(text), Files: files}, d.by)
			if err != nil {
				d.t.Fatal(err)
			}
			c := d.check(form.ID)
			if len(c.Missing) > 0 {
				d.t.Errorf("with %s these are missing: %+q", code, c.Missing)
			}
			for _, a := range c.Files {
				if got, err := d.s.Blobs.Read(a.SHA); a.Name == "map.geojson" && (err != nil || string(got) != "{\"name\":\"\u09df\"}") {
					d.t.Errorf("the map is %+q, %v", got, err)
				}
			}
			d.publish(form.ID)
		}
	})
}

func TestWorkbookStaysWithItsForm(t *testing.T) {
	each(t, func(d *desk) {
		first := wells.String()
		f, err := d.f.Create(ctx, d.project, "", forms.Draft{XForm: d.upload(first), Workbook: d.upload(`{"n":1}`)}, d.by)
		if err != nil {
			d.t.Fatal(err)
		}
		has := func(want string) {
			d.t.Helper()
			d.read(func(tx *store.Tx) error {
				v, err := tx.FormDraft(f.ID)
				if err != nil {
					return err
				}
				w, err := tx.FormWorkbook(v.ID)
				if want == "" {
					d.is(err, store.ErrNotFound)
				} else if strings.ReplaceAll(string(w), " ", "") != want || err != nil {
					d.t.Errorf("%s, want %s, %v", w, want, err)
				}
				return nil
			})
		}
		save := func(form, workbook string) {
			d.t.Helper()
			draft := forms.Draft{Base: d.draftAt(f.ID), XForm: d.upload(form)}
			if workbook != "" {
				draft.Workbook = d.upload(workbook)
			}
			if err := d.f.SaveDraft(ctx, f.ID, draft, d.by); err != nil {
				d.t.Fatal(err)
			}
		}
		save(first, "")
		has(`{"n":1}`)
		d.publish(f.ID)
		save(first, "") // a new draft of the published form
		has(`{"n":1}`)
		save(first, `{"n":2}`)
		has(`{"n":2}`)
		save(with(wells, "2", "depth int").String(), "")
		has("")
	})
}

// Somebody builds a form on the screen, and at the moment it has a mistake. Their work is kept all the same, and
// nobody can publish the form as it was before.
func TestAnUnfinishedDraftIsKeptAndNotPublished(t *testing.T) {
	each(t, func(d *desk) {
		good, next := d.upload(wells.String()), d.upload(with(wells, "2", "depth int").String())
		f := d.create(wells)
		save := func(draft forms.Draft) error {
			draft.Base = d.draftAt(f.ID)
			return d.f.SaveDraft(ctx, f.ID, draft, d.by)
		}
		must := func(err error) {
			d.t.Helper()
			if err != nil {
				d.t.Fatal(err)
			}
		}
		stands := func(unfinished bool, workbook string) {
			d.t.Helper()
			c := d.check(f.ID)
			d.read(func(tx *store.Tx) error {
				w, err := tx.FormWorkbook(c.Draft.ID)
				if string(w) != workbook {
					d.t.Errorf("the workbook is %s, want %s", w, workbook)
				}
				all, listed := tx.FormSummaries(d.project)
				if listed == nil && all[0].Unfinished != unfinished {
					d.t.Error("the list of forms says something else")
				}
				return errors.Join(err, listed)
			})
			if c.Draft.Unfinished != unfinished || slices.Contains(c.Blocks, "draft_unfinished") != unfinished || c.SavedBy != "Rina Das" || c.Draft.UpdatedBy != d.by.Who.Account {
				d.t.Errorf("%+v", c)
			}
		}
		must(save(forms.Draft{XForm: good, Workbook: d.upload(`{"n":2}`), Unfinished: true}))
		stands(true, `{"n":2}`)
		_, err := d.f.Publish(ctx, f.ID, forms.Publication{Draft: d.draftAt(f.ID), AcceptWarnings: true, AcceptDangers: true}, d.by)
		d.is(err, forms.ErrUnfinished)

		// Another file for the same form, and nothing said about the workbook: both stay as they are.
		must(save(forms.Draft{XForm: good, Files: []forms.File{{Name: "a.csv", SHA: d.upload("a")}}}))
		stands(true, `{"n":2}`)

		must(save(forms.Draft{XForm: next, Workbook: d.upload(`{"n":3}`)}))
		stands(false, `{"n":3}`)
		d.publish(f.ID)

		// The first change to a published form has a mistake.
		must(save(forms.Draft{XForm: next, Workbook: d.upload(`{"n":4}`), Unfinished: true}))
		stands(true, `{"n":4}`)
		if v := d.form(f.ID).CurrentVersion; v == "" || v == d.check(f.ID).Draft.ID {
			d.t.Error("the published version has changed")
		}
	})
}

func TestTheDraftSaysWhoSavedItLast(t *testing.T) {
	each(t, func(d *desk) {
		f, rina := d.create(wells), d.by
		d.by.Who = d.person("Karim Ali", "form-designer", d.project)
		if err := d.save(f.ID, wells); err != nil {
			d.t.Fatal(err)
		}
		if c := d.check(f.ID); c.SavedBy != "Karim Ali" || c.Draft.UpdatedBy != d.by.Who.Account || c.Draft.CreatedBy != rina.Who.Account {
			d.t.Errorf("%+v", c)
		}
		// Whoever comes too late is refused, and the draft still names the one who was faster.
		d.by = rina
		d.is(d.f.SaveDraft(ctx, f.ID, forms.Draft{Base: 1, XForm: d.upload(wells.String())}, d.by), forms.ErrDraftChanged)
		if c := d.check(f.ID); c.SavedBy != "Karim Ali" {
			d.t.Error(c.SavedBy)
		}
	})
}

func TestFormID(t *testing.T) {
	each(t, func(d *desk) {
		f, other := d.create(wells), wells
		other.id = "pumps"
		d.create(other)
		d.is(d.save(f.ID, other), forms.ErrFormIDTaken)
		other.id = "springs"
		if err := d.save(f.ID, other); err != nil { // nothing is published yet
			d.t.Fatal(err)
		}
		if got := d.form(f.ID).XMLFormID; got != "springs" {
			d.t.Error(got)
		}
		d.publish(f.ID)
		d.is(d.save(f.ID, wells), forms.ErrFormIDChanged)
	})
}

func TestDiscardDraft(t *testing.T) {
	each(t, func(d *desk) {
		f := d.create(wells)
		d.is(d.f.DiscardDraft(ctx, f.ID, d.by), forms.ErrNotPublished)
		d.publish(f.ID)
		d.is(d.f.DiscardDraft(ctx, f.ID, d.by), forms.ErrNoDraft)
		if err := d.save(f.ID, with(wells, "2", "depth int"), forms.File{Name: "a.csv", SHA: d.upload("x")}); err != nil {
			d.t.Fatal(err)
		}
		if err := d.f.DiscardDraft(ctx, f.ID, d.by); err != nil {
			d.t.Fatal(err)
		}
		if d.draftAt(f.ID) != 0 || d.form(f.ID).CurrentVersion == "" {
			d.t.Error("the draft is still there, or the published version is gone")
		}
		if a := d.audited(f.ID); !slices.Equal(a, []string{"form.created", "form.published", "form.draft_saved", "form.draft_discarded"}) {
			d.t.Error(a)
		}
	})
}

func TestCleanUploads(t *testing.T) {
	each(t, func(d *desk) {
		csv := d.upload("used by a draft")
		xform, source, workbook := wells.String(), "the workbook file", `{"a":1}`
		f, err := d.f.Create(ctx, d.project, "", forms.Draft{XForm: d.upload(xform), Source: d.upload(source), SourceName: "a.xlsx", Workbook: d.upload(workbook), Files: []forms.File{{Name: "a.csv", SHA: csv}}}, d.by)
		if err != nil {
			d.t.Fatal(err)
		}
		d.publish(f.ID)
		record, stale := d.upload("a photo that came with a record"), d.upload("stale")
		d.write(func(tx *store.Tx) error {
			n := "s1"
			if _, err := tx.Exec(`INSERT INTO submissions (id, project_id, form_id, version_id, root_instance, current_instance, rev, source, received_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, 1, 'device', 1, 1)`,
				n, d.project, f.ID, d.form(f.ID).CurrentVersion, n, n); err != nil {
				return err
			}
			_, err := tx.Exec(`INSERT INTO submission_files (submission_id, rev, name, type, size, sha256) VALUES (?, 1, 'p.jpg', 'image/jpeg', 1, ?)`, n, record)
			return err
		})
		clean := func(want int) {
			d.t.Helper()
			if n, err := d.f.CleanUploads(ctx); n != want || err != nil {
				d.t.Errorf("removed %d, want %d, %v", n, want, err)
			}
		}
		clean(0)
		d.clk.Add(24 * time.Hour)
		clean(0)
		fresh := d.upload("fresh")
		d.clk.Add(time.Second)
		clean(2) // stale, and the workbook, which is in the database now
		clean(0)
		for _, sha := range []string{csv, record, fresh, d.form(f.ID).ID} {
			if have := d.s.Blobs.Has(sha); have != blob.ValidHash(sha) {
				d.t.Errorf("%s: %v", sha, have)
			}
		}
		if d.s.Blobs.Has(stale) {
			d.t.Error("a stale file is still there")
		}
		_, err = d.f.Create(ctx, d.project, "", forms.Draft{XForm: stale}, d.by)
		d.invalid(err, "xform", "upload_missing")
		if again := d.upload("stale"); again != stale || !d.s.Blobs.Has(stale) {
			d.t.Error("a cleaned file cannot be uploaded again")
		}
	})
}

func TestCleanManyUploads(t *testing.T) {
	s, c := testkit.Open(t, "")
	d := &desk{t, s, forms.Service{Site: s}, c, testkit.Project(t, s, "Water"), forms.By{}}
	for i := range 230 {
		d.upload(strings.Repeat("a", i+1))
	}
	c.Add(25 * time.Hour)
	if n, err := d.f.CleanUploads(ctx); n != 230 || err != nil {
		t.Error(n, err)
	}
}
