// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/backup"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/live"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// example is a request that works.
type example struct {
	path string
	in   any // sent as JSON
	body []byte
	kind string // the type of body, if that is not JSON
	// code is what the answer says although nothing is in the way, for a route that is hard to
	// satisfy. It must come from inside the transaction that saves.
	code string
	// attempt is the name that a page gives to what it wants done; most send none.
	attempt string
}

func (e example) sent(t *testing.T) (kind string, body []byte) {
	t.Helper()
	if e.in == nil {
		return e.kind, e.body
	}
	b, err := json.Marshal(e.in)
	if err != nil {
		t.Fatal(err)
	}
	return "application/json", b
}

// try sends an example and returns the code of the answer, "" for one that worked.
func (b *browser) try(method string, e example) string {
	b.t.Helper()
	kind, body := e.sent(b.t)
	if method == http.MethodPut {
		body = b.opened(e.path, body)
	}
	r, err := http.NewRequestWithContext(context.Background(), method, b.base+e.path, bytes.NewReader(body))
	if err != nil {
		b.t.Fatal(err)
	}
	b.introduce(r)
	r.Header.Set("Content-Type", kind)
	res, err := b.c.Do(r)
	if err != nil {
		b.t.Error(err)
		return "no answer"
	}
	defer func() { _ = res.Body.Close() }()
	out, err := io.ReadAll(res.Body)
	if err != nil {
		b.t.Error(err)
	}
	return codeOf(res.StatusCode, out)
}

func codeOf(status int, body []byte) string {
	if status < 400 {
		return ""
	}
	var p Problem
	_ = json.Unmarshal(body, &p)
	for f, c := range p.Fields {
		return f + ":" + c
	}
	return p.Code
}

// everything is a server with something in it for every route.
type everything struct {
	*records
	// examples has a request that works for every route that changes something. None depends on
	// another, but some change what others are about, so signing out comes last.
	examples map[string]example
}

// newEverything makes the examples for somebody with all rights on the site.
func newEverything(t *testing.T, s *site.Site, c *testkit.Clock, me store.Account) *everything {
	t.Helper()
	w := &everything{newRecords(t, s, c), map[string]example{}}
	p := "/api/v1/projects/" + w.project
	add := func(route string, e example) { w.examples[route] = e }

	add("PATCH /api/v1/me", example{path: "/api/v1/me", in: MeIn{Name: new("Someone Else")}})
	add("POST /api/v1/me/confirm", example{path: "/api/v1/me/confirm", in: ConfirmIn{testkit.Password}})
	add("POST /api/v1/me/password", example{path: "/api/v1/me/password", in: PasswordIn{testkit.Password, goodPassword}})
	add("POST /api/v1/me/second-step", example{path: "/api/v1/me/second-step"})
	add("POST /api/v1/me/second-step/confirm", example{path: "/api/v1/me/second-step/confirm", in: CodeIn{"123456"}, code: "second_step_wrong"})
	add("DELETE /api/v1/me/second-step", example{path: "/api/v1/me/second-step"})
	add("DELETE /api/v1/me/sessions/{session}", example{path: "/api/v1/me/sessions/others"})
	add("POST /api/v1/me/enrolment", example{path: "/api/v1/me/enrolment", in: EnrolIn{}})
	add("DELETE /api/v1/me/devices/{device}", example{path: "/api/v1/me/devices/" + w.addDevice(me.ID, "Mine")})
	add("POST /api/v1/keys", example{path: "/api/v1/keys", in: KeyNew{Name: "Dashboard", Capabilities: []authz.Cap{authz.SubmissionRead}, ExpiresAt: c.Now().AddDate(0, 1, 0).UnixMilli()}})
	add("DELETE /api/v1/keys/{key}", example{path: "/api/v1/keys/" + w.addKey(me.ID)})
	add("POST /api/v1/logout", example{path: "/api/v1/logout"})

	karim := w.karim.Account
	one := "/api/v1/people/" + karim
	add("POST /api/v1/people", example{path: "/api/v1/people", in: PersonNew{Name: "Ghost"}})
	add("PUT /api/v1/people/{person}", example{path: one, in: PersonIn{Name: "Karim", Email: "karim.ali@example.org", Status: "active"}})
	add("POST /api/v1/people/{person}/link", example{path: one + "/link", in: LinkIn{}})
	// E-mail is not set up here; mail_test.go has those that work.
	add("POST /api/v1/people/{person}/link/mail", example{path: one + "/link/mail", in: TokenIn{"x"}, code: "mail_off"})
	add("DELETE /api/v1/people/{person}/second-step", example{path: one + "/second-step"})
	add("POST /api/v1/people/{person}/roles", example{path: one + "/roles", in: RoleIn{Role: "people-manager"}})
	add("DELETE /api/v1/people/{person}/roles/{grant}", example{path: one + "/roles/" + w.holds(karim, "auditor", "", authz.AllRows, 0)})
	add("POST /api/v1/people/{person}/enrolment", example{path: one + "/enrolment", in: EnrolIn{}})
	team := p + "/team/" + w.rina.Account
	add("POST /api/v1/projects/{project}/team", example{path: p + "/team", in: PersonNew{Name: "Ghost", Roles: []RoleIn{{Role: "viewer"}}}})
	add("POST /api/v1/projects/{project}/team/{person}/roles", example{path: team + "/roles", in: RoleIn{Role: "analyst"}})
	add("DELETE /api/v1/projects/{project}/team/{person}/roles/{grant}", example{path: team + "/roles/" + w.holds(w.rina.Account, "viewer", w.project, authz.AllRows, 0)})
	add("POST /api/v1/projects/{project}/team/{person}/link", example{path: team + "/link", in: LinkIn{}})
	add("POST /api/v1/projects/{project}/team/{person}/link/mail", example{path: team + "/link/mail", in: TokenIn{"x"}, code: "mail_off"})
	add("POST /api/v1/projects/{project}/team/{person}/enrolment", example{path: team + "/enrolment", in: EnrolIn{}})

	add("DELETE /api/v1/devices/{device}", example{path: "/api/v1/devices/" + w.addDevice(karim, "A")})
	add("POST /api/v1/devices/{device}/commands", example{path: "/api/v1/devices/" + w.addDevice(karim, "B") + "/commands", in: CommandIn{Type: "lock"}})
	add("DELETE /api/v1/projects/{project}/devices/{device}", example{path: p + "/devices/" + w.addDevice(karim, "C")})
	add("POST /api/v1/projects/{project}/devices/{device}/commands", example{path: p + "/devices/" + w.addDevice(karim, "D") + "/commands", in: CommandIn{Type: "lock"}})

	testkit.Settings(t, s, func(n *site.Settings) { n.Outside.SurveyApps = true })
	add("POST /api/v1/projects/{project}/survey-apps", example{path: p + "/survey-apps", in: SurveyAppNew{Person: karim, Name: "Red phone"}})
	app := store.SurveyApp{ID: id.New(), Project: w.project, Account: karim, Name: "Blue phone", Username: "karim-2222", Secret: []byte("x"), CreatedAt: 1}
	w.tx(func(t *store.Tx) error { return t.CreateSurveyApp(app) })
	add("DELETE /api/v1/survey-apps/{app}", example{path: "/api/v1/survey-apps/" + app.ID})

	role := func(name string) string {
		x := store.Role{ID: id.New(), Scope: "project", Name: name, Caps: []authz.Cap{authz.ProjectRead, authz.FormRead}, CreatedAt: 1}
		w.tx(func(t *store.Tx) error { return t.PutRole(x) })
		return "/api/v1/roles/" + x.ID
	}
	add("POST /api/v1/roles", example{path: "/api/v1/roles", in: RoleSave{Scope: "project", Name: "Third", Can: []authz.Cap{authz.FormRead}}})
	add("PUT /api/v1/roles/{role}", example{path: role("First"), in: RoleSave{Scope: "project", Name: "First of all", Can: []authz.Cap{authz.FormRead}}})
	add("DELETE /api/v1/roles/{role}", example{path: role("Second")})
	add("POST /api/v1/projects", example{path: "/api/v1/projects", in: ProjectNew{Name: "Schools"}})
	add("PUT /api/v1/projects/{project}", example{path: p, in: ProjectIn{Name: "Fire", Status: "active"}})
	settings := Settings{Settings: s.Settings()}
	settings.Name = "Ghost Trust"
	add("PUT /api/v1/settings", example{path: "/api/v1/settings", in: settings})
	add("PUT /api/v1/settings/mail", example{path: "/api/v1/settings/mail", in: MailIn{Host: "127.0.0.1", Port: 1, Encryption: "none", From: "server@example.org"}})
	add("DELETE /api/v1/settings/mail", example{path: "/api/v1/settings/mail"})
	add("POST /api/v1/settings/mail/trial", example{path: "/api/v1/settings/mail/trial", code: "mail_off"})
	add("GET /api/v1/audit/export", example{path: "/api/v1/audit/export"}) // is noted before it is sent
	add("POST /api/v1/projects/{project}/messages", example{path: p + "/messages", in: MessageNew{To: "everyone", Body: "Come at ten."}})
	note := store.Message{ID: id.New(), Project: w.project, Audience: "everyone", Body: "Old news", CreatedBy: me.ID, CreatedAt: 1}
	w.tx(func(t *store.Tx) error { return t.CreateMessage(note, nil) })
	add("DELETE /api/v1/projects/{project}/messages/{message}", example{path: p + "/messages/" + note.ID})

	w.formExamples(me, p)
	w.linkExamples(me)
	w.listExamples(p)
	w.recordExamples()
	w.liveExamples(me, p)
	w.backupExamples()
	w.hookExamples(p)
	return w
}

func (w *everything) hookExamples(p string) {
	const one = "POST /api/v1/hooks/{hook}"
	in := HookNew{Name: "Office", URL: "https://8.8.8.8/in", Events: []string{"record.received"}, Answers: "all"}
	w.examples["POST /api/v1/projects/{project}/hooks"] = example{path: p + "/hooks", in: in}
	w.examples["PUT /api/v1/hooks/{hook}"] = example{path: hookAt(w.addHook(w.project)), in: HookIn{HookNew: in}}
	w.examples["DELETE /api/v1/hooks/{hook}"] = example{path: hookAt(w.addHook(w.project))}
	for _, what := range []string{"/pause", "/secret", "/test"} {
		w.examples[one+what] = example{path: hookAt(w.addHook(w.project)) + what}
	}
	paused := w.addHook(w.project)
	paused.Status = store.HookPaused
	w.tx(func(t *store.Tx) error { return t.SetHookState(paused) })
	w.examples[one+"/resume"] = example{path: hookAt(paused) + "/resume"}
	sent := w.addHook(w.project)
	w.examples[one+"/messages/{message}/again"] = example{path: hookAt(sent) + "/messages/" + w.addHookMessage(sent, store.MessageDone, "") + "/again"}
	failed := w.addHook(w.project)
	w.addHookMessage(failed, store.MessageFailed, "")
	w.examples[one+"/messages/again"] = example{path: hookAt(failed) + "/messages/again"}
}

func (w *everything) backupExamples() {
	const at = "/api/v1/backups"
	lock, _, err := backup.NewLock(1)
	if err != nil {
		w.t.Fatal(err)
	}
	w.tx(func(t *store.Tx) error { return backup.SaveLock(t, lock, 1, backup.Asked{By: authz.System}, w.s.ID) })
	// Nobody makes the backups that are asked for here.
	w.examples["POST /api/v1/backups"] = example{path: at}
	w.examples["POST /api/v1/backups/code"] = example{path: at + "/code"}
	w.examples["POST /api/v1/backups/code/kept"] = example{path: at + "/code/kept", in: BackupCodeKept{lock.Since}, code: "backup_code_gone"}
	w.examples["POST /api/v1/backups/key"] = example{path: at + "/key", in: BackupKeyIn{lock.Recipient}}
	w.examples["PUT /api/v1/backups/settings"] = example{path: at + "/settings", in: BackupSettingsIn{Settings: backup.Settings{Every: "week", At: "03:00", Keep: 4}}}
	folder := w.s.Config.BackupFolder()
	file := func(name string) string {
		if err := errors.Join(os.MkdirAll(folder, 0o700), os.WriteFile(filepath.Join(folder, name), []byte("x"), 0o600)); err != nil {
			w.t.Fatal(err)
		}
		return at + "/" + name
	}
	w.examples["DELETE /api/v1/backups/{name}"] = example{path: file("obhijatra-2026-12-01-0200.zip")}
	w.examples["GET /api/v1/backups/{name}"] = example{path: file("obhijatra-2026-12-02-0200.zip")} // is noted before it is sent
}

func (w *everything) formExamples(me store.Account, p string) {
	b := w.signIn(me)
	made := func(name string) (path string, base int64) {
		var f FormOut
		text := strings.Replace(small("1", "string"), "a/b", name, 1)
		b.ok("POST", p+"/forms", FormNew{Name: name, Draft: FormDraftIn{XForm: b.formFile(w.project, text)}}, &f)
		return "/api/v1/forms/" + f.ID, f.Draft.SavedAt
	}
	fresh := func(name, version string) string {
		return b.formFile(w.project, strings.Replace(small(version, "string"), "a/b", name, 1))
	}
	open := "/api/v1/forms/" + w.form.ID
	w.examples["POST /api/v1/projects/{project}/uploads"] = example{path: p + "/uploads", kind: "application/octet-stream", body: []byte("a picture")}
	w.examples["POST /api/v1/projects/{project}/forms"] = example{path: p + "/forms", in: FormNew{Name: "New", Draft: FormDraftIn{XForm: fresh("new", "1")}}}
	at, base := made("first")
	w.examples["PUT /api/v1/forms/{form}/draft"] = example{path: at + "/draft", in: FormDraftIn{Base: base, XForm: fresh("first", "2")}}
	at, base = made("second")
	b.ok("POST", at+"/publish", PublishIn{Base: base, AcceptWarnings: true}, nil)
	b.ok("PUT", at+"/draft", FormDraftIn{XForm: fresh("second", "2")}, nil)
	w.examples["DELETE /api/v1/forms/{form}/draft"] = example{path: at + "/draft"}
	at, base = made("third")
	w.examples["POST /api/v1/forms/{form}/publish"] = example{path: at + "/publish", in: PublishIn{Base: base, AcceptWarnings: true}}
	at, _ = made("fourth")
	w.examples["PUT /api/v1/forms/{form}/encryption"] = example{path: at + "/encryption", in: FormEncryptionIn{Mode: "sealed"}}
	at, _ = made("fifth")
	w.examples["DELETE /api/v1/forms/{form}"] = example{path: at}
	w.examples["PUT /api/v1/forms/{form}"] = example{path: open, in: FormIn{Name: "Homes", Status: "open", Access: "project"}}
	w.examples["PUT /api/v1/forms/{form}/people"] = example{path: open + "/people", in: FormPeopleIn{Access: "listed", People: []string{w.karim.Account}}}
}

func (w *everything) linkExamples(me store.Account) {
	b := w.signIn(me)
	l := store.List{ID: id.New(), Project: w.project, Name: "guests", Title: "Guests", Properties: []string{}, Settings: json.RawMessage(`{}`), CreatedAt: 1}
	w.tx(func(t *store.Tx) error {
		return errors.Join(t.CreateList(l), t.SaveEntities(l, []store.EntityWrite{{
			Row:  store.Entity{ID: id.New(), Label: "Rina", Version: 1, Data: map[string]string{}, CreatedAt: 1, UpdatedAt: 1},
			Step: store.EntityVersion{Action: "create", Source: "person", At: 1},
		}}))
	})
	links := "/api/v1/forms/" + w.form.ID + "/links"
	made := func(mode string) PublicLinkOut {
		st := linkSettings(mode)
		if mode == "person" {
			st.List = l.ID
		}
		var out PublicLinkOut
		b.ok("POST", links, PublicLinkNew{Name: "A link", Settings: st}, &out)
		return out
	}
	person := func() (at string) {
		one := made("person")
		at = "/api/v1/links/" + one.ID + "/people"
		var ps PublicLinkPeople
		b.ok("POST", at, nil, nil)
		b.ok("GET", at, nil, &ps)
		w.tx(func(t *store.Tx) error { return t.AnswerLinkPerson(ps.People[0].ID, id.New(), 1) })
		return at + "/" + ps.People[0].ID
	}
	w.examples["POST /api/v1/forms/{form}/links"] = example{path: links, in: PublicLinkNew{Name: "Another", Settings: linkSettings("open")}}
	w.examples["PUT /api/v1/links/{link}"] = example{path: "/api/v1/links/" + made("open").ID, in: PublicLinkIn{Name: "Other name", Settings: linkSettings("open")}}
	w.examples["POST /api/v1/links/{link}/status"] = example{path: "/api/v1/links/" + made("open").ID + "/status", in: PublicLinkStatusIn{"paused"}}
	w.examples["POST /api/v1/links/{link}/people"] = example{path: "/api/v1/links/" + made("person").ID + "/people"}
	w.examples["POST /api/v1/links/{link}/people/{person}/again"] = example{path: person() + "/again"}
	w.examples["POST /api/v1/links/{link}/people/{person}/renew"] = example{path: person() + "/renew"}
}

func (w *everything) listExamples(p string) {
	list := func() (path string, l store.List) {
		l = store.List{ID: id.New(), Project: w.project, Name: "l" + id.New(), Title: "L", Properties: []string{"village", "size"}, Settings: json.RawMessage(`{}`), CreatedAt: 1}
		w.tx(func(t *store.Tx) error { return t.CreateList(l) })
		return "/api/v1/lists/" + l.ID, l
	}
	at, l := list()
	row := func(e store.Entity) string {
		e.ID, e.Label, e.Version, e.Data, e.CreatedAt, e.UpdatedAt = id.New(), "A row", 1, map[string]string{"village": "Hat"}, 1, 1
		w.tx(func(t *store.Tx) error {
			return t.SaveEntities(l, []store.EntityWrite{{Row: e, Step: store.EntityVersion{Action: "create", Source: "person", At: 1}}})
		})
		return e.ID
	}
	held := func() string {
		h := store.EntityChange{ID: id.New(), List: l.ID, Row: id.New(), State: store.ChangeWaiting, Reason: "create", Update: true, Base: 1, Label: "Held", Data: map[string]string{}, HeldAt: 1}
		w.tx(func(t *store.Tx) error { return t.AddEntityChange(h) })
		return h.ID
	}
	label, any := "Another name", row(store.Entity{})
	w.examples["POST /api/v1/projects/{project}/lists"] = example{path: p + "/lists", in: ListNew{Name: "schools"}}
	w.examples["PUT /api/v1/lists/{list}"] = example{path: at, in: ListIn{Title: "Homes", Settings: store.ListSettings{Access: "all", Conflicts: "newest"}}}
	w.examples["POST /api/v1/lists/{list}/properties"] = example{path: at + "/properties", in: ListPropertiesIn{[]string{"phone"}}}
	w.examples["DELETE /api/v1/lists/{list}/properties/{property}"] = example{path: at + "/properties/size"}
	w.examples["POST /api/v1/lists/{list}/rows"] = example{path: at + "/rows", in: ListRowNew{Label: "New", Data: map[string]string{"village": "Hat"}}}
	w.examples["PATCH /api/v1/lists/{list}/rows/{row}"] = example{path: at + "/rows/" + row(store.Entity{}), in: ListRowIn{Version: 1, Label: &label}}
	w.examples["POST /api/v1/lists/{list}/rows/{row}/settle"] = example{path: at + "/rows/" + row(store.Entity{Conflict: true}) + "/settle", in: ListRowIn{Version: 1, Label: &label}}
	w.examples["DELETE /api/v1/lists/{list}/rows/{row}"] = example{path: at + "/rows/" + row(store.Entity{})}
	w.examples["POST /api/v1/lists/{list}/rows/{row}/restore"] = example{path: at + "/rows/" + row(store.Entity{DeletedAt: 1}) + "/restore"}
	w.examples["POST /api/v1/lists/{list}/assign"] = example{path: at + "/assign", in: ListAssignIn{Rows: []string{any}, Owner: w.karim.Account}}
	w.examples["POST /api/v1/lists/{list}/import"] = example{path: at + "/import?format=csv", kind: "text/csv", body: []byte("label,village\nFrom a file,Hat\n")}
	w.examples["POST /api/v1/lists/{list}/held/{held}/apply"] = example{path: at + "/held/" + held() + "/apply", in: ListHeldIn{}}
	w.examples["DELETE /api/v1/lists/{list}/held/{held}"] = example{path: at + "/held/" + held()}
	// What was given out is noted before it is sent, so this one saves something too.
	w.examples["GET /api/v1/lists/{list}/export"] = example{path: at + "/export?format=csv"}
	other, _ := list()
	w.examples["DELETE /api/v1/lists/{list}"] = example{path: other}
}

func (w *everything) recordExamples() {
	send := func(name, replaces, hold string) string {
		in := datatest.Incoming(w.karim, w.form, w.version, w.schema, datatest.Record("uuid:"+name, replaces, `{"district":"Rangpur"}`))
		in.Quarantine = hold
		return datatest.Receive(w.t, w.svc, w.karim, in).Submission
	}
	bin := func(name string) string {
		s := send(name, "", "")
		w.tx(func(t *store.Tx) error { return t.SetDeleted(s, 1, 1) })
		return s
	}
	many := func(what, record string) { // review, delete, restore, purge
		in := map[string]any{"ids": []string{record}}
		if what == "review" {
			in["state"] = "approved"
		}
		w.examples["POST /api/v1/forms/{form}/submissions/"+what] = example{path: w.of("/submissions/" + what), in: in}
	}
	many("review", send("m1", "", ""))
	many("delete", send("m2", "", ""))
	many("restore", bin("m3"))
	many("purge", bin("m4"))
	twice := send("t1", "", "")
	send("t2", "uuid:t1", "")
	send("t3", "uuid:t1", "")
	one := func(what, record string, in any) {
		w.examples["POST /api/v1/submissions/{submission}/"+what] = example{path: recordAt(record, "/"+what), in: in}
	}
	one("review", w.a, RecordReviewIn{Revision: 1, State: "has_issues", Note: "Age?"})
	one("comments", w.a, RecordCommentIn{Note: "Called her."})
	one("settle", twice, RecordSettleIn{Revision: 2, Newest: 3})
	one("decision", send("q", "", "no_access"), RecordDecisionIn{Accept: true})

	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	_ = m.WriteField("about", `{"reason":"Wrong age"}`)
	_ = m.WriteField("xml", string(datatest.XML(datatest.Record("uuid:b2", "uuid:b", `{"district":"Dhaka"}`))))
	file, _ := m.CreateFormFile("file", "x.png")
	_, _ = file.Write([]byte("a new picture"))
	_ = m.Close()
	w.examples["POST /api/v1/submissions/{submission}/revisions"] = example{path: recordAt(w.b, "/revisions"), kind: m.FormDataContentType(), body: body.Bytes()}
}

// liveExamples uses another session for each route: the changes to one session wait for each other before
// they wait for the database.
func (w *everything) liveExamples(me store.Account, p string) {
	b := w.signIn(me)
	session := func() string {
		var made LiveDetail
		b.ok("POST", p+"/live", live.Settings{Name: "Training"}, &made)
		return "/api/v1/live/" + made.Session.ID
	}
	rating := live.Draft{Kind: live.Rating, Title: "How was it?"}
	poll := func(d live.Draft) (at, interaction string) {
		var made LiveMade
		at = session()
		b.ok("POST", at+"/interactions", d, &made)
		return at, made.ID
	}
	asked := func() (at, item string) {
		at, questions := poll(live.Draft{Kind: live.Questions, Title: "Questions"})
		m := store.LiveItem{ID: id.New(), Interaction: questions, Text: "When?", State: "shown", At: 1, ShownAt: 1}
		w.tx(func(t *store.Tx) error {
			_, err := t.CreateLiveItem(m)
			return err
		})
		return at, m.ID
	}
	const one = "/api/v1/live/{session}"
	add := func(method, route, path string, in any) {
		w.examples[method+" "+one+route] = example{path: path, in: in}
	}
	w.examples["POST /api/v1/projects/{project}/live"] = example{path: p + "/live", in: live.Settings{Name: "Another"}}
	w.examples["POST "+one+"/pictures"] = example{path: session() + "/pictures", kind: "image/gif", body: []byte("GIF89a and so on")}
	add("PUT", "", session(), LiveIn{Settings: live.Settings{Name: "First of all"}})
	add("DELETE", "", session(), nil)
	add("POST", "/copy", session()+"/copy", LiveCopyIn{})
	add("POST", "/interactions", session()+"/interactions", rating)
	at, i := poll(rating)
	var state live.State
	b.ok("GET", at+"/state", nil, &state)
	add("PUT", "/interactions/{interaction}", at+"/interactions/"+i, LiveInteractionIn{Draft: rating, Revision: state.Interactions[0].Revision})
	at, i = poll(rating)
	add("DELETE", "/interactions/{interaction}", at+"/interactions/"+i, nil)
	at, i = poll(rating)
	add("POST", "/interactions/{interaction}/clear", at+"/interactions/"+i+"/clear", nil)
	add("PUT", "/order", session()+"/order", LiveOrderIn{IDs: []string{}})
	add("POST", "/control", session()+"/control", live.Control{Do: "open"})
	at, i = poll(live.Draft{Kind: live.Words, Title: "In one word?"})
	add("POST", "/words", at+"/words", LiveWordIn{Interaction: i, Word: "money", Out: true})
	at, i = asked()
	add("POST", "/items", at+"/items", live.ItemsDo{IDs: []string{i}, Do: "star"})
	at, i = asked()
	add("POST", "/items/{item}/reply", at+"/items/"+i+"/reply", LiveReplyIn{Text: "At noon."})
	add("POST", "/screen", session()+"/screen", nil)
	add("POST", "/shares", session()+"/shares", live.NewShare{Days: 7})
	at = session()
	var made LiveShareMade
	b.ok("POST", at+"/shares", live.NewShare{Days: 7}, &made)
	add("DELETE", "/shares/{share}", at+"/shares/"+made.Share.ID, nil)
}

// inOrder returns the routes of the examples, signing out last.
func (w *everything) inOrder() []string {
	out := []string{}
	for route := range w.examples {
		if route != "POST /api/v1/logout" {
			out = append(out, route)
		}
	}
	slices.Sort(out)
	return append(out, "POST /api/v1/logout")
}

// access returns who may use a route.
func (w *world) access(pattern string) Access {
	w.t.Helper()
	i := slices.IndexFunc(w.api.routes, func(r routeInfo) bool { return r.pattern == pattern })
	if i < 0 {
		w.t.Fatalf("%s: there is no such route", pattern)
	}
	return w.api.routes[i].access
}

// TestEveryChangingRouteHasAnExample is why a new route cannot escape the tests that use the examples.
func TestEveryChangingRouteHasAnExample(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		rina, _ := testkit.Person(t, s, "Rina Roy", authz.RoleOwner, "")
		w := newEverything(t, s, c, rina)
		for _, r := range w.api.routes {
			_, has := w.examples[r.pattern]
			asks := strings.HasPrefix(r.pattern, "GET ") || slices.Contains(changeNothing, r.pattern)
			if !r.access.public && !asks && !has {
				t.Errorf("%s has no example; without one nothing checks what happens when somebody loses their rights while it runs", r.pattern)
			}
		}
		b := w.signIn(rina)
		for _, route := range w.inOrder() {
			c.Add(1e9) // keeps the speed limit out of the way
			method, _, _ := strings.Cut(route, " ")
			if got := b.try(method, w.examples[route]); got != w.examples[route].code {
				t.Errorf("%s: %q", route, got)
			}
			if route == "POST /api/v1/me/password" {
				w.tx(func(t *store.Tx) error { return t.SetPassword(rina.ID, rina.PasswordHash) })
			}
		}
	})
}
