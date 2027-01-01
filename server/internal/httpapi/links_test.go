// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/links"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func linkSettings(mode string) links.LinkSettings {
	s := links.DefaultSettings()
	s.Mode = mode
	return s
}

// visitForm is a form with a name, a village from a shared list, a photograph, and a row that it makes in
// another shared list.
func visitForm(version string) string {
	return `<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml" xmlns:jr="http://openrosa.org/javarosa" xmlns:entities="http://www.opendatakit.org/xforms/entities">
<h:head><h:title>Visit</h:title><model entities:entities-version="2024.1.0">
<instance><data id="visit" version="` + version + `"><name/><village/><photo/><meta><instanceID/><entity dataset="homes" create="1" id=""><label/></entity></meta></data></instance>
<instance id="villages" src="jr://file-csv/villages.csv"/>
<bind nodeset="/data/name" type="string" entities:saveto="owner"/><bind nodeset="/data/village" type="string"/><bind nodeset="/data/photo" type="binary"/>
<bind nodeset="/data/meta/instanceID" type="string" readonly="true()" jr:preload="uid"/>
<bind nodeset="/data/meta/entity/@id" type="string" readonly="true()"/><setvalue ref="/data/meta/entity/@id" event="odk-instance-first-load" type="string" readonly="true()" value="uuid()"/>
<bind nodeset="/data/meta/entity/label" type="string" calculate=" /data/name "/>
</model></h:head>
<h:body><input ref="/data/name"><label>Name</label></input>
<select1 ref="/data/village"><label>Village</label><itemset nodeset="instance('villages')/root/item"><value ref="name"/><label ref="label"/></itemset></select1>
<upload mediatype="image/*" ref="/data/photo"><label>Photo</label></upload></h:body></h:html>`
}

// linkWorld has a form with a shared list and somebody who may make links.
type linkWorld struct {
	*world
	project, form, villages string
	office                  *browser
	rina                    store.Account
}

func newLinkWorld(t *testing.T, s *site.Site, c *testkit.Clock) *linkWorld {
	t.Helper()
	w := &linkWorld{world: newWorld(t, s, c)}
	w.project = testkit.Project(t, s, "Water")
	w.rina, _ = testkit.Person(t, s, "Rina Das", "project-manager", w.project)
	w.office = w.signIn(w.rina)
	var list ListOut
	w.office.ok("POST", "/api/v1/projects/"+w.project+"/lists", ListNew{Name: "villages", Title: "Villages", Properties: []string{"union"}, Settings: store.ListSettings{Access: "all", Conflicts: "newest"}}, &list)
	w.villages = list.ID
	for name, label := range map[string]string{"v1": "হাট পাড়া", "v2": "=Mill, east"} {
		w.office.ok("POST", "/api/v1/lists/"+list.ID+"/rows", ListRowNew{ID: rowID(name), Label: label, Data: map[string]string{"union": "North"}}, nil)
	}
	w.form = w.publish("Visit", visitForm("1"), FormFileIn{Name: "villages.csv", List: list.ID})
	return w
}

// publish publishes a new form and opens it.
func (w *linkWorld) publish(name, xform string, files ...FormFileIn) string {
	w.t.Helper()
	var f FormOut
	w.office.ok("POST", "/api/v1/projects/"+w.project+"/forms", FormNew{Name: name, Draft: FormDraftIn{XForm: w.office.formFile(w.project, xform), Files: files}}, &f)
	w.office.ok("POST", "/api/v1/forms/"+f.ID+"/publish", PublishIn{Base: f.Draft.SavedAt, AcceptWarnings: true}, &f)
	if f.Status != "open" {
		w.t.Fatalf("%+v", f)
	}
	return f.ID
}

// rowID makes a UUID that is the same for the same text.
func rowID(text string) string {
	h := fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
	return h[:8] + "-" + h[8:12] + "-4" + h[13:16] + "-8" + h[17:20] + "-" + h[20:32]
}

func (w *linkWorld) make(change func(*links.LinkSettings)) PublicLinkOut {
	w.t.Helper()
	st := linkSettings("open")
	st.ShareLists = true
	if change != nil {
		change(&st)
	}
	var out PublicLinkOut
	w.office.ok("POST", "/api/v1/forms/"+w.form+"/links", PublicLinkNew{Name: "For everyone", Settings: st}, &out)
	return out
}

// change saves other settings of a link.
func (w *linkWorld) change(l PublicLinkOut, change func(*links.LinkSettings)) {
	w.t.Helper()
	var now PublicLinkOut
	w.office.ok("GET", "/api/v1/links/"+l.ID, nil, &now)
	change(&now.Settings)
	w.office.ok("PUT", "/api/v1/links/"+l.ID, PublicLinkIn{Name: now.Name, Settings: now.Settings, Revision: now.Revision}, nil)
}

// visitor is somebody without an account who has a link.
type visitor struct {
	t     *testing.T
	base  string
	token string
	from  string // their address, if there is a proxy
	open  visitOpening
}

type visitOpening struct {
	Mode, Title, Pass string
	Answered          bool
	Form              *struct {
		VersionID string `json:"version_id"`
		ID        string `json:"xml_form_id"`
		XForm     struct{ SHA256 string }
		Files     []struct {
			Name, Type, SHA256 string
			List               bool
		}
	}
	Seal *struct {
		Mode       string
		Recipients []string
	}
	Limits  struct{ File, Record int64 }
	Prefill map[string]string
	Sum     *visitSum
}

type visitSum struct {
	A, B   int64
	Ticket string
}

type visitProblem struct {
	Status  int
	Code    string
	OpensAt int64 `json:"opens_at"`
	Begun   bool
	Until   int64
	Sum     *visitSum
	Files   []int
}

func (w *linkWorld) visitor(address string) *visitor {
	w.t.Helper()
	at, token, ok := strings.Cut(address, "/f/#")
	if !ok || at != PlainAddress(strings.TrimPrefix(w.srv.URL, "http://")) || len(token) != 22 {
		w.t.Fatalf("address %q", address)
	}
	return &visitor{t: w.t, base: w.srv.URL, token: token}
}

func (v *visitor) do(method, path, kind string, body []byte, h map[string]string) (*http.Response, []byte, visitProblem) {
	v.t.Helper()
	r, err := http.NewRequestWithContext(context.Background(), method, v.base+"/public/v1/"+path, bytes.NewReader(body))
	if err != nil {
		v.t.Fatal(err)
	}
	r.Header.Set("Authorization", "Link "+v.token)
	if kind != "" {
		r.Header.Set("Content-Type", kind)
	}
	if v.from != "" {
		r.Header.Set("X-Forwarded-For", v.from)
		r.Header.Set("X-Forwarded-Proto", "https")
	}
	for k, x := range h {
		r.Header.Set(k, x)
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		v.t.Fatal(err)
	}
	defer res.Body.Close()
	out, err := io.ReadAll(res.Body)
	if err != nil {
		v.t.Fatal(err)
	}
	var p visitProblem
	if res.StatusCode >= 400 {
		if err := json.Unmarshal(out, &p); err != nil || p.Status != res.StatusCode {
			v.t.Fatalf("%s %s: %d %s", method, path, res.StatusCode, out)
		}
	}
	return res, out, p
}

// opens opens the form and returns the code of the problem, if there is one.
func (v *visitor) opens() string {
	v.t.Helper()
	_, out, p := v.do("GET", "form", "", nil, nil)
	if p.Code == "" { // else they keep the page they have
		v.open = visitOpening{}
		if err := json.Unmarshal(out, &v.open); err != nil {
			v.t.Fatal(err)
		}
	}
	return p.Code
}

func (v *visitor) mustOpen() {
	v.t.Helper()
	if code := v.opens(); code != "" {
		v.t.Fatal(code)
	}
}

func hashOf(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

// photo is a file of a record: plain, and as the visitor sends it.
type photo struct {
	name          string
	plain, sealed []byte
	receipt       string
}

func (v *visitor) seal(plain []byte) []byte {
	v.t.Helper()
	sealed, err := crypto.Seal(plain, v.open.Seal.Recipients...)
	if err != nil {
		v.t.Fatal(err)
	}
	return sealed
}

func (v *visitor) sendFile(name, content string) photo {
	v.t.Helper()
	p := photo{name: name, plain: []byte(content), sealed: v.seal([]byte(content))}
	if code := v.put(&p); code != "" {
		v.t.Fatal(code)
	}
	return p
}

func (v *visitor) put(p *photo) string {
	v.t.Helper()
	_, out, problem := v.do("PUT", "files/"+hashOf(p.sealed), "application/octet-stream", p.sealed, map[string]string{"Obhijatra-Pass": v.open.Pass})
	var got struct{ Receipt string }
	_ = json.Unmarshal(out, &got)
	p.receipt = got.Receipt
	return problem.Code
}

// answers is what a visitor sends.
type answers struct {
	Pass        string   `json:"-"`
	Record      string   `json:"-"`
	Instance    string   `json:"instance"`
	VersionID   string   `json:"version_id"`
	Mode        string   `json:"mode"`
	Content     string   `json:"content"`
	Files       []string `json:"files"`
	FinishedAgo int64    `json:"finished_ago"`
}

func visitXML(instance, name, village, photo, version string) string {
	return `<data xmlns:jr="http://openrosa.org/javarosa" xmlns="" id="visit" version="` + version + `"><name>` + name + `</name><village>` + village + `</village><photo>` + photo + `</photo><meta><instanceID>` + instance +
		`</instanceID><entity dataset="homes" create="1" id="` + rowID(instance) + `"><label>` + name + `</label></entity></meta></data>`
}

// fill makes a record of the answers.
func (v *visitor) fill(name string, photos ...photo) answers {
	v.t.Helper()
	instance := "uuid:" + id.New()
	file := ""
	if len(photos) > 0 {
		file = photos[0].name
	}
	return v.pack(instance, strings.Replace(visitXML(instance, name, rowID("v1"), file, "1"), `id="visit"`, `id="`+v.open.Form.ID+`"`, 1), photos...)
}

func (v *visitor) pack(instance, xml string, photos ...photo) answers {
	v.t.Helper()
	files, receipts := []map[string]any{}, []string{}
	for _, p := range photos {
		files = append(files, map[string]any{"name": p.name, "type": "image/jpeg", "size": len(p.plain), "sha256": hashOf(p.plain), "blob": hashOf(p.sealed)})
		receipts = append(receipts, p.receipt)
	}
	plain, err := json.Marshal(map[string]any{"format": "obhijatra-content/1", "instance": xml, "files": files})
	if err != nil {
		v.t.Fatal(err)
	}
	return answers{Pass: v.open.Pass, Instance: instance, VersionID: v.open.Form.VersionID, Mode: v.open.Seal.Mode, Content: base64.RawURLEncoding.EncodeToString(v.seal(plain)), Files: receipts, FinishedAgo: 60_000}
}

// send sends a record and returns its status, or the code of the problem.
func (v *visitor) send(a answers) string {
	v.t.Helper()
	status, p := v.sending(a)
	return status + p.Code
}

func (v *visitor) sending(a answers) (string, visitProblem) {
	v.t.Helper()
	b, err := json.Marshal(a)
	if err != nil {
		v.t.Fatal(err)
	}
	_, out, p := v.do("POST", "records", "application/json", b, map[string]string{"Obhijatra-Pass": a.Pass, "Obhijatra-Record": a.Record})
	var got struct{ Status string }
	if p.Code == "" {
		_ = json.Unmarshal(out, &got)
	}
	return got.Status, p
}

// purge deletes records for good.
func (w *linkWorld) purge(ids ...string) {
	w.t.Helper()
	w.office.ok("POST", "/api/v1/forms/"+w.form+"/submissions/delete", RecordIDsIn{IDs: ids}, nil)
	w.office.ok("POST", "/api/v1/me/confirm", ConfirmIn{testkit.Password}, nil)
	w.office.ok("POST", "/api/v1/forms/"+w.form+"/submissions/purge", RecordIDsIn{IDs: ids}, nil)
}

func (w *linkWorld) records() []RecordOut {
	w.t.Helper()
	var page RecordPage
	w.office.ok("POST", "/api/v1/forms/"+w.form+"/submissions/query", RecordQueryIn{Records: data.RecordSelection{Quarantined: "with"}, Limit: 100}, &page)
	return page.Rows
}

func TestAnswerByLink(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newLinkWorld(t, s, c)
		l := w.make(func(st *links.LinkSettings) {
			st.Intro, st.Thanks, st.Follow = "Hello", "Thank you", "https://example.org/next?a=b"
		})
		if l.Status != "active" || l.Blocked != "" || l.CreatedByName != "Rina Das" || l.Project != w.project {
			t.Errorf("%+v", l)
		}
		v := w.visitor(l.URL)
		v.mustOpen()
		if o := v.open; o.Mode != "open" || o.Title != "Visit" || o.Answered || o.Sum != nil || o.Pass == "" || o.Seal.Mode != "sealed" || len(o.Form.Files) != 1 || !o.Form.Files[0].List || o.Limits.File != 20<<20 || o.Limits.Record != 100<<20 {
			t.Fatalf("%+v", o)
		}
		res, body, _ := v.do("GET", "files/"+v.open.Form.XForm.SHA256, "", nil, nil)
		if string(body) != visitForm("1") || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/xml") || !strings.Contains(res.Header.Get("Cache-Control"), "immutable") {
			t.Errorf("%v %s", res.Header, body)
		}
		_, body, _ = v.do("GET", "lists/villages.csv", "", nil, nil)
		rows, err := csv.NewReader(bytes.NewReader(body)).ReadAll()
		slices.SortFunc(rows[1:], func(a, b []string) int { return strings.Compare(a[1], b[1]) })
		if err != nil || len(rows) != 3 || !slices.Equal(rows[0], []string{"name", "label", "__version", "union"}) || !slices.Equal(rows[1], []string{rowID("v2"), "=Mill, east", "1", "North"}) {
			t.Errorf("%q %v", rows, err)
		}

		hook := w.addHook(w.project)
		first := v.fill("Asha", v.sendFile("front.jpg", "a photograph"))
		if got := v.send(first); got != "accepted" {
			t.Fatal(got)
		}
		if got := v.send(first); got != "duplicate" {
			t.Error("again:", got)
		}
		rs := w.records()
		if len(rs) != 1 || rs[0].Source != "public" || rs[0].Link != l.ID || rs[0].Account != "" || rs[0].Files != 1 || rs[0].FilesMissing != 0 || rs[0].Quarantine != "" || rs[0].CompletedAt != c.Now().UnixMilli()-60_000 {
			t.Fatalf("%+v", rs)
		}
		var rec RecordDetail
		w.office.ok("GET", "/api/v1/submissions/"+rs[0].ID, nil, &rec)
		if rec.Record.LinkName != "For everyone" || rs[0].LinkName != "For everyone" || rec.LinkPerson != "" || !strings.Contains(string(rec.Data), "Asha") {
			t.Errorf("%+v", rec)
		}
		if status, got := w.office.do("GET", "/api/v1/submissions/"+rs[0].ID+"/files/front.jpg", nil); status != 200 || string(got) != "a photograph" {
			t.Errorf("%d %q", status, got)
		}
		var table ExportOut
		w.office.ok("POST", "/api/v1/forms/"+w.form+"/exports", ExportIn{Format: "csv", Fields: []string{"name"}, System: true}, &table)
		if _, file := w.office.get("/api/v1/forms/"+w.form+"/exports/"+table.ID, nil); !strings.Contains(file, ",_source,_link,") || !strings.Contains(file, ",public,For everyone,") {
			t.Errorf("the table says which link it was: %s", file)
		}
		w.office.ok("GET", "/api/v1/links/"+l.ID, nil, &l)
		if l.Records != 1 || l.LastRecordAt != c.Now().UnixMilli() {
			t.Errorf("%+v", l)
		}
		// Other programs hear of it as of any other record, and once.
		var told HookMessages
		w.office.ok("GET", hookAt(hook)+"/messages", nil, &told)
		if len(told.Messages) != 1 || told.Messages[0].Kind != data.HookReceived || told.Messages[0].Record != rs[0].ID {
			t.Errorf("%+v", told)
		}

		// What a stranger asks of a shared list waits for a person.
		var lists []ListOut
		w.office.ok("GET", "/api/v1/projects/"+w.project+"/lists", nil, &lists)
		homes := lists[slices.IndexFunc(lists, func(l ListOut) bool { return l.Name == "homes" })]
		if *homes.Rows != 0 || *homes.Held != 1 {
			t.Errorf("rows %d, held %d", *homes.Rows, *homes.Held)
		}

		// Nothing about the visitor is kept. The address of the webhook above looks the same.
		for table, rows := range testkit.Rows(t, s.DB) {
			for _, row := range rows {
				if table != "sessions" && table != "audit_log" && table != "hooks" && strings.Contains(row, "127.0.0.1") {
					t.Errorf("%s holds an address: %s", table, row)
				}
				if strings.Contains(row, v.token) {
					t.Errorf("%s holds the token in the open", table)
				}
			}
		}
		var log struct{ Entries []struct{ Action, IP string } }
		owner := w.as("Karim Ali", authz.RoleOwner, "")
		owner.ok("GET", "/api/v1/audit?limit=100", nil, &log)
		for _, e := range log.Entries {
			if e.Action == "submission.received" && e.IP != "" {
				t.Errorf("the log holds the address of a visitor: %+v", e)
			}
		}
	})
}

func TestLinkOpensAndCloses(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newLinkWorld(t, s, c)
		now := c.Now().UnixMilli()
		hour := time.Hour.Milliseconds()
		l := w.make(func(st *links.LinkSettings) { st.OpensAt, st.ClosesAt, st.MaxRecords = now+hour, now+3*hour, 3 })
		v := w.visitor(l.URL)
		if _, _, p := v.do("GET", "form", "", nil, nil); p.Code != "link_early" || p.OpensAt != now+hour {
			t.Errorf("%+v", p)
		}
		c.Add(time.Hour)
		v.mustOpen()
		early := v.fill("Early")
		if got := v.send(early); got != "accepted" {
			t.Error(got)
		}
		late := v.fill("Late")
		c.Add(2 * time.Hour)
		if _, _, p := v.do("GET", "form", "", nil, nil); p.Code != "link_closed" || !p.Begun || p.Until != now+27*hour {
			t.Errorf("after the end: %+v", p)
		}
		if got := v.send(late); got != "accepted" {
			t.Error("begun before the end:", got)
		}
		if got := v.send(early); got != "duplicate" {
			t.Error(got)
		}
		c.Add(24 * time.Hour)
		if _, _, p := v.do("GET", "form", "", nil, nil); p.Code != "link_closed" || p.Begun || p.Until != 0 {
			t.Errorf("a day after the end: %+v", p)
		}
		tooLate := late
		tooLate.Instance = "uuid:" + id.New()
		if got := v.send(tooLate); got != "link_closed" {
			t.Error("a day later:", got)
		}
		if got := v.send(late); got != "duplicate" {
			t.Error("what is here is here:", got)
		}
		w.office = w.signIn(w.rina) // the day is over for the office too

		w.change(l, func(st *links.LinkSettings) { st.ClosesAt = 0 })
		v.mustOpen()
		held := v.fill("Third")
		to := func(status string) {
			w.office.ok("POST", "/api/v1/links/"+l.ID+"/status", PublicLinkStatusIn{status}, nil)
		}
		to("paused")
		if a, b := v.opens(), v.send(held); a != "link_paused" || b != "link_paused" {
			t.Error(a, b)
		}
		to("active")
		if got := v.send(held); got != "accepted" {
			t.Error(got)
		}
		held.Instance = "uuid:" + id.New()
		if a, b := v.opens(), v.send(held); a != "link_full" || b != "link_full" {
			t.Error(a, b)
		}
		w.change(l, func(st *links.LinkSettings) { st.MaxRecords = 0 })
		v.mustOpen()

		// The form itself.
		more := v.fill("Fourth")
		status := func(status string) {
			w.office.ok("PUT", "/api/v1/forms/"+w.form, FormIn{Name: "Visit", Status: status, Access: "project"}, nil)
		}
		status("closing")
		if _, _, p := v.do("GET", "form", "", nil, nil); p.Code != "link_closed" || !p.Begun || p.Until != 0 {
			t.Errorf("a form that is closing: %+v", p)
		}
		if got := v.send(more); got != "accepted" {
			t.Error(got)
		}
		status("closed")
		if _, _, p := v.do("GET", "form", "", nil, nil); p.Code != "link_closed" || p.Begun {
			t.Errorf("a closed form: %+v", p)
		}
		if got := v.send(v.fill("Fifth")); got != "link_closed" {
			t.Error(got)
		}
		status("open")
		v.mustOpen()

		to("revoked")
		if a, b := v.opens(), v.send(more); a != "link_unknown" || b != "link_unknown" {
			t.Error(a, b)
		}
		w.office.fails("POST", "/api/v1/links/"+l.ID+"/status", PublicLinkStatusIn{"active"}, "link_revoked")
		w.office.fails("PUT", "/api/v1/links/"+l.ID, PublicLinkIn{Name: "x", Settings: l.Settings}, "link_revoked")
		if n := len(w.records()); n != 4 {
			t.Error(n, "records")
		}
	})
}

func TestLinkForPersons(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newLinkWorld(t, s, c)
		var guests ListOut
		w.office.ok("POST", "/api/v1/projects/"+w.project+"/lists", ListNew{Name: "guests", Title: "Guests", Properties: []string{"phone"}, Settings: store.ListSettings{Access: "owner", Conflicts: "newest"}}, &guests)
		row := func(name string) string {
			w.office.ok("POST", "/api/v1/lists/"+guests.ID+"/rows", ListRowNew{ID: rowID(name), Label: name, Data: map[string]string{"phone": "0123"}}, nil)
			return rowID(name)
		}
		row("Asha")
		row("=Badal")
		l := w.make(func(st *links.LinkSettings) {
			st.Mode, st.List, st.Prefill = "person", guests.ID, map[string]string{"name": "label", "village": "phone"}
		})
		if l.URL != "" {
			t.Error("the link itself has an address")
		}
		at := "/api/v1/links/" + l.ID + "/people"
		var made PublicLinkPeopleMade
		w.office.ok("POST", at, nil, &made)
		if made.Made != 2 || made.More {
			t.Errorf("%+v", made)
		}
		w.office.ok("POST", at, nil, &made)
		if made.Made != 0 {
			t.Errorf("again: %+v", made)
		}
		people := func(query string) map[string]PublicLinkPerson {
			var ps PublicLinkPeople
			w.office.ok("GET", at+query, nil, &ps)
			out := map[string]PublicLinkPerson{}
			for _, p := range ps.People {
				out[p.Label] = p
			}
			return out
		}
		all := people("")
		asha, badal := w.visitor(all["Asha"].URL), w.visitor(all["=Badal"].URL)
		asha.mustOpen()
		badal.mustOpen()
		if want := map[string]string{"name": "Asha", "village": "0123"}; !maps.Equal(asha.open.Prefill, want) {
			t.Errorf("%+v", asha.open.Prefill)
		}
		one, two := asha.fill("Asha"), asha.fill("Asha again")
		if a, b, d := asha.send(one), asha.send(two), asha.send(one); a != "accepted" || b != "already_answered" || d != "duplicate" {
			t.Error(a, b, d)
		}
		foreign := badal.fill("Badal")
		foreign.Pass = asha.open.Pass
		if got := badal.send(foreign); got != "pass_needed" {
			t.Error("the pass of somebody else:", got)
		}
		asha.mustOpen()
		if !asha.open.Answered || asha.open.Form != nil || asha.open.Pass != "" {
			t.Errorf("%+v", asha.open)
		}
		done, waiting := people("?state=answered"), people("?state=waiting")
		if len(done) != 1 || done["Asha"].AnsweredAt == 0 || len(waiting) != 1 || waiting["=Badal"].AnsweredAt != 0 {
			t.Errorf("%+v %+v", done, waiting)
		}
		var rec RecordDetail
		w.office.ok("GET", "/api/v1/submissions/"+done["Asha"].Submission, nil, &rec)
		if rec.LinkPerson != "Asha" {
			t.Errorf("%+v", rec.LinkPerson)
		}

		// Once more, with the first record staying Asha's.
		w.office.fails("POST", at+"/"+all["=Badal"].ID+"/again", nil, "link_not_answered")
		w.office.ok("POST", at+"/"+all["Asha"].ID+"/again", nil, nil)
		asha.mustOpen()
		if got := asha.send(asha.fill("Asha")); got != "accepted" {
			t.Error(got)
		}
		for _, r := range w.records() {
			w.office.ok("GET", "/api/v1/submissions/"+r.ID, nil, &rec)
			if rec.LinkPerson != "Asha" {
				t.Errorf("%+v", rec.LinkPerson)
			}
		}

		// A new address, because the old one was sent to the wrong person.
		w.office.ok("POST", at+"/"+all["=Badal"].ID+"/renew", nil, nil)
		if got := badal.opens(); got != "link_unknown" {
			t.Error(got)
		}
		badal = w.visitor(people("")["=Badal"].URL)
		badal.mustOpen()

		// The file to send them out with.
		status, file := w.office.do("GET", at+"/file", nil)
		rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(file, []byte("\uFEFF")))).ReadAll()
		if status != 200 || err != nil || len(rows) != 3 || !slices.Equal(rows[0], []string{"name", "label", "phone", "link", "answered_at", "record"}) {
			t.Fatalf("%d %q %v", status, rows, err)
		}
		for _, r := range rows[1:] {
			if r[0] == rowID("=Badal") && (r[1] != "'=Badal" || r[3] != people("")["=Badal"].URL || r[4] != "" || r[5] != "") {
				t.Errorf("%q", r)
			}
			if r[0] == rowID("Asha") && (r[4] == "" || r[5] != people("")["Asha"].Submission) {
				t.Errorf("%q", r)
			}
		}

		// Whoever is taken off the list has no link any more, but what they had begun still comes.
		begun := badal.fill("Badal")
		w.office.ok("DELETE", "/api/v1/lists/"+guests.ID+"/rows/"+rowID("=Badal"), nil, nil)
		for _, path := range []string{"form", "files/" + badal.open.Form.XForm.SHA256, "lists/villages.csv"} {
			if _, _, p := badal.do("GET", path, "", nil, nil); p.Code != "link_unknown" {
				t.Errorf("%s for somebody who was taken off the list: %+v", path, p)
			}
		}
		if _, _, p := badal.do("POST", "pass", "application/json", []byte(`{"ticket":"x","answer":1}`), nil); p.Code != "link_unknown" {
			t.Errorf("%+v", p)
		}
		if got := badal.send(begun); got != "accepted" {
			t.Error(got)
		}
		if gone := people("")[""]; gone.ID != all["=Badal"].ID || gone.Row != "" || gone.AnsweredAt == 0 {
			t.Errorf("%+v", people(""))
		}
		if _, file := w.office.do("GET", at+"/file", nil); bytes.Contains(file, []byte("Badal")) || !bytes.Contains(file, []byte("Asha")) {
			t.Errorf("%s", file)
		}

		// Who may not see the whole list may not make links from it.
		limited := w.limitedManager()
		limited.fails("GET", at, nil, "not_allowed")
		limited.fails("GET", at+"/file", nil, "not_allowed")
		limited.fails("POST", at, nil, "not_allowed")
		limited.fails("POST", "/api/v1/forms/"+w.form+"/links", PublicLinkNew{Name: "x", Settings: l.Settings}, "share_lists:not_yours_to_share")
		// But they look after one, so they can change what has nothing to do with the list.
		st := l.Settings
		st.ClosesAt = c.Now().Add(time.Hour).UnixMilli()
		limited.ok("PUT", "/api/v1/links/"+l.ID, PublicLinkIn{Name: "Guests", Settings: st, Revision: l.Revision}, nil)
		st.Prefill = map[string]string{"name": "phone"}
		limited.fails("PUT", "/api/v1/links/"+l.ID, PublicLinkIn{Name: "Guests", Settings: st}, "list:not_yours_to_share")

		// The list goes only after the links that were made from it.
		w.office.fails("DELETE", "/api/v1/lists/"+guests.ID, nil, "list_has_links")
		w.office.ok("POST", "/api/v1/links/"+l.ID+"/status", PublicLinkStatusIn{"revoked"}, nil)
		w.office.ok("DELETE", "/api/v1/lists/"+guests.ID, nil, nil)
		if got := people(""); len(got) != 1 || got[""].Row != "" {
			t.Errorf("people of a deleted list: %+v", got)
		}
		if _, file := w.office.do("GET", at+"/file", nil); bytes.Contains(file, []byte("Asha")) {
			t.Errorf("%s", file)
		}
	})
}

// limitedManager may make links, but sees only their own rows of shared lists.
func (w *linkWorld) limitedManager() *browser {
	w.t.Helper()
	b := w.as("Limited", "", "")
	var who Me
	b.ok("GET", "/api/v1/me", nil, &who)
	w.tx(func(t *store.Tx) error {
		return t.PutRole(store.Role{ID: "limited", Scope: "project", Name: "Limited", Caps: []authz.Cap{authz.ProjectRead, authz.FormRead, authz.LinksManage, authz.ListRead}, CreatedAt: 1})
	})
	w.holds(who.ID, "limited", w.project, authz.Rows{Kind: "own"}, 0)
	return b
}

func TestLinkSettingsAreChecked(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newLinkWorld(t, s, c)
		at := "/api/v1/forms/" + w.form + "/links"
		tried := func(change func(*links.LinkSettings), code string) {
			t.Helper()
			st := linkSettings("open")
			st.ShareLists = true
			change(&st)
			w.office.fails("POST", at, PublicLinkNew{Name: "x", Settings: st}, code)
		}
		for code, change := range map[string]func(*links.LinkSettings){
			"mode:choice":                 func(st *links.LinkSettings) { st.Mode = "all" },
			"closes_at:before_start":      func(st *links.LinkSettings) { st.OpensAt, st.ClosesAt = 5, 5 },
			"opens_at:range":              func(st *links.LinkSettings) { st.OpensAt = -1 },
			"closes_at:range":             func(st *links.LinkSettings) { st.ClosesAt = -1 },
			"max_records:range":           func(st *links.LinkSettings) { st.MaxRecords = -1 },
			"per_hour:range":              func(st *links.LinkSettings) { st.PerHour = 0 },
			"max_file_mb:range":           func(st *links.LinkSettings) { st.MaxFileMB = 500 },
			"share_lists:form_reads_list": func(st *links.LinkSettings) { st.ShareLists = false },
			"list:required":               func(st *links.LinkSettings) { st.Mode = "person" },
			"list:choice":                 func(st *links.LinkSettings) { st.Mode, st.List = "person", id.New() },
			"list:not_for_mode":           func(st *links.LinkSettings) { st.List = w.villages },
			"prefill:not_for_mode":        func(st *links.LinkSettings) { st.Prefill = map[string]string{"name": "label"} },
			"prefill:question_unknown": func(st *links.LinkSettings) {
				st.Mode, st.List, st.Prefill = "person", w.villages, map[string]string{"nom": "label"}
			},
			"prefill:property_unknown": func(st *links.LinkSettings) {
				st.Mode, st.List, st.Prefill = "person", w.villages, map[string]string{"name": "phone"}
			},
			"intro:length": func(st *links.LinkSettings) { st.Intro = strings.Repeat("ক", 4001) },
		} {
			tried(change, code)
		}
		for _, page := range []string{"http://example.org", "javascript:alert(1)", "https://", "//example.org", "https://a:b@example.org/", "example.org"} {
			tried(func(st *links.LinkSettings) { st.Follow = page }, "follow:https_address")
		}
		w.office.fails("POST", at, PublicLinkNew{Name: " ", Settings: linkSettings("open")}, "name:length")

		l := w.make(nil)
		st := l.Settings
		st.Mode = "once"
		w.office.fails("PUT", "/api/v1/links/"+l.ID, PublicLinkIn{Name: "x", Settings: st}, "mode:fixed")
		w.office.fails("PUT", "/api/v1/links/"+l.ID, PublicLinkIn{Name: "x", Settings: l.Settings, Revision: "old"}, "changed_meanwhile")
		w.office.fails("GET", "/api/v1/links/"+l.ID+"/people", nil, "link_not_for_people")
		w.office.fails("GET", "/api/v1/links/"+l.ID+"/people/file", nil, "link_not_for_people")

		// The rules of a list change later. Then its rows go to nobody by a link.
		v := w.visitor(l.URL)
		v.mustOpen()
		begun := v.fill("Asha")
		w.office.ok("PUT", "/api/v1/lists/"+w.villages, ListIn{Title: "Villages", Settings: store.ListSettings{Access: "owner", Conflicts: "newest"}}, nil)
		if got := v.opens(); got != "link_paused" {
			t.Error(got)
		}
		if _, _, p := v.do("GET", "lists/villages.csv", "", nil, nil); p.Code != "link_paused" {
			t.Errorf("%+v", p)
		}
		w.office.ok("GET", "/api/v1/links/"+l.ID, nil, &l)
		if l.Blocked != "lists" {
			t.Errorf("%+v", l)
		}
		tried(func(*links.LinkSettings) {}, "share_lists:list_limited")
		if got := v.send(begun); got != "accepted" {
			t.Error("begun before that:", got)
		}

		// A neighbour of the project.
		other := w.as("Neighbour", "project-manager", testkit.Project(t, s, "Schools"))
		for _, try := range [][2]string{{"GET", at}, {"GET", "/api/v1/links/" + l.ID}, {"GET", "/api/v1/links/" + l.ID + "/people"}} {
			other.fails(try[0], try[1], nil, "not_found")
		}
	})
}

func TestWhatAStrangerMayNotSend(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newLinkWorld(t, s, c)
		l := w.make(func(st *links.LinkSettings) { st.MaxFileMB, st.PerHour = 1, 1000 })
		v, other := w.visitor(l.URL), w.visitor(w.make(func(st *links.LinkSettings) { st.PerHour = 1000 }).URL)
		v.mustOpen()
		other.mustOpen()

		for _, token := range []string{"", id.Token(16), strings.ToLower(v.token), v.token + "A", l.ID} {
			if token == v.token {
				continue
			}
			if got := (&visitor{t: t, base: v.base, token: token}).opens(); got != "link_unknown" {
				t.Errorf("token %q: %q", token, got)
			}
		}
		for _, path := range []string{"files/" + hashOf([]byte("x")), "files/x", "lists/homes.csv", "lists/..%2Fform", "x", ""} {
			if _, _, p := v.do("GET", path, "", nil, nil); p.Code != "not_found" {
				t.Errorf("%s: %+v", path, p)
			}
		}

		// Files.
		good := photo{name: "a.jpg", plain: []byte("a"), sealed: v.seal([]byte("a"))}
		put := func(name string, body []byte, pass string) string {
			_, _, p := v.do("PUT", "files/"+name, "", body, map[string]string{"Obhijatra-Pass": pass})
			return p.Code
		}
		big := v.seal(bytes.Repeat([]byte("b"), 1<<20+1))
		broken := bytes.Clone(good.sealed)
		broken[len(broken)-1] ^= 1
		for what, got := range map[string][2]string{
			"no pass":            {put(hashOf(good.sealed), good.sealed, ""), "pass_needed"},
			"a pass of another":  {put(hashOf(good.sealed), good.sealed, other.open.Pass), "pass_needed"},
			"another hash":       {put(hashOf([]byte("x")), good.sealed, v.open.Pass), "record_invalid"},
			"no hash":            {put("x", good.sealed, v.open.Pass), "record_invalid"},
			"not sealed":         {put(hashOf([]byte("plain")), []byte("plain"), v.open.Pass), "record_invalid"},
			"a broken seal":      {put(hashOf(broken), broken, v.open.Pass), "record_invalid"},
			"cut off":            {put(hashOf(good.sealed[:len(good.sealed)-3]), good.sealed[:len(good.sealed)-3], v.open.Pass), "record_invalid"},
			"too large, opened":  {put(hashOf(big), big, v.open.Pass), "too_large"},
			"too large, sealed":  {put(hashOf(big), bytes.Repeat([]byte("x"), 3<<20), v.open.Pass), "too_large"},
			"an endless opening": {put(hashOf(big), append([]byte("age-encryption.org/v1\n-> x "), bytes.Repeat([]byte("x"), 900<<10)...), v.open.Pass), "record_invalid"},
		} {
			if got[0] != got[1] {
				t.Errorf("%s: %q, not %q", what, got[0], got[1])
			}
		}
		if code := v.put(&good); code != "" {
			t.Fatal(code)
		}
		foreign := good
		if code := other.put(&foreign); code != "" {
			t.Fatal(code)
		}

		// Records.
		changed := func(fn func(*answers)) answers {
			a := v.fill("Asha", good)
			fn(&a)
			return a
		}
		instance := "uuid:" + id.New()
		xml := visitXML(instance, "Asha", rowID("v1"), "", "1")
		noFile := v.fill("Asha", good)
		noFile.Files = []string{}
		unnamed := v.fill("Asha")
		unnamed.Files = []string{good.receipt}
		otherPlain := good
		otherPlain.plain = []byte("b")
		twice := v.fill("Asha", good)
		twice.Files = []string{good.receipt, good.receipt}
		for what, try := range map[string]struct {
			send answers
			want string
		}{
			"no pass":                  {changed(func(a *answers) { a.Pass = "" }), "pass_needed"},
			"a made-up pass":           {changed(func(a *answers) { a.Pass = a.Pass[:10] + "A" + a.Pass[11:] }), "pass_needed"},
			"a pass of another":        {changed(func(a *answers) { a.Pass = other.open.Pass }), "pass_needed"},
			"a receipt as pass":        {changed(func(a *answers) { a.Pass = good.receipt }), "pass_needed"},
			"no instance":              {changed(func(a *answers) { a.Instance = "" }), "record_invalid"},
			"a strange instance":       {changed(func(a *answers) { a.Instance = "uuid:x\n" }), "record_invalid"},
			"an endless instance":      {changed(func(a *answers) { a.Instance = strings.Repeat("আ", 300) }), "record_invalid"},
			"a strange mark":           {changed(func(a *answers) { a.Record = "uuid:x" }), "record_invalid"},
			"another version":          {changed(func(a *answers) { a.VersionID = id.New() }), "version_unknown"},
			"no mode":                  {changed(func(a *answers) { a.Mode = "" }), "record_invalid"},
			"not sealed to an office":  {changed(func(a *answers) { a.Mode = "e2ee" }), "record_invalid"},
			"not sealed":               {changed(func(a *answers) { a.Content = "AAAA" }), "record_invalid"},
			"not base64url":            {changed(func(a *answers) { a.Content += "=" }), "record_invalid"},
			"a made-up receipt":        {changed(func(a *answers) { a.Files = []string{"x"} }), "files_missing"},
			"a receipt of another":     {changed(func(a *answers) { a.Files = []string{foreign.receipt} }), "files_missing"},
			"a file without receipt":   {noFile, "record_invalid"},
			"a file nobody names":      {unnamed, "record_invalid"},
			"another file":             {v.fill("Asha", otherPlain), "record_invalid"},
			"a record that corrects":   {v.pack(instance, strings.Replace(xml, "</instanceID>", "</instanceID><deprecatedID>uuid:"+id.New()+"</deprecatedID>", 1)), "record_invalid"},
			"no answers":               {v.pack(instance, ""), "record_invalid"},
			"one receipt sent twice":   {twice, "accepted"},
			"not a record":             {v.pack("uuid:"+id.New(), "<x/>"), "held"},
			"a record of another form": {v.pack("uuid:"+id.New(), strings.Replace(xml, `id="visit"`, `id="other"`, 1)), "held"},
			"another instance inside":  {v.pack("uuid:"+id.New(), xml), "held"},
		} {
			if got := v.send(try.send); got != try.want {
				t.Errorf("%s: %q, not %q", what, got, try.want)
			}
		}
		pass := map[string]string{"Obhijatra-Pass": v.open.Pass}
		if _, _, p := v.do("POST", "records", "application/json", []byte(`{"instance":"x","more":1}`), pass); p.Code != "json_invalid" {
			t.Errorf("%+v", p)
		}
		if _, _, p := v.do("POST", "records", "text/plain", []byte(`{}`), pass); p.Code != "json_needed" {
			t.Errorf("%+v", p)
		}
		if _, _, p := v.do("POST", "records", "application/json", bytes.Repeat([]byte("x"), 10<<20), pass); p.Code != "too_large" {
			t.Errorf("%+v", p)
		}
		if _, _, p := v.do("POST", "records", "application/json", []byte("{}"), map[string]string{"Sec-Fetch-Site": "cross-site"}); p.Code != "cross_site" {
			t.Errorf("%+v", p)
		}

		first := v.pack(instance, xml)
		if got := v.send(first); got != "accepted" {
			t.Error(got)
		}
		// Answers that nobody has decided to delete are not deleted twice.
		rs := w.records()
		i := slices.IndexFunc(rs, func(r RecordOut) bool { return r.Instance == instance })
		w.purge(rs[i].ID)
		if got := v.send(first); got != "duplicate" {
			t.Error(got)
		}

		// A receipt holds for less time than the file is kept.
		old := v.fill("Asha", good)
		c.Add(21 * time.Hour)
		if _, p := v.sending(old); p.Code != "files_missing" || !slices.Equal(p.Files, []int{0}) {
			t.Errorf("%+v", p)
		}
		if _, err := s.CleanFiles(context.Background()); err != nil {
			t.Fatal(err)
		}
		if code := v.put(&good); code != "" {
			t.Fatal(code)
		}
		old.Files = []string{good.receipt}
		if got := v.send(old); got != "accepted" {
			t.Error(got)
		}
		c.Add(31 * 24 * time.Hour)
		if got := v.send(v.fill("Asha")); got != "pass_needed" {
			t.Error("a month later:", got)
		}
	})
}

func TestLinkWithASum(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newLinkWorld(t, s, c)
		l := w.make(func(st *links.LinkSettings) { st.Question = true })
		v := w.visitor(l.URL)
		v.mustOpen()
		if v.open.Pass != "" || v.open.Sum == nil {
			t.Fatalf("%+v", v.open)
		}
		type solution struct {
			Ticket string `json:"ticket"`
			Answer int64  `json:"answer"`
		}
		solve := func(q visitSum, off int64) (string, visitProblem) {
			b, err := json.Marshal(solution{q.Ticket, q.A + q.B + off})
			if err != nil {
				t.Fatal(err)
			}
			_, out, p := v.do("POST", "pass", "application/json", b, nil)
			var got struct{ Pass string }
			_ = json.Unmarshal(out, &got)
			return got.Pass, p
		}
		first := *v.open.Sum
		_, p := solve(first, 1)
		if p.Code != "sum_wrong" || p.Sum == nil || p.Sum.Ticket == first.Ticket {
			t.Fatalf("%+v", p)
		}
		if _, p := solve(first, 0); p.Code != "sum_wrong" {
			t.Error("a second try with the same sum")
		}
		pass, p2 := solve(*p.Sum, 0)
		if pass == "" {
			t.Fatalf("%+v", p2)
		}
		if again, _ := solve(*p.Sum, 0); again != "" {
			t.Error("a sum was solved twice")
		}
		v.mustOpen()
		late := *v.open.Sum
		c.Add(31 * time.Minute)
		if got, _ := solve(late, 0); got != "" {
			t.Error("a sum of half an hour ago")
		}
		v.open.Pass = pass
		for i := range 10 {
			if got := v.send(v.fill("Asha")); got != "accepted" {
				t.Fatal(i, got)
			}
		}
		last := v.fill("Asha")
		if got := v.send(last); got != "pass_needed" {
			t.Error(got)
		}

		// The office asks for a sum later: a pass that was given out without one is not enough.
		w.change(l, func(st *links.LinkSettings) { st.Question = false })
		v.mustOpen()
		w.change(l, func(st *links.LinkSettings) { st.Question = true })
		if got := v.send(v.fill("Asha")); got != "pass_needed" {
			t.Error(got)
		}
	})
}

func TestLinkToASecretForm(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newLinkWorld(t, s, c)
		// A form that writes to a shared list cannot be end-to-end encrypted.
		plain := regexp.MustCompile(`<entity .*</entity>|<bind nodeset="/data/meta/entity.*/>|<setvalue .*/>`)
		w.form = w.publish("Secret", plain.ReplaceAllString(strings.NewReplacer(` entities:saveto="owner"`, "", ` id="visit"`, ` id="secret"`).Replace(visitForm("1")), ""), FormFileIn{Name: "villages.csv", List: w.villages})
		v := w.visitor(w.make(nil).URL)
		v.mustOpen()
		before := v.fill("Before")
		key, err := crypto.NewSealer()
		if err != nil {
			t.Fatal(err)
		}
		w.office.ok("PUT", "/api/v1/forms/"+w.form+"/encryption", FormEncryptionIn{Mode: "e2ee", Recipients: []string{key.Recipient()}}, nil)
		v.mustOpen()
		if v.open.Seal.Mode != "e2ee" || !slices.Equal(v.open.Seal.Recipients, []string{key.Recipient()}) {
			t.Fatalf("%+v", v.open.Seal)
		}
		one := v.fill("Asha", v.sendFile("front.jpg", "a photograph"))
		if a, b := v.send(one), v.send(one); a != "accepted" || b != "duplicate" {
			t.Error(a, b)
		}
		if got := v.send(before); got != "held" {
			t.Error("sealed to the server:", got)
		}
		rs := w.records()
		i := slices.IndexFunc(rs, func(r RecordOut) bool { return r.Sealed })
		if len(rs) != 2 || i < 0 || rs[i].Files != 1 || rs[i].Quarantine != "" || rs[1-i].Quarantine != "not_encrypted" {
			t.Fatalf("%+v", rs)
		}
		if status, got := w.office.do("GET", "/api/v1/submissions/"+rs[i].ID+"/xml", nil); status != 200 || strings.Contains(string(got), "Asha") {
			t.Errorf("%d %s", status, got)
		}
		unreadable := v.fill("Asha")
		unreadable.Mode = "sealed"
		if got := v.send(unreadable); got != "record_invalid" {
			t.Error("the server cannot open it:", got)
		}

		// The office cannot take the encryption off again once there are records. It could before the first one.
		late := v.fill("Late")
		w.tx(func(t *store.Tx) error {
			return t.MustChange(`UPDATE forms SET encryption = `+t.Kind().JSONParam()+` WHERE id = ?`, `{"mode":"sealed"}`, w.form)
		})
		if got := v.send(late); got != "held" {
			t.Error(got)
		}
	})
}

func TestLinkLimits(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newLinkWorld(t, s, c)
		v := w.visitor(w.make(func(st *links.LinkSettings) { st.PerHour = 2 }).URL)
		crowd := w.visitor(w.make(func(st *links.LinkSettings) { st.PerHour, st.MaxRecords = 1000, 3 }).URL)
		w.api.TrustProxy = true
		v.from = "2001:db8:1:1::1"
		v.mustOpen()
		one, two, three := v.fill("One"), v.fill("Two"), v.fill("Three")
		if a, b, d := v.send(one), v.send(two), v.send(one); a != "accepted" || b != "accepted" || d != "duplicate" {
			t.Fatal(a, b, d)
		}
		v.from = "2001:db8:1:1::ffff" // the same connection
		b, err := json.Marshal(three)
		if err != nil {
			t.Fatal(err)
		}
		res, _, p := v.do("POST", "records", "application/json", b, map[string]string{"Obhijatra-Pass": three.Pass})
		if p.Code != "too_fast" || res.Header.Get("Retry-After") != "1800" && res.Header.Get("Retry-After") != "1801" {
			t.Errorf("%+v %v", p, res.Header)
		}
		v.from = "192.0.2.7"
		if got := v.send(three); got != "accepted" {
			t.Error("somebody else:", got)
		}
		v.from = "2001:db8:1:1::1"
		c.Add(31 * time.Minute)
		if got := v.send(v.fill("Four")); got != "accepted" {
			t.Error("half an hour later:", got)
		}

		// Many at once, for a link that takes only a few.
		crowd.from = "192.0.2.7"
		crowd.mustOpen()
		var wait sync.WaitGroup
		got := make([]string, 8)
		all := make([]answers, len(got))
		for i := range got {
			all[i] = crowd.fill("Someone")
		}
		for i := range got {
			wait.Go(func() { got[i] = crowd.send(all[i]) })
		}
		wait.Wait()
		slices.Sort(got)
		if want := []string{"accepted", "accepted", "accepted", "link_full", "link_full", "link_full", "link_full", "link_full"}; !slices.Equal(got, want) {
			t.Errorf("%q", got)
		}
	})
}

// A form may make the ID of a record from an answer, so two people can have the same. Nobody knows whether they are
// one, so both records stay and the office compares them. Whoever guesses an ID does not learn that it is here.
func TestTwoRecordsWithOneID(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newLinkWorld(t, s, c)
		v := w.visitor(w.make(nil).URL)
		v.mustOpen()
		const instance = "uuid:আশা রানী"
		of := func(village, file string, photos ...photo) answers {
			a := v.pack(instance, visitXML(instance, "আশা রানী", rowID(village), file, "1"), photos...)
			a.Record = id.New()
			return a
		}
		one, other := of("v1", ""), of("v2", "front.jpg", v.sendFile("front.jpg", "a photograph"))
		for i, want := range []string{"accepted", "accepted", "duplicate", "duplicate"} {
			if got := v.send([]answers{one, other}[i%2]); got != want {
				t.Errorf("%d: %q, not %q", i, got, want)
			}
		}
		rs := w.records()
		if len(rs) != 2 {
			t.Fatalf("%+v", rs)
		}
		slices.SortFunc(rs, func(a, b RecordOut) int { return strings.Compare(a.Quarantine, b.Quarantine) })
		if rs[0].Instance != instance || rs[1].Instance != instance || rs[0].Quarantine != "" || rs[1].Quarantine != "same_instance" || rs[1].Files != 1 {
			t.Errorf("%+v", rs)
		}

		// Somebody who comes after both were deleted has other answers once more.
		w.purge(rs[0].ID, rs[1].ID)
		third := of("v3", "")
		for i, want := range []string{"duplicate", "accepted", "duplicate"} {
			if got := v.send([]answers{one, third, third}[i]); got != want {
				t.Errorf("after the others were deleted, %d: %q, not %q", i, got, want)
			}
		}
		if rs := w.records(); len(rs) != 1 || rs[0].Quarantine != "" {
			t.Errorf("%+v", rs)
		}
	})
}
