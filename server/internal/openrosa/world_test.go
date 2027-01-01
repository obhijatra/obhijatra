// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package openrosa_test

import (
	"cmp"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/httpapi"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/openrosa"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

var ctx = context.Background()

// office is a whole server, with the real services behind the same front door as in the program: a project with
// a form that reads and changes a shared list, a manager and two collectors.
type office struct {
	t     *testing.T
	s     *site.Site
	clk   *testkit.Clock
	forms forms.Service
	data  data.Service
	lists entities.Service
	api   *httpapi.API
	apps  *openrosa.Server
	srv   *httptest.Server

	project string
	boss    authz.Principal
	karim   store.Account
	mina    store.Account
	form    string
	version store.FormVersion
	list    store.List
	village store.Entity
}

const (
	picture = "not really a picture"
	// visitForm reads the list of villages, changes a row of it or makes a new one, and takes files.
	visitForm = `<?xml version="1.0"?>
<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml" xmlns:jr="http://openrosa.org/javarosa" xmlns:orx="http://openrosa.org/xforms" xmlns:entities="http://www.opendatakit.org/xforms/entities">
<h:head><h:title>%[2]s</h:title><model entities:entities-version="2024.1.0">
<instance><data id="%[1]s" version="%[3]s"><end/><name/><photo/><voice/><village/><wells/><orx:meta><orx:instanceID/><orx:instanceName/><entity dataset="villages" id="" create="1" update="1" baseVersion=""><label/></entity></orx:meta></data></instance>
<instance id="logo" src="jr://images/logo.png"/><instance id="villages" src="jr://file-csv/villages.csv"/>
<bind nodeset="/data/end" type="dateTime" jr:preload="timestamp" jr:preloadParams="end"/>
<bind nodeset="/data/name" type="string"/><bind nodeset="/data/photo" type="binary"/><bind nodeset="/data/voice" type="binary"/><bind nodeset="/data/village" type="string"/>
<bind nodeset="/data/wells" type="string" entities:saveto="wells"/>
</model></h:head><h:body><input ref="/data/name"><label>নাম</label></input><upload ref="/data/photo" mediatype="image/*"><label>ছবি</label></upload>
<upload ref="/data/voice" mediatype="audio/*"><label>কথা</label></upload><input ref="/data/village"><label>গ্রাম</label></input><input ref="/data/wells"><label>নলকূপ</label></input></h:body></h:html>`
	plainForm = `<?xml version="1.0"?>
<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml">
<h:head><h:title>%[2]s</h:title><model><instance><data id="%[1]s" version="%[3]s"><name/><meta><instanceID/></meta></data></instance>
<bind nodeset="/data/name" type="string"/></model></h:head><h:body><input ref="/data/name"><label>Name</label></input></h:body></h:html>`
)

func eachOffice(t *testing.T, fn func(t *testing.T, o *office)) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) { fn(t, newOffice(t, s, c)) })
}

func newOffice(t *testing.T, s *site.Site, c *testkit.Clock) *office {
	t.Helper()
	o := &office{t: t, s: s, clk: c, forms: forms.Service{Site: s}, data: data.New(s), lists: entities.Service{Site: s}}
	o.letIn(true)
	o.restart()
	o.project = testkit.Project(t, s, "পানি Water")
	_, o.boss = testkit.Person(t, s, "Rina Das", "project-manager", o.project)
	o.karim, _ = testkit.Person(t, s, "Karim Ali", "collector", o.project)
	o.mina, _ = testkit.Person(t, s, "Mina Roy", "collector", o.project)
	var err error
	o.list, err = o.lists.CreateList(ctx, o.may(authz.ListManage), entities.ListNew{Name: "villages", Properties: []string{"wells"}}, "")
	o.must(err)
	o.village, err = o.lists.CreateRow(ctx, o.may(authz.ListEdit), o.list.ID, entities.RowNew{Label: "পূর্ব গ্রাম", Data: map[string]string{"wells": "2"}}, "")
	o.must(err)
	f, err := o.forms.Create(ctx, o.project, "", o.draft("household", "1"), o.by())
	o.must(err)
	o.form = f.ID
	o.version = o.publish(f.ID)
	o.setForm(forms.StatusOpen)
	return o
}

// restart replaces the running program by a new one on the same data.
func (o *office) restart() {
	o.t.Helper()
	if o.srv != nil {
		o.srv.Close()
	}
	var err error
	o.apps, err = openrosa.New(o.s, o.data)
	o.must(err)
	o.api = httpapi.New(o.s)
	h := o.api.Handler(map[string]http.Handler{"/openrosa/": o.apps})
	o.srv = httptest.NewServer(h)
	o.t.Cleanup(o.srv.Close)
}

// behindProxy has the server believe a proxy on this computer.
func (o *office) behindProxy() {
	o.api.TrustProxy, o.apps.TrustProxy, o.api.Proxies = true, true, httpapi.Loopback
}

func (o *office) letIn(on bool) {
	o.t.Helper()
	testkit.Settings(o.t, o.s, func(n *site.Settings) { n.Outside.SurveyApps = on })
}

func (o *office) must(err error) {
	o.t.Helper()
	if err != nil {
		o.t.Fatalf("%+v", err)
	}
}

func (o *office) may(c authz.Cap) authz.Scope {
	o.t.Helper()
	sc, err := authz.Decide(o.boss, c, o.project)
	o.must(err)
	return sc
}

func (o *office) by() forms.By { return forms.By{Who: o.boss} }

func (o *office) read(fn func(t *store.Tx) error)  { o.t.Helper(); o.must(o.s.DB.Read(ctx, fn)) }
func (o *office) write(fn func(t *store.Tx) error) { o.t.Helper(); o.must(o.s.DB.Write(ctx, fn)) }

func (o *office) exec(query string, args ...any) {
	o.t.Helper()
	o.write(func(t *store.Tx) error { return t.MustChange(query, args...) })
}

func (o *office) count(query string, args ...any) (n int) {
	o.t.Helper()
	o.read(func(t *store.Tx) error { return t.Row(query, args, &n) })
	return n
}

func (o *office) upload(text string) string {
	o.t.Helper()
	sha, _, err := o.forms.Upload(ctx, o.project, strings.NewReader(text), o.by())
	o.must(err)
	return sha
}

func (o *office) draft(xmlID, version string) forms.Draft {
	o.t.Helper()
	return forms.Draft{XForm: o.upload(fmt.Sprintf(visitForm, xmlID, "পরিবার "+version, version)),
		Files: []forms.File{{Name: "logo.png", SHA: o.upload(picture)}, {Name: "villages.csv", List: o.list.ID}}}
}

func (o *office) publish(form string) (v store.FormVersion) {
	o.t.Helper()
	o.read(func(t *store.Tx) (err error) { v, err = t.FormDraft(form); return err })
	v, err := o.forms.Publish(ctx, form, forms.Publication{Draft: v.UpdatedAt, AcceptWarnings: true, AcceptDangers: true}, o.by())
	o.must(err)
	return v
}

// plain adds a form without lists and files to a project.
func (o *office) plain(project, xmlID string) (form string, v store.FormVersion) {
	o.t.Helper()
	return o.made(project, fmt.Sprintf(plainForm, xmlID, "A &amp; &lt;B&gt;", "1"))
}

// made adds a form to a project.
func (o *office) made(project, text string, files ...forms.File) (form string, v store.FormVersion) {
	o.t.Helper()
	_, boss := testkit.Person(o.t, o.s, "Boss "+id.New(), "project-manager", project)
	sha, _, err := o.forms.Upload(ctx, project, strings.NewReader(text), forms.By{Who: boss})
	o.must(err)
	f, err := o.forms.Create(ctx, project, "", forms.Draft{XForm: sha, Files: files}, forms.By{Who: boss})
	o.must(err)
	o.read(func(t *store.Tx) (err error) { v, err = t.FormDraft(f.ID); return err })
	v, err = o.forms.Publish(ctx, f.ID, forms.Publication{Draft: v.UpdatedAt, AcceptWarnings: true, AcceptDangers: true}, forms.By{Who: boss})
	o.must(err)
	return f.ID, v
}

// setForm opens or closes the form. People may always change what they have sent.
func (o *office) setForm(status string) {
	o.t.Helper()
	o.must(o.forms.Update(ctx, o.form, forms.Change{Name: "Household visit", Status: status, Access: forms.AccessProject,
		Settings: forms.Settings{AutoSend: true, AllowEditSent: true}}, o.by()))
}

// seal has the records of a form sealed on the phones, for somebody who keeps the key.
func (o *office) seal(form string) {
	o.t.Helper()
	key, err := crypto.NewSealer()
	o.must(err)
	o.must(o.forms.SetEncryption(ctx, form, store.FormEncryption{Mode: forms.ModeE2EE, Recipients: []string{key.Recipient()}}, o.by()))
}

// connect gives a person a phone with another survey app.
func (o *office) connect(person store.Account) (store.SurveyApp, *app) {
	o.t.Helper()
	return o.connectFor(o.project, o.boss, person)
}

func (o *office) connectFor(project string, maker authz.Principal, person store.Account) (store.SurveyApp, *app) {
	o.t.Helper()
	sc, err := authz.Decide(maker, authz.DevicesManage, project)
	o.must(err)
	made, password, err := openrosa.Access{Site: o.s}.Make(ctx, sc, openrosa.Phone{Account: person.ID, Name: "Red phone"}, people.Origin{IP: "192.0.2.1"})
	o.must(err)
	return made, o.appFor(made.Username, password)
}

// answers is what somebody filled in.
type answers struct {
	Instance, Replaces, Version, End, Name, Photo, Voice, Wells string
	// New makes a village with this label, and Row changes one that had the version Base.
	New, Row string
	Base     int64
}

// record writes a record as such an app does.
func record(v answers) (instance, document string) {
	v.Instance, v.Version = cmp.Or(v.Instance, "uuid:"+id.Random()), cmp.Or(v.Version, "1")
	text := func(s string) string {
		var b strings.Builder
		_ = xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<?xml version='1.0' ?><data xmlns:orx="http://openrosa.org/xforms" id="household" version="%s"><end>%s</end><name>%s</name><photo>%s</photo><voice>%s</voice><village>%s</village><wells>%s</wells><orx:meta><orx:instanceID>%s</orx:instanceID>`,
		v.Version, v.End, text(v.Name), text(v.Photo), text(v.Voice), text(v.Row), text(v.Wells), v.Instance)
	if v.Replaces != "" {
		b.WriteString(`<orx:deprecatedID>` + v.Replaces + `</orx:deprecatedID>`)
	}
	b.WriteString(`<orx:instanceName>` + text(v.Name) + `</orx:instanceName>`)
	const entity = `<entity xmlns="http://www.opendatakit.org/xforms/entities" dataset="villages" id="%s" `
	switch {
	case v.New != "":
		fmt.Fprintf(&b, entity+`create="1"><label>%s</label></entity>`, v.New, text(v.Name))
	case v.Row != "":
		fmt.Fprintf(&b, entity+`update="1" baseVersion="%d" trunkVersion="%d" branchId=""/>`, v.Row, v.Base, v.Base)
	}
	b.WriteString(`</orx:meta></data>`)
	return v.Instance, b.String()
}

// find returns the record that has a revision with this instance, or nil.
func (o *office) find(instance string) *data.Record { o.t.Helper(); return o.findIn(o.form, instance) }

func (o *office) findIn(form, instance string) *data.Record {
	o.t.Helper()
	var sub string
	o.read(func(t *store.Tx) error {
		rs, err := t.RevisionsByInstance(form, instance)
		if len(rs) > 0 {
			sub = rs[0].Submission
		}
		return err
	})
	if sub == "" {
		return nil
	}
	r, err := o.data.Get(ctx, o.may(authz.SubmissionRead), sub)
	o.must(err)
	return &r
}

// records counts the records of all forms.
func (o *office) records() int { o.t.Helper(); return o.count(`SELECT COUNT(*) FROM submissions`) }

// file returns a file of a record as the office gets it.
func (o *office) file(r *data.Record, name string) string {
	o.t.Helper()
	_, f, err := o.data.OpenFile(ctx, o.may(authz.SubmissionRead), r.ID, r.Rev, name)
	o.must(err)
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(f)
	o.must(err)
	return string(b)
}

// unused lists the files that nothing refers to, which the server removes after a day.
func (o *office) unused() (shas []string) {
	o.t.Helper()
	o.read(func(t *store.Tx) (err error) { shas, err = t.UnusedBlobs(o.s.Clock.Ms()+1, 1000); return err })
	return shas
}

// until waits for something that another goroutine does.
func until(t *testing.T, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(testkit.Allowed(20 * time.Second)); !done(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("waited too long until %s", what)
		}
	}
}
