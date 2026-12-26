// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package osp_test

import (
	"cmp"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/forms"
	"github.com/obhijatra/obhijatra/server/internal/httpapi"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/messages"
	"github.com/obhijatra/obhijatra/server/internal/osp"
	"github.com/obhijatra/obhijatra/server/internal/osp/osptest"
	"github.com/obhijatra/obhijatra/server/internal/people"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// office is a whole server, with the real services behind the same front door as in the program: a
// project with a form that uses and changes a shared list, a manager and two collectors.
type office struct {
	t     *testing.T
	s     *site.Site
	clk   *testkit.Clock
	forms forms.Service
	data  data.Service
	lists entities.Service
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
	picture  = "not really a picture"
	xformKit = `<?xml version="1.0"?>
<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml" xmlns:jr="http://openrosa.org/javarosa" xmlns:orx="http://openrosa.org/xforms" xmlns:entities="http://www.opendatakit.org/xforms/entities">
<h:head><h:title>%[2]s</h:title><model entities:entities-version="2024.1.0">
<instance><data id="%[1]s" version="%[3]s"><name/><photo/><village/><wells/><phone/><orx:meta><orx:instanceID/><orx:instanceName/><entity dataset="villages" id="" update="1" baseVersion=""/></orx:meta></data></instance>
<instance id="logo" src="jr://images/logo.png"/><instance id="villages" src="jr://file-csv/villages.csv"/>
<bind nodeset="/data/name" type="string"/><bind nodeset="/data/photo" type="binary"/><bind nodeset="/data/village" type="string"/>
<bind nodeset="/data/wells" type="string" entities:saveto="wells"/><bind nodeset="/data/phone" type="string" entities:saveto="phone"/>
</model></h:head><h:body><input ref="/data/name"><label>নাম</label></input><upload ref="/data/photo" mediatype="image/*"><label>ছবি</label></upload>
<input ref="/data/village"><label>গ্রাম</label></input><input ref="/data/wells"><label>নলকূপ</label></input><input ref="/data/phone"><label>ফোন</label></input></h:body></h:html>`
)

func eachOffice(t *testing.T, fn func(t *testing.T, o *office)) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) { fn(t, newOffice(t, s, c)) })
}

func newOffice(t *testing.T, s *site.Site, c *testkit.Clock) *office {
	t.Helper()
	o := &office{t: t, s: s, clk: c, forms: forms.Service{Site: s}, data: data.New(s), lists: entities.Service{Site: s}}
	o.restart()
	o.project = testkit.Project(t, s, "\u09aa\u09be\u09a8\u09bf Water")
	_, o.boss = testkit.Person(t, s, "Rina Das", "project-manager", o.project)
	o.karim, _ = testkit.Person(t, s, "Karim Ali", "collector", o.project)
	o.mina, _ = testkit.Person(t, s, "Mina Roy", "collector", o.project)
	var err error
	o.list, err = o.lists.CreateList(ctx, o.may(authz.ListManage), entities.ListNew{Name: "villages", Properties: []string{"wells", "phone"}}, "")
	o.must(err)
	o.village, err = o.lists.CreateRow(ctx, o.may(authz.ListEdit), o.list.ID, entities.RowNew{Label: "\u09aa\u09c2\u09b0\u09cd\u09ac \u09aa\u09be\u09a1\u09bc\u09be", Data: map[string]string{"wells": "2", "phone": ""}}, "")
	o.must(err)
	f, err := o.forms.Create(ctx, o.project, "", o.draft("household", "1"), o.by())
	o.must(err)
	o.form = f.ID
	o.version = o.publish(f.ID)
	return o
}

// restart replaces the running program by a new one on the same data.
func (o *office) restart() {
	o.t.Helper()
	if o.srv != nil {
		o.srv.Close()
	}
	devices := osp.New(o.s, o.forms, o.data, o.lists)
	o.must(devices.Start(ctx))
	h := httpapi.New(o.s).Handler(map[string]http.Handler{"/osp/": devices})
	o.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o.clk.Add(50 * time.Millisecond) // keeps the speed limit out of the way
		h.ServeHTTP(w, r)
	}))
	o.t.Cleanup(o.srv.Close)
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

func (o *office) draft(xmlID, version string) forms.Draft {
	o.t.Helper()
	up := func(text string) string {
		sha, _, err := o.forms.Upload(ctx, o.project, strings.NewReader(text), o.by())
		o.must(err)
		return sha
	}
	return forms.Draft{XForm: up(fmt.Sprintf(xformKit, xmlID, "\u09aa\u09b0\u09bf\u09ac\u09be\u09b0 "+version, version)),
		Files: []forms.File{{Name: "logo.png", SHA: up(picture)}, {Name: "villages.csv", List: o.list.ID}}}
}

func (o *office) publish(form string) (v store.FormVersion) {
	o.t.Helper()
	o.read(func(t *store.Tx) (err error) { v, err = t.FormDraft(form); return err })
	v, err := o.forms.Publish(ctx, form, forms.Publication{Draft: v.UpdatedAt, AcceptWarnings: true, AcceptDangers: true}, o.by())
	o.must(err)
	return v
}

// privateForm adds a form whose records only the holder of a key can read. It asks what the other form
// asks and changes no list, because the server could not read the changes.
func (o *office) privateForm(key string) (string, store.FormVersion) {
	o.t.Helper()
	d := o.draft("private", "1")
	xform := strings.NewReplacer(`<entity dataset="villages" id="" update="1" baseVersion=""/>`, "", ` entities:saveto="wells"`, "", ` entities:saveto="phone"`, "").
		Replace(fmt.Sprintf(xformKit, "private", "Private", "1"))
	var err error
	d.XForm, _, err = o.forms.Upload(ctx, o.project, strings.NewReader(xform), o.by())
	o.must(err)
	f, err := o.forms.Create(ctx, o.project, "", d, o.by())
	o.must(err)
	v := o.publish(f.ID)
	o.must(o.forms.SetEncryption(ctx, f.ID, store.FormEncryption{Mode: "e2ee", Recipients: []string{key}}, o.by()))
	return f.ID, v
}

// newVersion publishes another version of the form.
func (o *office) newVersion(version string) store.FormVersion {
	o.t.Helper()
	o.must(o.forms.SaveDraft(ctx, o.form, o.draft("household", version), o.by()))
	return o.publish(o.form)
}

func (o *office) setForm(status string, settings forms.Settings) {
	o.t.Helper()
	o.must(o.forms.Update(ctx, o.form, forms.Change{Name: "Household visit", Status: status, Access: forms.AccessProject, Settings: settings}, o.by()))
}

// code makes an enrolment code for a person.
func (o *office) code(person string) string {
	o.t.Helper()
	code, _, err := people.Service{Site: o.s}.EnrolCode(ctx, o.boss, person, o.project, 24*time.Hour, people.Origin{})
	o.must(err)
	return code
}

// phone connects a new device whose clock is right.
func (o *office) phone(person store.Account) *osptest.Client {
	o.t.Helper()
	c := o.newPhone()
	o.must(c.Enrol(ctx, o.code(person.ID), o.s.Signer().KID()))
	return c
}

func (o *office) newPhone() *osptest.Client {
	o.t.Helper()
	c, err := osptest.New(o.srv.URL, &http.Client{Timeout: time.Minute})
	o.must(err)
	c.Now = o.s.Clock.Ms
	return c
}

// answers is what someone wrote down in the form.
type answers struct {
	// Instance and Version are chosen when they are empty.
	Instance, Replaces, Version string
	Name                        string
	Photo                       osptest.File
	// Row, with Base, changes a village; Wells and Phone are the answers saved to it. Branch and Trunk
	// are for a change that follows another one; otherwise it is the first of its branch.
	Row, Branch  string
	Base, Trunk  int64
	Wells, Phone string
	Keys         []string
}

func (o *office) record(v answers) osptest.Record {
	v.Instance = cmp.Or(v.Instance, "uuid:"+id.New())
	version, number := o.version.ID, o.version.Version
	if v.Version != "" {
		version = v.Version
		o.read(func(t *store.Tx) error {
			return t.Row(`SELECT version FROM form_versions WHERE id = ?`, []any{version}, &number)
		})
	}
	var xmlID string
	o.read(func(t *store.Tx) error { // also of a form that was deleted
		return t.Row(`SELECT xml_form_id FROM forms WHERE id = ?`, []any{o.form}, &xmlID)
	})
	text := func(s string) string {
		var b strings.Builder
		_ = xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<data xmlns:orx="http://openrosa.org/xforms" id="%s" version="%s"><name>%s</name><photo>%s</photo><village>%s</village><wells>%s</wells><phone>%s</phone><orx:meta><orx:instanceID>%s</orx:instanceID>`,
		xmlID, number, text(v.Name), text(v.Photo.Name), text(v.Row), text(v.Wells), text(v.Phone), v.Instance)
	if v.Replaces != "" {
		b.WriteString(`<orx:deprecatedID>` + v.Replaces + `</orx:deprecatedID>`)
	}
	b.WriteString(`<orx:instanceName>` + text(v.Name) + `</orx:instanceName>`)
	if v.Row != "" {
		fmt.Fprintf(&b, `<entity xmlns="http://www.opendatakit.org/xforms/entities" dataset="villages" id="%s" update="1" baseVersion="%d" trunkVersion="%d" branchId="%s"/>`, v.Row, v.Base, cmp.Or(v.Trunk, v.Base), cmp.Or(v.Branch, id.Random()))
	}
	b.WriteString(`</orx:meta></data>`)
	r := osptest.Record{Form: o.form, Version: version, Instance: v.Instance, Replaces: v.Replaces, XML: b.String(), Keys: v.Keys}
	if v.Photo.Name != "" {
		r.Files = []osptest.File{v.Photo}
	}
	return r
}

func (o *office) pack(c *osptest.Client, v answers) osptest.Package {
	o.t.Helper()
	p, err := c.Pack(o.record(v))
	o.must(err)
	return p
}

// push sends a package and checks what the receipt says, written "status reason".
func (o *office) push(c *osptest.Client, p osptest.Package, want string) osptest.Receipt {
	o.t.Helper()
	r, err := c.Push(ctx, p, 1<<20)
	o.must(err)
	if got := strings.TrimSpace(r.Status + " " + r.Reason); got != want {
		o.t.Fatalf("receipt says %q, want %q", got, want)
	}
	return r
}

func (o *office) send(c *osptest.Client, v answers, want string) osptest.Package {
	o.t.Helper()
	p := o.pack(c, v)
	o.push(c, p, want)
	return p
}

func (o *office) sync(c *osptest.Client, copy *osptest.Copy) {
	o.t.Helper()
	o.must(c.Sync(ctx, copy, 0))
}

// find returns the record that has a revision with this instance.
func (o *office) find(instance string) data.Record {
	o.t.Helper()
	var sub string
	o.read(func(t *store.Tx) error {
		rs, err := t.RevisionsByInstance(o.form, instance)
		if err == nil && len(rs) == 0 {
			err = store.ErrNotFound
		}
		if err == nil {
			sub = rs[0].Submission
		}
		return err
	})
	r, err := o.data.Get(ctx, o.may(authz.SubmissionRead), sub)
	o.must(err)
	return r
}

// file returns a photo of a record as the office gets it.
func (o *office) file(r data.Record, name string) []byte {
	o.t.Helper()
	_, f, err := o.data.OpenFile(ctx, o.may(authz.SubmissionRead), r.ID, r.Rev, name)
	o.must(err)
	defer f.Close()
	b, err := io.ReadAll(f)
	o.must(err)
	return b
}

func (o *office) row() store.Entity {
	o.t.Helper()
	var e store.Entity
	o.read(func(t *store.Tx) (err error) { e, err = t.EntityByID(o.list.ID, o.village.ID); return err })
	return e
}

func (o *office) message(title string) {
	o.t.Helper()
	_, err := messages.Service{Site: o.s}.Send(ctx, o.may(authz.MessageSend), messages.To{Audience: "everyone"}, title, "\u0995\u09be\u09b2 \u099b\u09c1\u099f\u09bf\u0964", "")
	o.must(err)
}

// reviews returns the review states a device holds, by instance.
func reviews(t *testing.T, copy *osptest.Copy) map[string]data.DeviceItem {
	t.Helper()
	out := map[string]data.DeviceItem{}
	for k, raw := range copy.Objects {
		if !strings.HasPrefix(k, "submission/") {
			continue
		}
		var i data.DeviceItem
		if err := json.Unmarshal(raw, &i); err != nil {
			t.Fatal(err)
		}
		out[i.Instance] = i
	}
	return out
}

// complete checks that a device holds exactly what a new device of the same person gets.
func (o *office) complete(person store.Account, copy *osptest.Copy) {
	o.t.Helper()
	var fresh osptest.Copy
	c := o.phone(person)
	o.sync(c, &fresh)
	dropCommands(copy)
	sameObjects(o.t, copy, &fresh)
	o.write(func(t *store.Tx) error { return t.RevokeDevice(c.Device, 1) }) // a person has at most a few
}

func dropCommands(copy *osptest.Copy) {
	for _, k := range slices.Collect(keysOf(copy)) {
		if strings.HasPrefix(k, "command/") {
			delete(copy.Objects, k)
		}
	}
}

func keysOf(copy *osptest.Copy) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range copy.Objects {
			if !yield(k) {
				return
			}
		}
	}
}
