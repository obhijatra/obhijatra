// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// Routes that use another method than GET but change nothing, so they need no entry in the audit log.
var changeNothing = []string{
	"POST /api/v1/invitation",
	"POST /api/v1/forgotten", // the entry comes after the answer, and only if there is such a person; see TestForgottenPassword
	"POST /api/v1/audit/check",
	"POST /api/v1/forms/{form}/submissions/query",
	"POST /api/v1/forms/{form}/submissions/points",
	"POST /api/v1/forms/{form}/submissions/summary",
	"POST /api/v1/forms/{form}/exports", // the download has the entry; see TestExportOverHTTP
}

// Routes that may find nothing to do: a row that is not deleted can be restored, an access can have ended
// before, an import can be a trial. Then no entry is needed, but only if really nothing in the database has changed.
var mayChangeNothing = []string{
	"POST /api/v1/lists/{list}/import",
	"PATCH /api/v1/lists/{list}/rows/{row}",
	"POST /api/v1/lists/{list}/rows/{row}/settle",
	"POST /api/v1/lists/{list}/rows/{row}/restore",
	"POST /api/v1/lists/{list}/assign",
	"POST /api/v1/forms/{form}/submissions/review",
	"POST /api/v1/forms/{form}/submissions/delete",
	"POST /api/v1/forms/{form}/submissions/restore",
	"POST /api/v1/forms/{form}/submissions/purge",
	"POST /api/v1/links/{link}/people",
	"POST /api/v1/links/{link}/status",
	"DELETE /api/v1/survey-apps/{app}",
}

// Every change by a person goes into the audit log. All tests in this package help to check that:
// audited watches each request that works, and TestMain finds routes that no test has called.
var worked = struct {
	sync.Mutex
	routes []routeInfo
	seen   map[string]bool
}{seen: map[string]bool{}}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func (w *world) audited(h http.Handler) http.Handler {
	worked.Lock()
	worked.routes = w.api.routes
	worked.Unlock()
	entries := func() (n int64) {
		err := w.s.DB.Read(context.Background(), func(t *store.Tx) error {
			return t.Row(`SELECT COUNT(*) FROM audit_log`, nil, &n)
		})
		if err != nil {
			w.t.Error(err)
		}
		return n
	}
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		// Neither is a change by a person.
		if r.Method == http.MethodGet || r.Method == http.MethodHead || strings.HasPrefix(r.URL.Path, "/public/") {
			h.ServeHTTP(rw, r)
			return
		}
		_, pattern := w.api.mux.Handler(r)
		trial := slices.Contains(mayChangeNothing, pattern)
		content := ""
		if trial {
			content = w.content()
		}
		before, out := entries(), &statusWriter{rw, http.StatusOK}
		h.ServeHTTP(out, r)
		if out.status >= 300 || slices.Contains(changeNothing, r.Pattern) {
			return
		}
		if entries() == before {
			if out.Header().Get("X-Obhijatra-Repeated") != "" {
				return // the first one has the entry
			}
			if !trial || w.content() != content {
				w.t.Errorf("%s worked and left nothing in the audit log", r.Pattern)
			}
			return
		}
		worked.Lock()
		worked.seen[r.Pattern] = true
		worked.Unlock()
	})
}

// content returns everything in the database, except when people were last seen and what they were told.
func (w *world) content() string {
	var tables []string
	var b strings.Builder
	column, tableNames := "quote(%s)", `SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name`
	columnNames := `SELECT name FROM pragma_table_info(?) ORDER BY name`
	if w.s.DB.Kind() == store.Postgres {
		column, tableNames = "COALESCE(CAST(%s AS text), '-')", `SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' ORDER BY table_name`
		columnNames = `SELECT column_name FROM information_schema.columns WHERE table_name = ? ORDER BY column_name`
	}
	err := w.s.DB.Read(context.Background(), func(t *store.Tx) error {
		read := func(into *[]string, query string, args ...any) error {
			return t.Rows(query, args, func(scan func(...any) error) error {
				var s string
				err := scan(&s)
				*into = append(*into, s)
				return err
			})
		}
		if err := read(&tables, tableNames); err != nil {
			return err
		}
		for _, table := range tables {
			if table == "sessions" || table == "attempts" || table == "api_keys" {
				continue
			}
			var columns, rows []string
			if err := read(&columns, columnNames, table); err != nil {
				return err
			}
			for i, c := range columns {
				columns[i] = fmt.Sprintf(column, c)
			}
			if err := read(&rows, `SELECT `+strings.Join(columns, ` || ' ' || `)+` FROM `+table+` ORDER BY 1`); err != nil {
				return err
			}
			b.WriteString(table + "\n" + strings.Join(rows, "\n") + "\n")
		}
		return nil
	})
	if err != nil || len(tables) == 0 {
		w.t.Error("cannot read the database", err)
	}
	return b.String()
}

func TestMain(m *testing.M) {
	code := m.Run()
	all := true // not a run of a few chosen tests
	for _, name := range []string{"test.run", "test.skip", "test.list"} {
		all = all && flag.Lookup(name).Value.String() == ""
	}
	if code == 0 && all {
		for _, r := range worked.routes {
			if !strings.HasPrefix(r.pattern, "GET ") && !slices.Contains(changeNothing, r.pattern) && !worked.seen[r.pattern] {
				fmt.Printf("%s: no test calls it with success, so nobody knows whether it writes to the audit log\n", r.pattern)
				code = 1
			}
		}
	}
	os.Exit(code)
}

// logged returns the newest entry of an action, or fails the test.
func (b *browser) logged(action string) AuditEntry {
	b.t.Helper()
	var page AuditPage
	b.ok("GET", "/api/v1/audit?action="+action, nil, &page)
	if len(page.Entries) == 0 {
		b.t.Fatalf("no %s in the audit log", action)
	}
	return page.Entries[0]
}

func TestWhatTheAuditLogSays(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")

		st := Settings{Settings: s.Settings()}
		st.Name, st.SecondStep, st.SessionHours, st.Policy.PINMin = "Test Trust", "everyone", 12, 8
		owner.ok("PUT", "/api/v1/settings", st, nil)
		// The owner has no second step, so the setting shuts them out: change it as the server.
		testkit.Settings(t, s, func(n *site.Settings) { n.SecondStep = "nobody" })
		var got struct {
			Changed []string `json:"changed"`
			From    map[string]any
			To      map[string]any
		}
		if err := json.Unmarshal(owner.logged("site.settings").Details, &got); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got.Changed, []string{"name", "policy.pin_min", "second_step"}) {
			t.Errorf("changed: %v", got.Changed)
		}
		if got.From["second_step"] != "nobody" || got.To["second_step"] != "everyone" || got.From["policy.pin_min"] != 6.0 || got.To["policy.pin_min"] != 8.0 {
			t.Errorf("from %v to %v", got.From, got.To)
		}

		starter := w.as("Star Ter", "project-creator", "")
		var p ProjectOut
		starter.ok("POST", "/api/v1/projects", ProjectNew{Name: "Water"}, &p)
		if e := owner.logged("role.given"); e.Project != p.ID || e.ActorName != "Star Ter" || !strings.Contains(string(e.Details), "project-manager") {
			t.Errorf("%+v", e)
		}

		// What someone with a stolen session would do.
		thief := w.signInAgain("rina.das@example.org")
		thief.fails("POST", "/api/v1/me/confirm", ConfirmIn{"guess"}, "password:password_wrong")
		if e := owner.logged("session.confirm_failed"); e.IP == "" || e.ActorName != "Rina Das" {
			t.Errorf("%+v", e)
		}
		thief.fails("POST", "/api/v1/me/password", PasswordIn{"guess", goodPassword}, "current:password_wrong")
		var ss []SessionOut
		thief.ok("GET", "/api/v1/me/sessions", nil, &ss)
		for _, x := range ss {
			if !x.Current {
				thief.ok("DELETE", "/api/v1/me/sessions/"+x.ID, nil, nil)
			}
		}
		owner = w.signInAgain("rina.das@example.org")
		if d := string(owner.logged("session.ended").Details); !strings.Contains(d, "one") {
			t.Error(d)
		}
		owner.ok("DELETE", "/api/v1/me/sessions/others", nil, nil)
		if d := string(owner.logged("session.ended").Details); !strings.Contains(d, "others") {
			t.Error(d)
		}
		thief.fails("GET", "/api/v1/me", nil, "sign_in")
		owner.ok("POST", "/api/v1/logout", nil, nil)
		owner = w.signInAgain("rina.das@example.org")
		owner.logged("session.logout")
	})
}

func TestTheAuditLogAsAFile(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		owner := w.as("Rina Das", authz.RoleOwner, "")
		var me Me
		owner.ok("GET", "/api/v1/me", nil, &me)
		var bridges, wells ProjectOut
		owner.ok("POST", "/api/v1/projects", ProjectNew{Name: `=HYPERLINK("http://example.org")`}, &bridges)
		owner.ok("POST", "/api/v1/projects", ProjectNew{Name: "কূপ"}, &wells)
		owner.ok("PUT", "/api/v1/projects/"+bridges.ID, ProjectIn{Name: bridges.Name, Status: "archived"}, nil)
		c.Add(time.Hour)

		// Who may read the page gets the file, and nobody else.
		auditor := w.as("Asha Sen", "auditor", "")
		for _, b := range []*browser{w.as("Mina Roy", "project-manager", bridges.ID), w.as("Karim Ali", "people-manager", "")} {
			b.fails("GET", "/api/v1/audit", nil, "not_allowed")
			b.fails("GET", "/api/v1/audit/export", nil, "not_allowed")
			b.fails("HEAD", "/api/v1/audit/export", nil, "not_allowed")
		}
		save := func(choice string) (lines []map[string]string) {
			t.Helper()
			res, body := auditor.get("/api/v1/audit/export"+choice, nil)
			if res.StatusCode != http.StatusOK || res.Header.Get("Content-Disposition") != "attachment; filename=audit-log.csv" {
				t.Fatalf("%d %v: %s", res.StatusCode, res.Header, body)
			}
			body, marked := strings.CutPrefix(body, "\ufeff")
			all, err := csv.NewReader(strings.NewReader(body)).ReadAll()
			if err != nil || !marked {
				t.Fatal("not a CSV file for spreadsheets", marked, err)
			}
			for _, cells := range all[1:] {
				line := map[string]string{}
				for i, name := range all[0] {
					line[name] = cells[i]
				}
				lines = append(lines, line)
			}
			return lines
		}

		// The file holds what the page shows under the same filters, and nothing in it is a formula.
		lines := save("?project=" + bridges.ID + "&action=project.updated")
		if len(lines) != 1 {
			t.Fatalf("%d entries: %v", len(lines), lines)
		}
		var page AuditPage
		auditor.ok("GET", "/api/v1/audit?project="+bridges.ID+"&action=project.updated", nil, &page)
		e := page.Entries[0]
		for name, want := range map[string]string{
			"entry": strconv.FormatInt(e.Seq, 10), "time": "2026-12-26T06:00:00.000Z", "actor_kind": "account", "actor_id": e.ActorID, "actor_name": "Rina Das",
			"action": "project.updated", "object_kind": "project", "object_id": bridges.ID, "object_name": "'" + bridges.Name,
			"project_id": bridges.ID, "project_name": "'" + bridges.Name, "details": `{"status":"archived"}`, "ip": "127.0.0.1",
		} {
			if lines[0][name] != want {
				t.Errorf("%s: %q, want %q", name, lines[0][name], want)
			}
		}
		// The log says who took what, also in the log of that project.
		e = auditor.logged("audit.exported")
		if e.ActorName != "Asha Sen" || e.Project != bridges.ID || e.IP == "" || string(e.Details) != `{"action":"project.updated"}` {
			t.Errorf("%+v %s", e, e.Details)
		}
		if lines := save("?project=" + wells.ID); len(lines) != 2 || lines[0]["action"] != "audit.exported" || lines[1]["object_name"] != "কূপ" {
			t.Errorf("%v", lines)
		}
		// The same for who did it and what it was about: only these entries, and all that the page shows.
		for choice, only := range map[string]struct{ column, is, details string }{
			"?actor=" + me.ID:     {"actor_id", me.ID, `{"actor":"` + me.ID + `"}`},
			"?object=" + wells.ID: {"object_id", wells.ID, `{"object":"` + wells.ID + `"}`},
		} {
			lines := save(choice)
			if e := auditor.logged("audit.exported"); string(e.Details) != only.details {
				t.Errorf("%s: the log says %s", choice, e.Details)
			}
			var page AuditPage
			auditor.ok("GET", "/api/v1/audit"+choice, nil, &page)
			if len(lines) == 0 || len(lines) != len(page.Entries) {
				t.Fatalf("%s: %d entries in the file, %d in the page", choice, len(lines), len(page.Entries))
			}
			for i, line := range lines {
				if line[only.column] != only.is || line["entry"] != strconv.FormatInt(page.Entries[i].Seq, 10) {
					t.Errorf("%s: %v", choice, line)
				}
			}
		}

		// Everything is in it, however much that is, and each hash is that of the chain.
		err := s.DB.Write(t.Context(), func(tx *store.Tx) error {
			for i := range 2100 {
				if err := audit.Append(tx, s.Clock.Ms(), authz.System, audit.Event{Action: "backup.made", Details: map[string]any{"n": i}}); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		lines = save("")
		for i, line := range lines {
			if line["entry"] != strconv.Itoa(len(lines)-i) {
				t.Fatalf("line %d is entry %s", i, line["entry"])
			}
		}
		if len(lines) < 2100 || lines[0]["action"] != "audit.exported" {
			t.Errorf("%d entries, the newest is %v", len(lines), lines[0])
		}
		w.tx(func(tx *store.Tx) error {
			var hash string
			err := tx.Row(`SELECT hash FROM audit_log WHERE seq = ?`, []any{7}, &hash)
			if got := lines[len(lines)-7]["hash"]; got != hash || got == "" {
				t.Errorf("hash %s, want %s", got, hash)
			}
			return err
		})

		// Asking whether there is a file takes nothing out, so there is nothing to note.
		auditor.ok("HEAD", "/api/v1/audit/export", nil, nil)
		if now := auditor.logged("audit.exported"); strconv.FormatInt(now.Seq, 10) != lines[0]["entry"] {
			t.Errorf("entry %d", now.Seq)
		}
	})
}

// signInAgain opens another browser for someone whose password is testkit.Password.
func (w *world) signInAgain(email string) *browser {
	w.t.Helper()
	return w.signIn(store.Account{Email: email})
}

// The rest of the changing routes, so that every one of them is seen to work.
func TestLookingAfterPeople(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		owner := w.as("Rina Das", authz.RoleOwner, "")
		var me Me
		owner.ok("PATCH", "/api/v1/me", MeIn{new("Rina Begum"), new("bn")}, &me)
		if me.Name != "Rina Begum" || me.Language != "bn" {
			t.Errorf("%+v", me)
		}
		owner.ok("PUT", "/api/v1/projects/"+p, ProjectIn{Name: "Water", Colour: "rose", Status: "archived"}, nil)

		karim, _ := testkit.Person(t, s, "Karim Ali", "", "")
		kb := w.signIn(karim)
		secondStep := func() {
			t.Helper()
			var start SecondStepStart
			kb.ok("POST", "/api/v1/me/second-step", nil, &start)
			var secret []byte
			w.tx(func(tx *store.Tx) error {
				a, err := tx.Account(karim.ID)
				if err != nil {
					return err
				}
				secret, err = s.Keys.DecryptSecret("accounts|totp_secret|"+a.ID, a.TOTPSecret)
				return err
			})
			kb.ok("POST", "/api/v1/me/second-step/confirm", CodeIn{crypto.TOTPNow(secret, c.Now())}, nil)
			kb.fails("POST", "/api/v1/me/second-step", nil, "conflict")
		}
		secondStep()
		kb.ok("DELETE", "/api/v1/me/second-step", nil, nil)
		secondStep()
		// With a link alone, someone who has a second step is not signed in.
		path := "/api/v1/people/" + karim.ID
		b := w.browser()
		b.fails("POST", "/api/v1/invitation/accept", AcceptIn{owner.link(path + "/link"), goodPassword}, "second_step_needed")
		b.fails("GET", "/api/v1/me", nil, "sign_in")
		b.fails("POST", "/api/v1/login", LoginIn{Email: karim.Email, Password: goodPassword}, "second_step_needed")
		owner.ok("DELETE", path+"/second-step", nil, nil)
		b.ok("POST", "/api/v1/login", LoginIn{Email: karim.Email, Password: goodPassword}, nil)

		var kid Person
		owner.ok("POST", path+"/roles", RoleIn{Role: "auditor"}, &kid)
		owner.ok("DELETE", path+"/roles/"+kid.Roles[0].ID, nil, nil)
	})
}

func TestConfirmBeforeADeviceCode(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		owner := w.as("Rina Das", authz.RoleOwner, "")
		manager := w.as("Mina Roy", "project-manager", p)
		kid, _ := testkit.Person(t, s, "Karim Ali", "collector", p)
		boss, _ := testkit.Person(t, s, "Sima Sen", "analyst", p)
		c.Add(11 * time.Minute)
		for _, person := range []string{kid.ID, boss.ID} {
			owner.fails("POST", "/api/v1/people/"+person+"/enrolment", EnrolIn{}, "confirm_password")
			manager.fails("POST", "/api/v1/projects/"+p+"/team/"+person+"/enrolment", EnrolIn{}, "confirm_password")
		}
		manager.ok("POST", "/api/v1/me/confirm", ConfirmIn{testkit.Password}, nil)
		for _, person := range []string{kid.ID, boss.ID} {
			manager.ok("POST", "/api/v1/projects/"+p+"/team/"+person+"/enrolment", EnrolIn{}, nil)
		}
	})
}

// Several administrators save at the same moment. What the log says a setting was must be what the
// entry before says it became.
func TestSettingsInTheAuditLogFollowEachOther(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		owner := newWorld(t, s, c).as("Rina Das", authz.RoleOwner, "")
		testkit.Settings(t, s, func(n *site.Settings) { n.SessionHours = 20 })
		var wg sync.WaitGroup
		for i := range 12 {
			wg.Go(func() {
				n := Settings{Settings: s.Settings()}
				n.SessionHours = 21 + i
				for owner.code("PUT", "/api/v1/settings", n) == "changed_meanwhile" {
					c.Add(time.Second) // keeps the speed limit out of the way
				}
			})
		}
		wg.Wait()
		var page AuditPage
		owner.ok("GET", "/api/v1/audit?action=site.settings", nil, &page)
		slices.Reverse(page.Entries)
		hours := 20
		for _, e := range page.Entries {
			var d struct{ From, To map[string]int }
			if err := json.Unmarshal(e.Details, &d); err != nil {
				t.Fatal(err)
			}
			if d.From["session_hours"] != hours {
				t.Errorf("from %d, but it was %d", d.From["session_hours"], hours)
			}
			hours = d.To["session_hours"]
		}
		if now := s.Settings().SessionHours; len(page.Entries) != 12 || now != hours {
			t.Errorf("%d entries; in use %d, last saved %d", len(page.Entries), now, hours)
		}
	})
}

func TestWhoMustAddASecondStep(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		p := testkit.Project(t, s, "Water")
		owner := w.as("Rina Das", authz.RoleOwner, "")
		var everywhere RoleOut
		owner.ok("POST", "/api/v1/roles", RoleSave{Scope: "site", Name: "All data", Can: []authz.Cap{authz.SubmissionExport}}, &everywhere)
		sima, _ := testkit.Person(t, s, "Sima Sen", "", "")
		w.holds(sima.ID, everywhere.ID, "", authz.AllRows, 0)
		people := map[string]*browser{
			"project manager": w.as("Mina Roy", "project-manager", p), "own role": w.signIn(sima),
			"collector": w.as("Karim Ali", "collector", p), "live host": w.as("Live Host", "live-host", p), "viewer": w.as("Asha Sen", "viewer", p),
		}
		for setting, must := range map[string][]string{"nobody": nil, "managers": {"project manager", "own role", "live host"}, "everyone": {"project manager", "own role", "collector", "live host", "viewer"}} {
			testkit.Settings(t, s, func(n *site.Settings) { n.SecondStep = setting })
			for name, b := range people {
				c.Add(time.Second)
				want := ""
				if slices.Contains(must, name) {
					want = "second_step_required"
				}
				b.fails("GET", "/api/v1/projects", nil, want)
				var me Me
				if b.ok("GET", "/api/v1/me", nil, &me); me.MustAddSecondStep != (want != "") {
					t.Errorf("%s, %s: the person is told %v", setting, name, me.MustAddSecondStep)
				}
			}
		}
	})
}

// More changing routes, so that every one of them is seen to work.
func TestDecisionsAboutRecords(t *testing.T) {
	eachRecords(t, func(w *records) {
		b := w.as("Mina Roy", "data-manager", w.project)
		b.ok("POST", w.of("/submissions/delete"), RecordIDsIn{IDs: []string{w.b}}, nil)
		b.ok("POST", w.of("/submissions/restore"), RecordIDsIn{IDs: []string{w.b}}, nil)
		b.ok("GET", recordAt(w.b, ""), nil, nil)

		held := datatest.Incoming(w.karim, w.form, w.version, w.schema, datatest.Record("uuid:held", "", `{"name":"Late"}`))
		held.Quarantine = "access_lost"
		out := datatest.Receive(w.t, w.svc, w.karim, held)
		b.ok("POST", recordAt(out.Submission, "/decision"), RecordDecisionIn{Accept: true, Note: "He told us."}, nil)
		b.fails("POST", recordAt(out.Submission, "/decision"), RecordDecisionIn{Accept: true}, "record_not_held")

		// Two devices corrected the same revision.
		_, editor := testkit.Person(w.t, w.s, "Abdul Khan", "data-manager", w.project)
		for _, name := range []string{"a2", "a3"} {
			w.clk.Add(time.Minute)
			out = datatest.Receive(w.t, w.svc, editor, datatest.Incoming(editor, w.form, w.version, w.schema, datatest.Record("uuid:"+name, "uuid:a", `{"name":"`+name+`"}`)))
		}
		if out.Reason != data.ReasonConflict {
			w.t.Fatalf("%+v", out)
		}
		b.ok("POST", recordAt(w.a, "/settle"), RecordSettleIn{Revision: 2, Newest: 3}, nil)
		b.fails("POST", recordAt(w.a, "/settle"), RecordSettleIn{Revision: 2, Newest: 3}, "record_no_conflict")
	})
}

func TestDisconnectingADevice(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newWorld(t, s, c)
	owner := w.as("Rina Das", authz.RoleOwner, "")
	karim, _ := testkit.Person(t, s, "Karim Ali", "collector", testkit.Project(t, s, "Water"))
	owner.ok("DELETE", "/api/v1/devices/"+w.addDevice(karim.ID, "Phone"), nil, nil)
}
