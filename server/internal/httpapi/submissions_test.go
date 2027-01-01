// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/live"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

type noLists struct{}

func (noLists) Apply(*store.Tx, string, []xform.EntityChange, entities.Source) ([]string, error) {
	return nil, nil
}

func (noLists) Accept(*store.Tx, string, []int64) ([]string, error) { return nil, nil }
func (noLists) Refuse(*store.Tx, string) error                      { return nil }
func (noLists) Settle(*store.Tx, string, int64, []int64) error      { return nil }
func (noLists) Reviewed(*store.Tx, string, string, authz.Principal) ([]string, error) {
	return nil, nil
}
func (noLists) Purge(*store.Tx, string) error                                  { return nil }
func (noLists) Moved(*store.Tx, string, int64, string, int64) error            { return nil }
func (noLists) AcceptLate(*store.Tx, string, []int64, int64) ([]string, error) { return nil, nil }

// records is a server with a form and two records: "a" from Rangpur by Karim, "b" from Dhaka by
// Rina. The "XML" is JSON; see datatest.ReadJSON.
type records struct {
	*world
	svc     data.Service
	project string
	form    store.Form
	version store.FormVersion
	schema  *xform.Schema
	karim   authz.Principal
	rina    authz.Principal
	a, b    string
}

func newRecords(t *testing.T, s *site.Site, c *testkit.Clock) *records {
	t.Helper()
	svc := data.New(s)
	svc.Read, svc.Lists = datatest.ReadJSON, noLists{}
	w := &records{world: worldOf(t, s, c, newAPI(s, svc, live.New(s))), svc: svc, schema: datatest.Household(), project: testkit.Project(t, s, "Water")}
	w.form = datatest.Form(t, s, w.project, "household", "")
	w.version = datatest.Version(t, s, w.form, w.schema)
	_, w.karim = testkit.Person(t, s, "Karim Ali", "collector", w.project)
	_, w.rina = testkit.Person(t, s, "Rina Das", "collector", w.project)
	w.a = w.send(w.karim, "a", `{"name":"তুলি","district":"Rangpur","visit":{"age":41,"water":"yes"},"photo":"দরজা.jpg","place":{"lat":25.7,"lon":89.2},"member":[{"name":"Tuli"}]}`,
		datatest.File(t, s, "দরজা.jpg", "image/jpeg", "0123456789"), datatest.File(t, s, "page.html", "text/html", "<script>"))
	w.b = w.send(w.rina, "b", `{"name":"Babu","district":"Dhaka","visit":{"age":7,"water":"no"},"place":{"lat":23.8,"lon":90.4}}`)
	return w
}

func (w *records) send(who authz.Principal, name, answers string, files ...data.File) string {
	w.t.Helper()
	w.clk.Add(time.Minute)
	out := datatest.Receive(w.t, w.svc, who, datatest.Incoming(who, w.form, w.version, w.schema, datatest.Record("uuid:"+name, "", answers), files...))
	if out.Status != "accepted" {
		w.t.Fatalf("%s: %+v", name, out)
	}
	return out.Submission
}

func eachRecords(t *testing.T, fn func(*records)) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) { fn(newRecords(t, s, c)) })
}

func (w *records) of(path string) string { return "/api/v1/forms/" + w.form.ID + path }

func recordAt(id, path string) string { return "/api/v1/submissions/" + id + path }

// limited signs in someone whose role covers only records from Rangpur.
func (w *records) limited(name, role string) *browser {
	w.t.Helper()
	acc, _ := datatest.Limited(w.t, w.s, name, role, w.project, authz.Rows{Kind: "match", Field: "district", Property: "area"}, map[string]string{"area": "Rangpur"})
	b := w.browser()
	b.ok("POST", "/api/v1/login", LoginIn{Email: acc.Email, Password: testkit.Password}, nil)
	return b
}

// get fetches something that is not JSON.
func (b *browser) get(path string, header map[string]string) (*http.Response, string) {
	b.t.Helper()
	r, err := http.NewRequestWithContext(context.Background(), "GET", b.base+path, nil)
	if err != nil {
		b.t.Fatal(err)
	}
	if b.key != "" {
		b.introduce(r)
	}
	for k, v := range header {
		r.Header.Set(k, v)
	}
	res, err := b.c.Do(r)
	if err != nil {
		b.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		b.t.Fatal(err)
	}
	return res, string(body)
}

func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if g, w := store.JSON(got), store.JSON(want); g != w {
		t.Errorf("%s: %s, want %s", what, g, w)
	}
}

// aboutRecords tells the routes of TestWhoMayDoWhatWithRecords from those of TestFormRights.
func aboutRecords(pattern string) bool {
	return strings.Contains(pattern, "/submissions") || strings.Contains(pattern, "/exports")
}

// TestWhoMayDoWhatWithRecords calls every route as each role of the project.
func TestWhoMayDoWhatWithRecords(t *testing.T) {
	eachRecords(t, func(w *records) {
		people := map[string]*browser{}
		for _, role := range []string{"viewer", "form-designer", "collector", "analyst", "supervisor", "data-manager", "project-manager"} {
			people[role] = w.as("Person "+role, role, w.project)
		}
		read := []string{"analyst", "supervisor", "data-manager", "project-manager"}
		review := read[1:]
		manage := read[2:]
		export := []string{"analyst", "data-manager", "project-manager"}
		summary := append([]string{"viewer", "form-designer"}, read...)
		none := map[string]any{"ids": []string{}}
		tried := map[string]bool{}
		for _, c := range []struct {
			pattern string
			body    any
			may     []string
			// status is what those get who may; the calls are meant to change nothing.
			status int
		}{
			{"GET /api/v1/forms/{form}/submissions/fields", nil, summary, 200},
			{"POST /api/v1/forms/{form}/submissions/query", RecordQueryIn{}, read, 200},
			{"POST /api/v1/forms/{form}/submissions/points", RecordPointsIn{Question: "place"}, read, 200},
			{"POST /api/v1/forms/{form}/submissions/summary", RecordSummaryIn{}, summary, 200},
			{"POST /api/v1/forms/{form}/submissions/review", map[string]any{"ids": []string{}, "state": "approved"}, review, 200},
			{"POST /api/v1/forms/{form}/submissions/delete", none, manage, 200},
			{"POST /api/v1/forms/{form}/submissions/restore", none, manage, 200},
			{"POST /api/v1/forms/{form}/submissions/purge", none, manage, 200},
			{"GET /api/v1/submissions/{submission}", nil, read, 200},
			{"GET /api/v1/submissions/{submission}/revisions/{revision}", nil, read, 200},
			{"POST /api/v1/submissions/{submission}/review", RecordReviewIn{Revision: 9, State: "approved"}, review, 409},
			{"POST /api/v1/submissions/{submission}/comments", RecordCommentIn{}, review, 422},
			{"POST /api/v1/submissions/{submission}/settle", RecordSettleIn{Revision: 1, Newest: 1}, review, 409},
			{"POST /api/v1/submissions/{submission}/decision", RecordDecisionIn{}, review, 409},
			{"GET /api/v1/submissions/{submission}/xml", nil, read, 200},
			{"GET /api/v1/submissions/{submission}/files/{name}", nil, read, 200},
			{"POST /api/v1/submissions/{submission}/revisions", map[string]any{}, manage, 415},
			{"POST /api/v1/forms/{form}/exports", ExportIn{Format: "csv"}, export, 200},
			{"GET /api/v1/forms/{form}/exports/{export}", nil, export, 404},
		} {
			tried[c.pattern] = true
			method, path, _ := strings.Cut(strings.NewReplacer("{form}", w.form.ID, "{submission}", w.a, "{revision}", "1", "{name}", "page.html", "{export}", "x").Replace(c.pattern), " ")
			for role, b := range people {
				w.clk.Add(time.Second)
				want := http.StatusForbidden
				if slices.Contains(c.may, role) {
					want = c.status
				}
				if status, body := b.do(method, path, c.body); status != want {
					w.t.Errorf("%s as %s: %d %s, want %d", c.pattern, role, status, body, want)
				}
			}
		}
		for _, r := range w.api.routes {
			if !tried[r.pattern] && aboutRecords(r.pattern) {
				w.t.Errorf("%s is not tried", r.pattern)
			}
		}
	})
}

// TestRowLimitOverHTTP checks that a role limited to some rows shows and changes nothing else.
func TestRowLimitOverHTTP(t *testing.T) {
	eachRecords(t, func(w *records) {
		b := w.limited("Limited Person", "data-manager")
		var page RecordPage
		b.ok("POST", w.of("/submissions/query"), RecordQueryIn{Count: true, Records: data.RecordSelection{Deleted: "with", Quarantined: "with"}}, &page)
		if len(page.Rows) != 1 || page.Rows[0].ID != w.a || page.Total != 1 {
			w.t.Errorf("list: %+v", page)
		}
		var sum RecordSummary
		b.ok("POST", w.of("/submissions/summary"), RecordSummaryIn{Questions: []string{"visit/age"}}, &sum)
		if sum.Total != 1 || sum.Questions[0].Numbers.Max != 41 || sum.Questions[0].Numbers.Min != 41 || len(sum.Collectors) != 1 {
			w.t.Errorf("summary: %+v", sum)
		}
		var points RecordPoints
		b.ok("POST", w.of("/submissions/points"), RecordPointsIn{Question: "place"}, &points)
		if len(points.Points) != 1 || points.Points[0].ID != w.a {
			w.t.Errorf("points: %+v", points)
		}
		both := []string{w.a, w.b}
		for _, path := range []string{"/submissions/review", "/submissions/delete", "/submissions/purge"} {
			in := map[string]any{"ids": both}
			if strings.HasSuffix(path, "review") {
				in["state"] = "approved"
			}
			var out data.RecordBulk
			b.ok("POST", w.of(path), in, &out)
			if out.Changed != 1 || !slices.Equal(out.Skipped, []string{w.b}) {
				w.t.Errorf("%s: %+v", path, out)
			}
		}
		for _, path := range []string{"", "/revisions/1", "/xml", "/files/x.jpg"} {
			b.fails("GET", recordAt(w.b, path), nil, "not_found")
		}
		b.fails("POST", recordAt(w.b, "/review"), RecordReviewIn{Revision: 1, State: "approved"}, "not_found")
		b.fails("POST", recordAt(w.b, "/comments"), RecordCommentIn{Note: "x"}, "not_found")
		b.fails("POST", recordAt(w.b, "/revisions"), map[string]any{}, "not_found")
		var d RecordDetail
		w.as("Mina Roy", "data-manager", w.project).ok("GET", recordAt(w.b, ""), nil, &d)
		if d.Record.Review != "received" || d.Record.DeletedAt != 0 || len(d.Events) != 1 {
			w.t.Errorf("the other record changed: %+v", d)
		}
	})
}

// TestCountsAreForThoseWhoMaySeeThem: how many records there are, and when the last one came, is
// said of forms and projects only to people who may see totals of all rows.
func TestCountsAreForThoseWhoMaySeeThem(t *testing.T) {
	eachRecords(t, func(w *records) {
		for name, tc := range map[string]struct {
			b           *browser
			forms, sees bool
		}{
			"owner":              {w.as("O", authz.RoleOwner, ""), true, true},
			"viewer":             {w.as("V", "viewer", w.project), true, true},
			"collector":          {w.as("C", "collector", w.project), false, false},
			"limited supervisor": {w.limited("S", "supervisor"), true, false},
		} {
			project, projects := ProjectOut{}, []ProjectOut{}
			tc.b.ok("GET", "/api/v1/projects/"+w.project, nil, &project)
			tc.b.ok("GET", "/api/v1/projects", nil, &projects)
			said := [][2]*int64{{project.Submissions, project.LastAt}, {projects[0].Submissions, projects[0].LastAt}}
			if tc.forms {
				form, forms := FormOut{}, []FormOut{}
				tc.b.ok("GET", w.of(""), nil, &form)
				tc.b.ok("GET", "/api/v1/projects/"+w.project+"/forms", nil, &forms)
				said = append(said, [2]*int64{form.Records, form.LastAt}, [2]*int64{forms[0].Kept, forms[0].LastAt})
			}
			want := "[null,null]"
			if tc.sees {
				want = store.JSON([]int64{2, w.clk.Now().UnixMilli()})
			}
			for i, got := range said {
				if store.JSON(got) != want {
					w.t.Errorf("%s, answer %d: %s, want %s", name, i, store.JSON(got), want)
				}
			}
		}
	})
}

// TestOneNumberOfRecordsEverywhere: what was deleted or put aside counts neither in the table, the charts and
// the export nor in what is said of the form and of the project.
func TestOneNumberOfRecordsEverywhere(t *testing.T) {
	eachRecords(t, func(w *records) {
		for i, change := range []string{"deleted_at = 1", "quarantine = 'revoked'"} {
			extra := w.send(w.karim, fmt.Sprintf("extra%d", i), `{"name":"মিনা"}`)
			err := w.s.DB.Write(context.Background(), func(t *store.Tx) error {
				return t.MustChange(`UPDATE submissions SET `+change+` WHERE id = ?`, extra)
			})
			if err != nil {
				w.t.Fatal(err)
			}
		}
		b := w.as("Mina Roy", "data-manager", w.project)
		project, projects, form, forms := ProjectOut{}, []ProjectOut{}, FormOut{}, []FormOut{}
		b.ok("GET", "/api/v1/projects/"+w.project, nil, &project)
		b.ok("GET", "/api/v1/projects", nil, &projects)
		b.ok("GET", w.of(""), nil, &form)
		b.ok("GET", "/api/v1/projects/"+w.project+"/forms", nil, &forms)
		page, summary, export := RecordPage{}, RecordSummary{}, ExportOut{}
		b.ok("POST", w.of("/submissions/query"), RecordQueryIn{Count: true}, &page)
		b.ok("POST", w.of("/submissions/summary"), RecordSummaryIn{}, &summary)
		b.ok("POST", w.of("/exports"), ExportIn{Format: "csv", Fields: []string{"name"}}, &export)
		_, file := b.get(w.of("/exports/"+export.ID), nil)
		got := []int64{*project.Submissions, *projects[0].Submissions, *form.Records, *forms[0].Records, int64(page.Total), summary.Total, int64(strings.Count(file, "\n") - 1)}
		same(w.t, "project, projects, form, forms, table, charts, export", got, []int64{2, 2, 2, 2, 2, 2, 2})
		same(w.t, "kept", []int64{*form.Kept, *forms[0].Kept}, []int64{4, 4})
	})
}

func TestRecordPages(t *testing.T) {
	eachRecords(t, func(w *records) {
		b := w.as("Mina Roy", "data-manager", w.project)
		var f RecordForm
		b.ok("GET", w.of("/submissions/fields"), nil, &f)
		if len(f.Fields) != len(w.schema.Fields) || f.Versions[0] != (RecordVersion{w.version.ID, "1"}) || f.DefaultLanguage != "English (en)" {
			w.t.Errorf("fields: %+v", f)
		}
		in := RecordQueryIn{Sort: "visit/age", Limit: 1, Fields: []string{"name", "member"}, Count: true}
		var one, two, three RecordPage
		b.ok("POST", w.of("/submissions/query"), in, &one)
		in.Cursor = one.Cursor
		b.ok("POST", w.of("/submissions/query"), in, &two)
		in.Cursor = two.Cursor
		b.ok("POST", w.of("/submissions/query"), in, &three)
		if one.Rows[0].ID != w.b || two.Rows[0].ID != w.a || len(three.Rows) != 0 || three.Cursor != "" || one.Total != 2 {
			w.t.Errorf("pages: %+v %+v %+v", one, two, three)
		}
		same(w.t, "values", two.Rows[0].Values, map[string]any{"member": 1, "name": "তুলি"})
		if r := two.Rows[0]; r.Collector != "Karim Ali" || r.Files != 2 || r.Revision != 1 || r.Sealed {
			w.t.Errorf("row: %+v", r)
		}
		b.fails("POST", w.of("/submissions/query"), RecordQueryIn{Records: data.RecordSelection{Where: &data.RecordFilter{Field: "nowhere", Op: "eq", Value: "1"}}}, "nowhere:unknown_field")
		for _, made := range []string{"junk", `{"s":"visit/age","i":"x","v":"abc"}`, `{"s":"visit/age","i":"x","v":"1e999"}`} {
			status, body := b.do("POST", w.of("/submissions/query"), RecordQueryIn{Sort: "visit/age", Cursor: base64.RawURLEncoding.EncodeToString([]byte(made))})
			var p Problem
			if err := json.Unmarshal(body, &p); err != nil || status != 400 || p.Code != "cursor_invalid" {
				w.t.Errorf("cursor %s: %d %s", made, status, body)
			}
		}
		b.fails("POST", w.of("/submissions/summary"), RecordSummaryIn{TimeZone: "Moon/Base"}, "time_zone:choice")
		b.fails("POST", w.of("/submissions/points"), RecordPointsIn{Question: "name"}, "question:unknown_field")
		var sum RecordSummary
		b.ok("POST", w.of("/submissions/summary"), RecordSummaryIn{TimeZone: "Asia/Dhaka", Questions: []string{"visit/water"}}, &sum)
		same(w.t, "reviews", sum.Reviews, map[string]int{"received": 2})
		same(w.t, "choices", sum.Questions[0].Choices, []data.ChoiceCount{{Value: "yes", Count: 1}, {Value: "no", Count: 1}})
	})
}

func TestRecordReviewOverHTTP(t *testing.T) {
	eachRecords(t, func(w *records) {
		b := w.as("Mina Roy", "data-manager", w.project)
		b.ok("POST", recordAt(w.a, "/review"), RecordReviewIn{Revision: 1, State: "has_issues", Note: "Age?"}, nil)
		b.ok("POST", recordAt(w.a, "/comments"), RecordCommentIn{Note: "Called her."}, nil)
		b.fails("POST", recordAt(w.a, "/review"), RecordReviewIn{Revision: 1, State: "great"}, "state:choice")
		b.fails("POST", recordAt(w.a, "/comments"), RecordCommentIn{Note: strings.Repeat("x", 2001)}, "note:length")
		b.fails("POST", recordAt(w.a, "/decision"), RecordDecisionIn{Accept: true}, "record_not_held")
		b.fails("POST", recordAt(w.a, "/settle"), RecordSettleIn{Revision: 1, Newest: 1}, "record_no_conflict")
		b.fails("POST", w.of("/submissions/review"), RecordReviewsIn{IDs: slices.Repeat([]string{w.a}, 1001), State: "approved"}, "ids:too_many")
		var d RecordDetail
		b.ok("GET", recordAt(w.a, ""), nil, &d)
		kinds := []string{}
		for _, e := range d.Events {
			kinds = append(kinds, e.Kind+" "+e.Name)
		}
		same(w.t, "events", kinds, []string{"comment Mina Roy", "reviewed Mina Roy", "received Karim Ali"})
		same(w.t, "files", d.Files, []RecordFile{{"page.html", "text/html", 8}, {"দরজা.jpg", "image/jpeg", 10}})
		if d.Record.Review != "has_issues" || d.Form != w.form.ID || !strings.Contains(string(d.Data), "Rangpur") {
			w.t.Errorf("record: %+v", d)
		}

		// Deleting for good needs the password again after a while.
		var out data.RecordBulk
		ids := RecordIDsIn{IDs: []string{w.a}}
		b.ok("POST", w.of("/submissions/delete"), ids, &out)
		w.clk.Add(11 * time.Minute)
		b.fails("POST", w.of("/submissions/purge"), ids, "confirm_password")
		b.ok("POST", "/api/v1/me/confirm", ConfirmIn{Password: testkit.Password}, nil)
		b.ok("POST", w.of("/submissions/purge"), ids, &out)
		same(w.t, "purged", out, data.RecordBulk{Changed: 1, Skipped: []string{}})
		b.fails("GET", recordAt(w.a, ""), nil, "not_found")
	})
}

// Whoever was switched off can do nothing any more, but what they did stays theirs.
func TestNamesStayWhenPeopleAreSwitchedOff(t *testing.T) {
	eachRecords(t, func(w *records) {
		mina := w.as("Mina Roy", "data-manager", w.project)
		mina.ok("POST", recordAt(w.a, "/review"), RecordReviewIn{Revision: 1, State: "has_issues", Note: "Age?"}, nil)
		owner := w.as("Selina Parvin", authz.RoleOwner, "")
		var people []Person
		owner.ok("GET", "/api/v1/people", nil, &people)
		for _, p := range people {
			if p.Name == "Mina Roy" || p.Name == "Karim Ali" {
				owner.ok("PUT", "/api/v1/people/"+p.ID, PersonIn{Name: p.Name, Email: p.Email, Status: "disabled"}, nil)
			}
		}
		mina.fails("GET", recordAt(w.a, ""), nil, "sign_in")

		var d RecordDetail
		owner.ok("GET", recordAt(w.a, ""), nil, &d)
		said := []string{"sent by " + d.Record.Collector, "answers of " + d.Revisions[0].Name}
		for _, e := range d.Events {
			said = append(said, e.Kind+" "+e.Name)
		}
		same(w.t, "the record", said, []string{"sent by Karim Ali", "answers of Karim Ali", "reviewed Mina Roy", "received Karim Ali"})
		var table RecordPage
		owner.ok("POST", w.of("/submissions/query"), RecordQueryIn{}, &table)
		if i := slices.IndexFunc(table.Rows, func(r RecordOut) bool { return r.ID == w.a }); i < 0 || table.Rows[i].Collector != "Karim Ali" {
			w.t.Errorf("the table does not name Karim: %+v", table.Rows)
		}
		if e := owner.logged("submission.reviewed"); e.ActorName != "Mina Roy" {
			w.t.Errorf("the audit log names %q as the one who reviewed the record", e.ActorName)
		}
		if e := owner.logged("account.updated"); e.ActorName != "Selina Parvin" || e.ObjectName == "" {
			w.t.Errorf("the audit log does not say who switched off whom: %+v", e)
		}
	})
}

func TestRecordFiles(t *testing.T) {
	eachRecords(t, func(w *records) {
		b := w.as("Mina Roy", "data-manager", w.project)
		photo := recordAt(w.a, "/files/%E0%A6%A6%E0%A6%B0%E0%A6%9C%E0%A6%BE.jpg")
		res, body := b.get(photo, nil)
		how, params, err := mime.ParseMediaType(res.Header.Get("Content-Disposition"))
		if err != nil || how != "inline" || params["filename"] != "দরজা.jpg" || res.Header.Get("Content-Type") != "image/jpeg" || body != "0123456789" ||
			res.Header.Get("X-Content-Type-Options") != "nosniff" || res.Header.Get("Cache-Control") != "no-store" {
			w.t.Errorf("photo: %v %v %s", res.Header, err, body)
		}
		res, body = b.get(photo, map[string]string{"Range": "bytes=2-4"})
		if res.StatusCode != http.StatusPartialContent || body != "234" || res.Header.Get("Content-Range") != "bytes 2-4/10" {
			w.t.Errorf("part: %d %v %s", res.StatusCode, res.Header, body)
		}
		res, _ = b.get(photo, map[string]string{"If-None-Match": res.Header.Get("ETag")})
		if res.StatusCode != http.StatusNotModified {
			w.t.Errorf("same file again: %d", res.StatusCode)
		}
		res, body = b.get(recordAt(w.a, "/files/page.html"), nil)
		if res.Header.Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") || body != "<script>" {
			w.t.Errorf("a page: %v", res.Header)
		}
		b.fails("GET", recordAt(w.a, "/files/other.jpg"), nil, "not_found")
		b.fails("GET", recordAt(w.a, "/files/page.html?revision=2"), nil, "not_found")
		b.fails("GET", recordAt(w.a, "/files/page.html?revision=-1"), nil, "revision:number")
		b.fails("GET", recordAt(w.a, "/files/..%2f..%2fetc%2fpasswd"), nil, "not_found")
		res, body = b.get(recordAt(w.a, "/xml"), nil)
		if !strings.HasPrefix(res.Header.Get("Content-Type"), "application/xml") || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") || !strings.Contains(body, "Rangpur") {
			w.t.Errorf("original: %v %s", res.Header, body)
		}
	})
}

type part struct{ name, file, content string }

// upload sends a multipart form.
func (b *browser) recordFile(path string, parts ...part) (int, string) {
	b.t.Helper()
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	for _, p := range parts {
		h := textproto.MIMEHeader{"Content-Disposition": {`form-data; name="` + p.name + `"`}}
		if p.file != "" {
			// As browsers do it: letters outside ASCII are sent as they are.
			h = textproto.MIMEHeader{"Content-Disposition": {`form-data; name="` + p.name + `"; filename="` + p.file + `"`}, "Content-Type": {"image/png"}}
		}
		out, err := m.CreatePart(h)
		if err == nil {
			_, err = io.WriteString(out, p.content)
		}
		if err != nil {
			b.t.Fatal(err)
		}
	}
	if err := m.Close(); err != nil {
		b.t.Fatal(err)
	}
	r, err := http.NewRequestWithContext(context.Background(), "POST", b.base+path, &body)
	if err != nil {
		b.t.Fatal(err)
	}
	r.Header.Set("X-Obhijatra", "1")
	r.Header.Set("Content-Type", m.FormDataContentType())
	res, err := b.c.Do(r)
	if err != nil {
		b.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	out, err := io.ReadAll(res.Body)
	if err != nil {
		b.t.Fatal(err)
	}
	return res.StatusCode, string(out)
}

func TestCorrectOverHTTP(t *testing.T) {
	eachRecords(t, func(w *records) {
		b := w.as("Mina Roy", "data-manager", w.project)
		change := func(instance, answers string, files ...string) part {
			r := datatest.Record("uuid:"+instance, "uuid:a", answers)
			r.Files = files
			return part{"xml", "", string(datatest.XML(r))}
		}
		about := part{"about", "", `{"reason":"Wrong age","keep":["দরজা.jpg"]}`}
		answers := `{"name":"তুলি","district":"Rangpur","visit":{"age":14},"photo":"দরজা.jpg","member":[{"name":"নতুন.png"}]}`
		fresh := part{"file", "নতুন.png", "new picture"}
		path := recordAt(w.a, "/revisions")
		for name, c := range map[string]struct {
			parts  []part
			status int
			code   string
		}{
			"no reason":        {[]part{{"about", "", `{}`}, change("a2", answers), fresh}, 422, "required"},
			"wrong order":      {[]part{change("a2", answers), about}, 400, "form_invalid"},
			"no record":        {[]part{about}, 400, "form_invalid"},
			"unknown part":     {[]part{about, change("a2", answers), {"other", "", "x"}}, 400, "form_invalid"},
			"bad JSON":         {[]part{{"about", "", `{`}, change("a2", answers)}, 400, "json_invalid"},
			"unreadable":       {[]part{about, {"xml", "", "<x/>"}, fresh}, 422, "record_unreadable"},
			"hidden file":      {[]part{about, change("a2", answers), {"file", ".profile", "x"}}, 422, "file_name"},
			"file twice":       {[]part{about, change("a2", answers), fresh, fresh}, 422, "file_name"},
			"unknown file":     {[]part{{"about", "", `{"reason":"x","keep":["other.jpg"]}`}, change("a2", answers), fresh}, 422, "file_name"},
			"too long to read": {[]part{{"about", "", strings.Repeat(" ", maxCorrectionAbout+1)}, change("a2", answers)}, 413, "too_large"},
		} {
			if status, body := b.recordFile(path, c.parts...); status != c.status || !strings.Contains(body, c.code) {
				w.t.Errorf("%s: %d %s, want %d %s", name, status, body, c.status, c.code)
			}
		}
		unused := datatest.File(w.t, w.s, "x", "", "new picture").SHA
		if status, body := b.recordFile(path, about, change("a2", answers), fresh, part{"file", "/etc/x.png", "x"}, part{"other", "", ""}); status != 400 {
			w.t.Errorf("late mistake: %d %s", status, body)
		}
		w.maxFile(1 << 20)
		if status, body := b.recordFile(path, about, change("a2", answers), part{"file", "x.png", strings.Repeat("x", 1<<20+1)}); status != 413 || !strings.Contains(body, "too_large") {
			w.t.Errorf("a file over the administrator's limit: %d %s", status, body)
		}
		w.clk.Add(25 * time.Hour)
		if _, err := w.s.CleanFiles(context.Background()); err != nil || w.s.Blobs.Has(unused) {
			w.t.Error("the file of a refused correction was kept", err)
		}
		b = w.signInAgain("mina.roy@example.org")

		if status, body := b.recordFile(path, about, change("a2", answers, "দরজা.jpg", "নতুন.png"), fresh); status != 200 || body != `{"revision":2}` {
			w.t.Fatalf("correction: %d %s", status, body)
		}
		if status, body := b.recordFile(path, about, change("a3", answers)); status != 409 || !strings.Contains(body, "record_changed") {
			w.t.Errorf("a correction of the old revision: %d %s", status, body)
		}
		var d RecordDetail
		b.ok("GET", recordAt(w.a, ""), nil, &d)
		same(w.t, "files", d.Files, []RecordFile{{"দরজা.jpg", "image/jpeg", 10}, {"নতুন.png", "image/png", 11}})
		var changed []string
		for _, x := range d.Revisions[0].Differences {
			changed = append(changed, x.At+" "+string(x.From)+">"+string(x.To))
		}
		same(w.t, "differences", changed, []string{"visit/age 41>14", `visit/water "yes">`, `place {"lat":25.7,"lon":89.2}>`, `member[1]/name "Tuli">"নতুন.png"`})
		if v := d.Revisions[0]; v.Note != "Wrong age" || v.Name != "Mina Roy" || v.Base != 1 || v.Source != "web" {
			w.t.Errorf("revision: %+v", v)
		}
		var old RecordRevisionData
		b.ok("GET", recordAt(w.a, "/revisions/1"), nil, &old)
		if !strings.Contains(string(old.Data), "41") {
			w.t.Errorf("first revision: %s", old.Data)
		}
		// The old revision still has the file that the new one left out.
		if res, _ := b.get(recordAt(w.a, "/files/page.html?revision=1"), nil); res.StatusCode != 200 {
			w.t.Errorf("file of the first revision: %d", res.StatusCode)
		}
		b.fails("GET", recordAt(w.a, "/files/page.html"), nil, "not_found")
	})
}

func TestSealedRecordOverHTTP(t *testing.T) {
	s, c := testkit.Open(t, "")
	w := newRecords(t, s, c)
	b := w.as("Mina Roy", "data-manager", w.project)
	sealed := datatest.Form(t, s, w.project, "sealed", "")
	v := datatest.Version(t, s, sealed, w.schema)
	in := data.Incoming{Form: sealed, Version: v, Instance: "uuid:s", Content: []byte{1, 2, 3}, Source: "device", Account: w.karim.Account}
	out := datatest.Receive(t, w.svc, w.karim, in)
	var d RecordDetail
	b.ok("GET", recordAt(out.Submission, ""), nil, &d)
	if !d.Record.Sealed || string(d.Data) != "null" {
		t.Errorf("sealed: %+v", d)
	}
	res, body := b.get(recordAt(out.Submission, "/xml"), nil)
	if res.Header.Get("Content-Type") != "application/octet-stream" || body != "\x01\x02\x03" {
		t.Errorf("content: %v %q", res.Header, body)
	}
	b.fails("POST", recordAt(out.Submission, "/revisions"), map[string]any{}, "record_sealed")
}

func TestRecordJSONHasNoNull(t *testing.T) {
	b, err := json.Marshal(recordDetail(data.Record{Revisions: []data.Revision{{}}}))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), "null"); n != 1 || !strings.Contains(string(b), `"data":null`) {
		t.Errorf("only data may be null: %s", b)
	}
}
