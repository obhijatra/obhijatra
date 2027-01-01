// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package openrosa_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func ids(list []listed) (out []string) {
	for _, f := range list {
		out = append(out, f.FormID+" "+f.Version)
	}
	slices.Sort(out)
	return out
}

func TestWhichFormsAPhoneGets(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		check := func(when string, want ...string) {
			t.Helper()
			if got := ids(a.formList()); !slices.Equal(got, want) {
				t.Errorf("%s: %q, want %q", when, got, want)
			}
		}
		get := func(version string) int {
			t.Helper()
			at, statuses := a.base+"/forms/"+version, []int{}
			for _, path := range []string{"/form.xml", "/manifest", "/files/logo.png"} {
				statuses = append(statuses, a.do("GET", at+path, "", nil).status)
			}
			if statuses = slices.Compact(statuses); len(statuses) != 1 {
				t.Errorf("%s: %v", version, statuses)
			}
			return statuses[0]
		}
		first := o.version.ID

		// The form of a colleague's project, also when the same person works there, too.
		other := testkit.Project(t, o.s, "Schools")
		_, foreign := o.plain(other, "school")
		o.write(func(t *store.Tx) error {
			return t.CreateGrant(store.Grant{ID: id.New(), Account: o.karim.ID, Project: other, Role: "collector", Rows: authz.AllRows, CreatedAt: 1})
		})
		second, v := o.plain(o.project, "plain")
		check("two forms", "household 1", "plain 1")
		for _, f := range a.formList() {
			if f.FormID == "plain" && (f.ManifestURL != "" || f.Name != "A & <B>") {
				t.Errorf("%+v", f)
			}
		}
		if got := a.do("GET", a.base+"/forms/"+foreign.ID+"/form.xml", "", nil); got.status != http.StatusNotFound {
			t.Errorf("another project's form: %d", got.status)
		}
		for _, version := range []string{id.New(), "x", "%00", "..", strings.Repeat("9", 300)} {
			if got := get(version); got != http.StatusNotFound {
				t.Errorf("%q: %d", version, got)
			}
		}

		// An app can ask for one form.
		var one struct {
			Forms []listed `xml:"xform"`
		}
		a.document(a.base+"/formList?formID=plain", &one)
		if got := ids(one.Forms); !slices.Equal(got, []string{"plain 1"}) {
			t.Errorf("%q", got)
		}

		// A new version takes the place of the old one, which can still be fetched. A draft is nobody's business.
		o.must(o.forms.SaveDraft(ctx, o.form, o.draft("household", "2"), o.by()))
		var draft store.FormVersion
		o.read(func(t *store.Tx) (err error) { draft, err = t.FormDraft(o.form); return err })
		if got := get(draft.ID); got != http.StatusNotFound {
			t.Errorf("a draft: %d", got)
		}
		check("with a draft", "household 1", "plain 1")
		o.publish(o.form)
		check("a new version", "household 2", "plain 1")
		if got := get(first); got != http.StatusOK {
			t.Errorf("the version before: %d", got)
		}

		for _, status := range []string{forms.StatusClosing, forms.StatusClosed} {
			o.setForm(status)
			check(status, "plain 1")
			if got := get(first); got != http.StatusOK {
				t.Errorf("%s: %d", status, got)
			}
		}
		o.setForm(forms.StatusOpen)

		// A form for some people only.
		o.must(o.forms.SetPeople(ctx, o.form, forms.AccessListed, []string{o.mina.ID}, o.by()))
		check("for somebody else", "plain 1")
		if got := get(first); got != http.StatusNotFound {
			t.Errorf("a form for somebody else: %d", got)
		}
		o.must(o.forms.SetPeople(ctx, o.form, forms.AccessListed, []string{o.karim.ID}, o.by()))
		check("for this person", "household 2", "plain 1")

		// Records of this form must be sealed on the phone, which these apps cannot do.
		o.seal(second)
		check("end-to-end encrypted", "household 2")
		if got := a.do("GET", a.base+"/forms/"+v.ID+"/form.xml", "", nil); got.status != http.StatusNotFound {
			t.Errorf("end-to-end encrypted: %d", got.status)
		}

		o.must(o.forms.Delete(ctx, o.form, o.by()))
		check("deleted")
		if got := get(first); got != http.StatusNotFound {
			t.Errorf("deleted: %d", got)
		}
	})
}

func TestAnArchivedProjectHasNoForms(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		o.exec(`UPDATE projects SET status = 'archived' WHERE id = ?`, o.project)
		if got := a.formList(); len(got) != 0 {
			t.Errorf("%+v", got)
		}
		if got := a.do("GET", a.base+"/forms/"+o.version.ID+"/form.xml", "", nil); got.status != http.StatusNotFound {
			t.Errorf("%d", got.status)
		}
		_, doc := record(answers{Name: "Rina"})
		a.gives(a.post(theRecord(doc)), http.StatusForbidden, "may not send")
	})
}

// TestFilesOfAForm: whatever a file is called, the address in the manifest leads to it, and a browser does not
// show it as a page of this server.
func TestFilesOfAForm(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		names := []string{"logo.png", "গ্রামের ছবি ১.jpg", "50% & more?#+;=.txt", `a "quoted" name.csv`, "page.html", "manifest"}
		d := o.draft("household", "2")
		for _, name := range names[1:] {
			d.Files = append(d.Files, forms.File{Name: name, SHA: o.upload("content of " + name)})
		}
		o.must(o.forms.SaveDraft(ctx, o.form, d, o.by()))
		o.publish(o.form)
		files := a.manifest(a.formList()[0])
		if len(files) != len(names)+1 {
			t.Errorf("%+v", files)
		}
		for _, name := range names[1:] {
			r := a.do("GET", files[name].DownloadURL, "", nil)
			if r.status != http.StatusOK || string(r.body) != "content of "+name || files[name].Hash != "md5:"+md5Of(r.body) {
				t.Errorf("%s: %d %s", name, r.status, r.body)
			}
			if h := r.header; !strings.HasPrefix(h.Get("Content-Disposition"), "attachment") || h.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
				t.Errorf("%s: %v", name, h)
			}
		}
		for _, name := range []string{"nothing.png", "LOGO.PNG", "..", "../form.xml", "%2e%2e%2fform.xml"} {
			if r := a.do("GET", a.base+"/forms/"+o.version.ID+"/files/"+name, "", nil); r.status == http.StatusOK {
				t.Errorf("%s: %s", name, r.body)
			}
		}
	})
}

// TestRowsOfAListOnAPhone: a phone gets the rows that its person may have, and its app can ask what became of
// the others.
func TestRowsOfAListOnAPhone(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		_, b := o.connect(o.mina)
		o.must(o.lists.ChangeList(ctx, o.may(authz.ListManage), o.list.ID, "Villages", store.ListSettings{Access: "owner"}, ""))
		row := func(label, owner string) store.Entity {
			t.Helper()
			e, err := o.lists.CreateRow(ctx, o.may(authz.ListEdit), o.list.ID, entities.RowNew{Label: label, Data: map[string]string{"wells": `=1+1, "x"`}}, "")
			o.must(err)
			if owner != "" {
				_, err = o.lists.Assign(ctx, o.may(authz.ListEdit), o.list.ID, []string{e.ID}, owner, "")
				o.must(err)
			}
			return e
		}
		hers, his, gone := row("hers", o.mina.ID), row("his", o.karim.ID), row("gone", o.karim.ID)
		villages := func(a *app) (media, string) {
			m := a.manifest(a.formList()[0])["villages.csv"]
			content := string(a.fetch(m.DownloadURL))
			if m.Hash != "md5:"+md5Of([]byte(content)) {
				t.Error("the list is another one than the manifest says")
			}
			return m, content
		}
		m, his1 := villages(a)
		_, hers1 := villages(b)
		if !strings.Contains(his1, his.ID) || strings.Contains(his1, hers.ID) || strings.Contains(hers1, his.ID) || !strings.Contains(hers1, hers.ID) || strings.Contains(his1, o.village.ID) {
			t.Errorf("his: %s\nhers: %s", his1, hers1)
		}
		o.must(o.lists.DeleteRow(ctx, o.may(authz.ListEdit), o.list.ID, gone.ID, ""))

		// The app reads this by position, so there must be no space in it.
		ask := func(a *app, rows ...string) string {
			t.Helper()
			r := a.do("GET", m.IntegrityURL+"?id="+strings.Join(rows, ","), "", nil)
			if r.status != http.StatusOK || !strings.Contains(r.header.Get("Content-Type"), "text/xml") {
				t.Fatalf("%d %v %s", r.status, r.header, r.body)
			}
			_, said, _ := strings.Cut(string(r.body), "?>")
			return said
		}
		entity := func(row, deleted string) string {
			return `<entity id="` + row + `"><deleted>` + deleted + `</deleted></entity>`
		}
		unknown := id.Random()
		want := `<data><entities>` + entity(his.ID, "false") + entity(gone.ID, "true") + entity(unknown, "false") + `</entities></data>`
		if got := ask(a, his.ID, gone.ID, unknown, gone.ID); got != want {
			t.Errorf("%s\nwant %s", got, want)
		}
		if got := ask(a, ""); got != "<data><entities></entities></data>" {
			t.Errorf("nothing was asked: %s", got)
		}
		// Nobody learns here that a row exists which they never had.
		if got := ask(a, o.village.ID); got != `<data><entities>`+entity(o.village.ID, "false")+`</entities></data>` {
			t.Errorf("the row of nobody: %s", got)
		}
		at := a.base + "/forms/" + o.version.ID + "/rows/"
		for _, path := range []string{"logo.png?id=1", "nothing.csv?id=1", "villages.csv?id=%00", "villages.csv?id=%ff"} {
			if r := a.do("GET", at+path, "", nil); r.status != http.StatusNotFound {
				t.Errorf("%s: %d %s", path, r.status, r.body)
			}
		}
	})
}

// TestTheListIsReadStrictly: what apps read by position or as a whole has no surprises in it.
func TestTheListIsReadStrictly(t *testing.T) {
	s, c := testkit.Open(t, "")
	o := newOffice(t, s, c)
	_, a := o.connect(o.karim)
	r := a.do("GET", a.base+"/formList", "", nil)
	text := string(r.body)
	if !strings.HasPrefix(text, `<?xml version="1.0" encoding="UTF-8"?><xforms xmlns="http://openrosa.org/xforms/xformsList"><xform><formID>household</formID><name>`) || strings.Contains(text, "\n") {
		t.Error(text)
	}
	if r.header.Get("Content-Type") != "text/xml; charset=utf-8" || r.header.Get("Cache-Control") != "no-store" {
		t.Errorf("%v", r.header)
	}
	if x := a.do("GET", a.formList()[0].DownloadURL, "", nil); x.header.Get("Content-Type") != "text/xml; charset=utf-8" {
		t.Errorf("%v", x.header)
	}
	r = a.do("GET", a.formList()[0].ManifestURL, "", nil)
	if !strings.HasPrefix(string(r.body), `<?xml version="1.0" encoding="UTF-8"?><manifest xmlns="http://openrosa.org/xforms/xformsManifest"><mediaFile`) {
		t.Errorf("%s", r.body)
	}
}

// TestAFormMadeForAnotherServer: an app would send records where such a form says, encrypt them with its key, or
// delete them by itself. So it gets the form without that part, and the list names the text that it gets.
func TestAFormMadeForAnotherServer(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		const own = `<submission action="https://old.example.org/submission" method="form-data-post" base64RsaPublicKey="MIIBIjANBgkq" orx:auto-send="true" orx:auto-delete="true" xmlns:orx="http://openrosa.org/xforms"/>`
		form := strings.Replace(fmt.Sprintf(plainForm, "moved", "Moved", "1"), "<bind ", own+"<bind ", 1)
		o.made(o.project, form)
		for range 2 { // the second time from what the server remembers
			list := a.formList()
			i := slices.IndexFunc(list, func(f listed) bool { return f.FormID == "moved" })
			r := a.do("GET", list[i].DownloadURL, "", nil)
			if want := strings.Replace(form, own, "", 1); r.status != http.StatusOK || string(r.body) != want || list[i].Hash != "md5:"+md5Of(r.body) {
				t.Errorf("%d %s\n%s", r.status, list[i].Hash, r.body)
			}
		}
		instance := "uuid:" + id.Random()
		a.gives(a.submit(`<data id="moved" version="1"><name>Rina</name><meta><instanceID>`+instance+`</instanceID></meta></data>`), http.StatusCreated, "stored")
	})
}

// TestAListThatAFormOnlyReads: an app keeps one copy of a shared list for all forms, and renews it only from files
// that are marked. So the mark must not depend on whether a form also changes rows.
func TestAListThatAFormOnlyReads(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		reads := strings.Replace(fmt.Sprintf(plainForm, "visits", "Visits", "1"), "<bind ", `<instance id="villages" src="jr://file-csv/villages.csv"/><bind `, 1)
		o.made(o.project, reads, forms.File{Name: "villages.csv", List: o.list.ID})
		o.setForm(forms.StatusClosed)
		list := a.formList()
		if len(list) != 1 || list[0].FormID != "visits" {
			t.Fatalf("%+v", list)
		}
		m := a.manifest(list[0])["villages.csv"]
		if m.Type != "entityList" || m.Hash != "md5:"+md5Of(a.fetch(m.DownloadURL)) {
			t.Errorf("%+v", m)
		}
		if said := string(a.fetch(m.IntegrityURL + "?id=" + o.village.ID)); !strings.Contains(said, o.village.ID) {
			t.Error(said)
		}
	})
}

// TestAListThatIsAPlainFile: what an app keeps apart it knows by the name of the file alone. So another list under that
// name would take the place of the first in every form. And questions that look into the file themselves need one.
func TestAListThatIsAPlainFile(t *testing.T) {
	eachOffice(t, func(t *testing.T, o *office) {
		_, a := o.connect(o.karim)
		south, err := o.lists.CreateList(ctx, o.may(authz.ListManage), entities.ListNew{Name: "south"}, "")
		o.must(err)
		_, err = o.lists.CreateRow(ctx, o.may(authz.ListEdit), south.ID, entities.RowNew{Label: "Char South"}, "")
		o.must(err)
		items, err := o.lists.CreateList(ctx, o.may(authz.ListManage), entities.ListNew{Name: "itemsets"}, "")
		o.must(err)
		o.setForm(forms.StatusClosed)
		reads := func(name string) string {
			return strings.Replace(fmt.Sprintf(plainForm, name, name, "1"), "<bind ", `<instance id="villages" src="jr://file-csv/villages.csv"/><bind `, 1)
		}
		asks := func(name, question string) string {
			return strings.Replace(fmt.Sprintf(plainForm, name, name, "1"), `<input ref="/data/name"><label>Name</label></input>`, question, 1)
		}
		const choices = `<label>Village</label><item><label>label</label><value>name</value></item>`
		want := map[string]string{}
		for name, c := range map[string]struct {
			text, file, list, kind string
		}{
			"north":  {reads("north"), "villages.csv", o.list.ID, "entityList"},
			"south":  {reads("south"), "villages.csv", south.ID, ""},
			"search": {asks("search", `<select1 ref="/data/name" appearance="minimal search('villages')">`+choices+`</select1>`), "villages.csv", o.list.ID, ""},
			"query":  {asks("query", `<input ref="/data/name" query="instance('x')/root/item"><label>Village</label></input>`), "itemsets.csv", items.ID, ""},
		} {
			o.made(o.project, c.text, forms.File{Name: c.file, List: c.list})
			want[name] = c.kind
		}
		for _, f := range a.formList() {
			for _, m := range a.manifest(f) {
				rows := string(a.fetch(m.DownloadURL))
				if m.Type != want[f.FormID] || (m.IntegrityURL != "") != (m.Type != "") || m.Hash != "md5:"+md5Of([]byte(rows)) || strings.Contains(rows, "Char South") != (f.FormID == "south") {
					t.Errorf("%s: %+v\n%s", f.FormID, m, rows)
				}
				delete(want, f.FormID)
			}
		}
		if len(want) > 0 {
			t.Error("without a file:", want)
		}
	})
}
