// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/export"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// The tests in this file put the parts together: real forms and records as XML, and the services
// that read, store, change and export them, without any stand-in.

type project struct {
	*world
	forms    forms.Service
	lists    entities.Service
	designer forms.By
	// form is the form the test is about, and version its current version.
	form, version string
}

func together(t *testing.T, fn func(*project)) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		p := &project{world: &world{t: t, s: s, clk: c, svc: data.New(s), project: testkit.Project(t, s, "Water")}, forms: forms.Service{Site: s}, lists: entities.Service{Site: s}}
		_, designer := testkit.Person(t, s, "Rina Das", "form-designer", p.project)
		_, p.collector = testkit.Person(t, s, "Karim Ali", "collector", p.project)
		_, p.manager = testkit.Person(t, s, "Mina Roy", "data-manager", p.project)
		p.collector.Device = "phone"
		p.designer = forms.By{Who: designer}
		fn(p)
	})
}

func (p *project) must(err error) {
	p.t.Helper()
	if err != nil {
		p.t.Fatal(err)
	}
}

func testForm(t *testing.T, name string, changes ...string) string {
	t.Helper()
	b, err := os.ReadFile("../xform/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.NewReplacer(changes...).Replace(string(b))
}

// publish uploads an XForm with made-up attachments and publishes it as a new form, or as the next
// version of the present one. It returns how serious the changes are.
func (p *project) publish(xform string) (levels []string) {
	p.t.Helper()
	upload := func(content string) string {
		sha, _, err := p.forms.Upload(ctx, p.project, strings.NewReader(content), p.designer)
		p.must(err)
		return sha
	}
	draft := forms.Draft{XForm: upload(xform)}
	if p.form == "" {
		f, err := p.forms.Create(ctx, p.project, "", draft, p.designer)
		p.must(err)
		p.form = f.ID
	} else {
		p.must(p.forms.SaveDraft(ctx, p.form, draft, p.designer))
	}
	check := func() (c forms.Check) {
		p.must(p.s.DB.Read(ctx, func(t *store.Tx) error {
			f, err := t.Form(p.form)
			if err != nil {
				return err
			}
			c, err = p.forms.Check(t, f)
			return err
		}))
		return c
	}
	c := check()
	if len(c.Missing) > 0 {
		for _, m := range c.Missing {
			draft.Files = append(draft.Files, forms.File{Name: m.Name, SHA: upload("made up for " + m.Name)})
		}
		draft.Base = c.Draft.UpdatedAt
		p.must(p.forms.SaveDraft(ctx, p.form, draft, p.designer))
		c = check()
	}
	for _, x := range c.Changes {
		levels = append(levels, x.Level+" "+x.Code+" "+x.Path)
	}
	v, err := p.forms.Publish(ctx, p.form, forms.Publication{Draft: c.Draft.UpdatedAt, AcceptWarnings: true}, p.designer)
	p.must(err)
	p.version = v.ID
	return levels
}

// rowOf is a row of the project's list with this name.
func (p *project) rowOf(t *store.Tx, list, row string) (store.Entity, error) {
	lists, err := t.Lists([]string{p.project}, false)
	if err != nil {
		return store.Entity{}, err
	}
	i := slices.IndexFunc(lists, func(l store.List) bool { return l.Name == list })
	return t.EntityByID(lists[i].ID, row)
}

// reads makes a record of a version ready to be received from the collector's phone.
func (p *project) reads(version, xml string, files ...data.File) data.Incoming {
	p.t.Helper()
	in := data.Incoming{XML: []byte(xml), Files: files, Source: "device", Account: p.collector.Account, Device: p.collector.Device}
	p.must(p.s.DB.Read(ctx, func(t *store.Tx) (err error) {
		in.Form, in.Version, in.Schema, err = p.forms.Version(t, version)
		return err
	}))
	r, err := in.Schema.Read(in.XML)
	p.must(err)
	in.Record, in.Instance, in.Replaces = r, r.Instance, r.Replaces
	return in
}

// arrives receives a record of a version as it comes from a device, and returns its ID.
func (p *project) arrives(version, xml string, files ...data.File) string {
	p.t.Helper()
	out := datatest.Receive(p.t, p.svc, p.collector, p.reads(version, xml, files...))
	if out.Status != "accepted" || out.Reason != "" {
		p.t.Fatalf("%+v", out)
	}
	return out.Submission
}

// export returns the files of an export by their names, with the content of a workbook unpacked.
func (p *project) export(o export.Options) map[string]string {
	p.t.Helper()
	j, err := export.Service{Data: p.svc}.Prepare(ctx, p.scope(p.manager, authz.SubmissionExport), p.form, o)
	p.must(err)
	var b bytes.Buffer
	p.must(j.Write(ctx, &b))
	out := map[string]string{}
	packed, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		return map[string]string{j.Name: b.String()}
	}
	for _, f := range packed.File {
		r, err := f.Open()
		p.must(err)
		content, err := io.ReadAll(r)
		p.must(err)
		out[f.Name] = string(content)
	}
	return out
}

// visitXML is a record of the household form. more stands before the block with its IDs.
func visitXML(version, instance, replaces, name string, age int, more string) string {
	if replaces != "" {
		replaces = "<deprecatedID>" + replaces + "</deprecatedID>"
	}
	return fmt.Sprintf(`<?xml version="1.0"?><data id="household" version="%s"><start>2026-12-26T10:15:30.000+06:00</start><end>2026-12-26T10:20:00.000+06:00</end><today>2026-12-26</today>
<here>23.810300 90.412500 0.0 4.9</here><name>%s</name><age>%d</age><weight>41.50</weight><dob>1985-02-28</dob><photo>door.jpg</photo><ok>OK</ok><hid>x</hid><married>yes</married>
<crops>rice jute</crops><village>v2</village><home><road/></home><member><mname>করিম</mname><head/><visit_count>2</visit_count><visit><on>2026-12-01</on></visit><visit><on/></visit></member>
<member><mname>Tuli</mname></member>%s<meta><instanceID>%s</instanceID>%s<instanceName>%s %d</instanceName></meta></data>`, version, name, age, more, instance, replaces, name, age)
}

func TestHouseholdVisitsTogether(t *testing.T) {
	together(t, func(p *project) {
		const v1, v2 = "2026122601", "2026122602"
		p.publish(testForm(t, "household.xml"))
		first := p.version
		door := datatest.File(t, p.s, "door.jpg", "image/jpeg", "a door")
		rina, salma := "uuid:"+id.Random(), "uuid:"+id.Random()
		a := p.arrives(first, visitXML(v1, rina, "", "রিনা দাস", 41, ""), door)
		p.arrives(first, visitXML(v1, salma, "", "Salma", 33, ""), door)

		// Answers have their types.
		r := p.get(a)
		var got struct {
			Age    int
			Weight string
			Here   struct{ Lat, Lon, Acc json.Number }
			Crops  []string
			Member []struct {
				Mname string
				Visit []struct{ On string }
			}
		}
		p.must(json.Unmarshal(r.Data, &got))
		want(t, "answers", fmt.Sprintf("%+v", got), "{Age:41 Weight:41.50 Here:{Lat:23.810300 Lon:90.412500 Acc:4.9} Crops:[rice jute] Member:[{Mname:করিম Visit:[{On:2026-12-01} {On:}]} {Mname:Tuli Visit:[]}]}")
		if r.Title != "রিনা দাস 41" || len(r.Files) != 1 || len(r.Missing) != 0 || len(r.Flags) != 0 || r.Review != "received" {
			t.Errorf("%+v", r)
		}
		older := func() (names []string) {
			page, err := p.svc.List(ctx, p.scope(p.manager, authz.SubmissionRead), p.form, data.RecordQuery{
				RecordSelection: data.RecordSelection{Where: &data.RecordFilter{Field: "age", Op: "gt", Value: "40"}}, Sort: "age"})
			p.must(err)
			for _, row := range page.Rows {
				names = append(names, row.Title)
			}
			return names
		}
		want(t, "older than 40", older(), "[রিনা দাস 41]")

		// A review, then a correction, which has to be looked at again.
		review := p.scope(p.manager, authz.SubmissionReview)
		p.must(p.svc.Review(ctx, review, a, 1, "approved", "", data.Origin{}))
		corrected := visitXML(v1, "uuid:"+id.Random(), rina, "রিনা দাস", 14, "")
		// The form writes numbers anew that nobody has touched.
		corrected = strings.NewReplacer("23.810300 90.412500 0.0 4.9", "23.8103 90.4125 0 4.90", "41.50", "41.5").Replace(corrected)
		rev, err := p.svc.Correct(ctx, p.scope(p.manager, authz.SubmissionEdit), a, data.Correction{
			XML: []byte(corrected), Reason: "The digits were the wrong way round", Keep: []string{"door.jpg"}}, data.Origin{})
		p.must(err)
		r = p.get(a)
		if rev != 2 || r.Rev != 2 || r.Title != "রিনা দাস 14" || r.Review == "approved" || len(r.Files) != 1 {
			t.Errorf("after the correction: revision %d, %+v", rev, r.SubmissionRow)
		}
		var differences []string
		for _, d := range r.Revisions[0].Differences {
			differences = append(differences, d.At+" "+string(d.From)+">"+string(d.To))
		}
		want(t, "differences", fmt.Sprintf("%q", differences), fmt.Sprintf("%q", []string{"age 41>14", `meta/instanceName "রিনা দাস 41">"রিনা দাস 14"`}))
		want(t, "older than 40", older(), "[]")

		// The next version asks one question more. Phones that have not fetched it yet go on sending
		// records of the first.
		levels := p.publish(testForm(t, "household.xml", `version="`+v1+`"`, `version="`+v2+`"`, `<home>
            <road/>`, `<pump/><home>
            <road/>`, `<bind nodeset="/data/when" type="string"/>`, `<bind nodeset="/data/when" type="string"/><bind nodeset="/data/pump" type="int"/>`,
			`<group appearance="field-list" ref="/data/home">`, `<input ref="/data/pump"><label>Pumps</label></input><group appearance="field-list" ref="/data/home">`))
		want(t, "changes", levels, "[safe added pump]")
		p.arrives(p.version, visitXML(v2, "uuid:"+id.Random(), "", "Mitu", 50, "<pump>3</pump>"), door)
		p.arrives(first, visitXML(v1, "uuid:"+id.Random(), "", "Late", 51, ""), door)
		want(t, "older than 40", older(), "[Mitu 50 Late 51]")

		files := p.export(export.Options{Format: "csv", Headers: "names", Values: "names"})
		main := ""
		for _, content := range files {
			if strings.Contains(content, "রিনা দাস") {
				main = content
			}
		}
		lines := strings.Split(strings.TrimSpace(main), "\n")
		header := strings.Split(strings.TrimSpace(lines[0]), ",")
		column := func(line, name string) string {
			// None of the made-up answers has a comma or a quotation mark in it.
			i := slices.Index(header, name)
			if i < 0 {
				t.Fatalf("no column %s in %q", name, header)
			}
			return strings.Split(strings.TrimSpace(line), ",")[i]
		}
		if len(lines) != 5 {
			t.Fatalf("%d lines: %s", len(lines), main)
		}
		var table []string
		for _, line := range lines[1:] {
			table = append(table, column(line, "name")+"/"+column(line, "age")+"/"+column(line, "weight")+"/"+column(line, "pump"))
		}
		slices.Sort(table)
		want(t, "table", table, "[Late/51/41.50/ Mitu/50/41.50/3 Salma/33/41.50/ রিনা দাস/14/41.5/]")
		if len(files) != 3 {
			t.Errorf("a table for the form and one for each repeat: %q", slices.Sorted(maps.Keys(files)))
		}

		book := p.export(export.Options{Format: "xlsx", Headers: "labels", Values: "labels", Language: "বাংলা (bn)"})
		all := ""
		for _, name := range slices.Sorted(maps.Keys(book)) {
			all += book[name]
		}
		for _, text := range []string{"আপনার নাম", "ধান", "রিনা দাস", "করিম", "হ্যাঁ", "<v>14</v>"} {
			if !strings.Contains(all, text) {
				t.Errorf("the workbook has no %q", text)
			}
		}
		if strings.Contains(all, "<v>41</v>") {
			t.Error("the workbook has the answer from before the correction")
		}
	})
}

// listsXML is a record of the form with shared lists: about one household, its well and one member.
func listsXML(instance, household, attributes, head, well, member string, age int) string {
	return fmt.Sprintf(`<data id="lists" version="3"><household/><head>%s</head>
<well><spot>23.1 90.1 0 0</spot><meta><entity dataset="wells" id="%s" create="1"><label>Well of %s</label></entity></meta></well>
<member><full_name>Karim</full_name><body><age>%d</age><skills>sew fish</skills></body><meta><entity dataset="people" id="%s" create="1"><label>Karim</label></entity></meta></member>
<meta><entity dataset="households" id="%s" %s><label>%s</label></entity><instanceID>%s</instanceID></meta></data>`, head, well, head, age, member, household, attributes, head, instance)
}

func TestRecordSaysWhatItWasMadeWith(t *testing.T) {
	together(t, func(p *project) {
		p.publish(testForm(t, "household.xml"))
		p.must(p.s.DB.Write(ctx, func(t *store.Tx) error {
			return t.CreateDevice(store.Device{ID: "phone", Account: p.collector.Account, Platform: "android", Model: "Nokia G21", OS: "Android 13", App: "0.1.0",
				RequestKID: "r", RequestJWK: []byte(`{}`), RecordKID: "s", RecordJWK: []byte(`{}`)})
		}))
		made := func() data.RecordDevice {
			door := datatest.File(t, p.s, "door.jpg", "image/jpeg", "a door")
			return p.get(p.arrives(p.version, visitXML("2026122601", "uuid:"+id.Random(), "", "Mitu", 50, ""), door)).MadeWith
		}
		if got := made(); got != (data.RecordDevice{Model: "Nokia G21", OS: "Android 13", App: "0.1.0"}) {
			t.Errorf("%+v", got)
		}
		// A device that this server no longer knows, or never did.
		p.collector.Device = "gone"
		if got := made(); got != (data.RecordDevice{}) {
			t.Errorf("%+v", got)
		}
	})
}

func TestSharedListsTogether(t *testing.T) {
	together(t, func(p *project) {
		p.publish(testForm(t, "lists.xml"))
		lists := map[string]store.List{}
		p.must(p.s.DB.Read(ctx, func(t *store.Tx) error {
			ls, err := t.Lists([]string{p.project}, false)
			for _, l := range ls {
				lists[l.Name] = l
			}
			return err
		}))
		// New households count only once somebody has looked at the record.
		p.must(p.lists.ChangeList(ctx, p.scope(p.manager, authz.ListManage), lists["households"].ID, "Households", store.ListSettings{Approval: true}, ""))

		// onPhone returns the rows of a list that the collector's phone gets, as "label version data".
		onPhone := func(list string) (rows []string) {
			p.must(p.s.DB.Read(ctx, func(t *store.Tx) error {
				ids, err := p.lists.RowsFor(t, p.collector, []string{lists[list].ID}, "", 100)
				if err != nil {
					return err
				}
				items, err := p.lists.RowsForDevice(t, p.collector, ids)
				for _, i := range ids {
					var row struct {
						Label   string
						Version int
						Data    map[string]string
					}
					if err := json.Unmarshal(items[i], &row); err != nil {
						return err
					}
					rows = append(rows, fmt.Sprint(row.Label, " ", row.Version, " ", row.Data))
				}
				return err
			}))
			return rows
		}
		household, well := id.Random(), id.Random()
		first := p.arrives(p.version, listsXML("uuid:"+id.Random(), household, `create="1" update=""`, "Rina", well, id.Random(), 30))
		// The form reads the households and only writes the others.
		want(t, "before the review", onPhone("households"), "[]")
		want(t, "wells", onPhone("wells"), "[]")
		p.must(p.s.DB.Read(ctx, func(t *store.Tx) error {
			e, err := p.rowOf(t, "wells", well)
			if e.Label != "Well of Rina" || e.Data["geometry"] != "23.1 90.1 0 0" {
				p.t.Errorf("%+v", e)
			}
			return err
		}))
		p.must(p.svc.Review(ctx, p.scope(p.manager, authz.SubmissionReview), first, 1, "approved", "", data.Origin{}))
		want(t, "after the review", onPhone("households"), "[Rina 1 map[head_name:Rina]]")

		// Without internet the phone changes the household twice. The second record arrives first.
		change := func(base int, head string) string {
			return listsXML("uuid:"+id.Random(), household, fmt.Sprintf(`create="" update="1" baseVersion="%d" trunkVersion="1" branchId="b"`, base), head, id.Random(), id.Random(), 30)
		}
		p.arrives(p.version, change(2, "Salma"))
		want(t, "a gap", onPhone("households"), "[Rina 1 map[head_name:Rina]]")
		last := p.arrives(p.version, change(1, "Mina"))
		want(t, "both changes", onPhone("households"), "[Salma 3 map[head_name:Salma]]")

		// The same well again, with another record: that is in the history of the record.
		again := p.arrives(p.version, listsXML("uuid:"+id.Random(), household, `create="" update=""`, "Rina", well, id.Random(), 30))
		want(t, "history", p.events(last), "received")
		want(t, "history", p.events(again), "list_problems received")

		// Purging a record leaves the rows it made.
		remove := p.scope(p.manager, authz.SubmissionDelete)
		_, err := p.svc.Delete(ctx, remove, p.form, []string{first}, data.Origin{})
		p.must(err)
		_, err = p.svc.Purge(ctx, remove, p.form, []string{first}, data.Origin{})
		p.must(err)
		want(t, "after purging", onPhone("households"), "[Salma 3 map[head_name:Salma]]")
	})
}
