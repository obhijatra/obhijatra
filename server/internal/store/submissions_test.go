// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// records is a form with records whose IDs are chosen by the test.
type records struct {
	t       *testing.T
	s       *site.Site
	project string
	form    store.Form
	version store.FormVersion
	n       int64
}

func newRecords(t *testing.T, s *site.Site) *records {
	p := testkit.Project(t, s, "Water")
	f := datatest.Form(t, s, p, "household", "")
	return &records{t: t, s: s, project: p, form: f, version: datatest.Version(t, s, f, datatest.Household())}
}

func (r *records) add(id, data string, change ...func(*store.Submission)) {
	r.t.Helper()
	r.n++
	sub := store.Submission{ID: id, Project: r.project, Form: r.form.ID, Version: r.version.ID, RootInstance: "uuid:" + id, CurrentInstance: "uuid:" + id, Rev: 1,
		Source: "device", Title: "Record " + id, Data: json.RawMessage(data), Review: "received", Mode: "sealed", ReceivedAt: 1_000_000 + r.n, UpdatedAt: 1_000_000 + r.n}
	for _, c := range change {
		c(&sub)
	}
	err := r.s.DB.Write(context.Background(), func(tx *store.Tx) error {
		if err := tx.CreateSubmission(sub); err != nil {
			return err
		}
		return tx.AddRevision(store.SubmissionRevision{Submission: id, Rev: 1, Form: sub.Form, Instance: sub.CurrentInstance, Version: sub.Version, Mode: sub.Mode,
			Content: []byte("x"), ContentSHA: "x", Data: sub.Data, Flags: json.RawMessage(`[]`), Source: sub.Source, CreatedAt: sub.ReceivedAt})
	})
	if err != nil {
		r.t.Fatal(err)
	}
}

// scope is what a role with these row limits gives.
func (r *records) scope(who authz.Principal, rows ...authz.Rows) authz.Scope {
	r.t.Helper()
	for _, x := range rows {
		who.Grants = append(who.Grants, authz.Grant{Project: r.project, Caps: []authz.Cap{authz.SubmissionRead}, Rows: x})
	}
	sc, err := authz.Decide(who, authz.SubmissionRead, r.project)
	if err != nil {
		r.t.Fatal(err)
	}
	return sc
}

func (r *records) all() authz.Scope { return r.scope(authz.Principal{Kind: "account"}, authz.AllRows) }

// find runs a query through every function that takes one, and checks that they agree.
func (r *records) find(q store.SubmissionQuery) string {
	r.t.Helper()
	q.Form = r.form.ID
	var ids []string
	err := r.s.DB.Read(context.Background(), func(tx *store.Tx) error {
		rows, _, err := tx.SubmissionPage(q, store.SubmissionSort{Column: "id"}, nil, 100)
		if err != nil {
			return err
		}
		for _, s := range rows {
			ids = append(ids, s.ID)
		}
		n, err := tx.SubmissionCount(q, 100)
		if err != nil {
			return err
		}
		if n != len(ids) {
			r.t.Errorf("count says %d, list %v", n, ids)
		}
		chunk, err := tx.SubmissionChunk(q, 0, "", 100, 1<<20)
		if err != nil {
			return err
		}
		tallies, err := tx.SubmissionTallies(q, "review")
		if err != nil {
			return err
		}
		sum := int64(0)
		for _, y := range tallies {
			sum += y.Count
		}
		if len(chunk) != n || sum != int64(n) {
			r.t.Errorf("list %v, chunk of %d, tallies of %d", ids, len(chunk), sum)
		}
		return nil
	})
	if err != nil {
		r.t.Fatal(err)
	}
	return strings.Join(ids, "")
}

// A page shows a hundred records, whose IDs are known. With a million in the form, SQLite looked through all of them.
func TestAPageDoesNotGoThroughTheForm(t *testing.T) {
	s, _ := testkit.Open(t, "")
	r := newRecords(t, s)
	own := r.scope(authz.Principal{Kind: "account", Account: "me"}, authz.Rows{Kind: "own"})
	for _, scope := range []authz.Scope{r.all(), own} {
		try(t, s, func(tx *store.Tx) error {
			query, args := store.ByID(store.SQLite, slices.Repeat([]string{"x"}, 100), scope)
			plan, err := planOf(tx, query, args...)
			if !strings.Contains(plan, "SEARCH s USING INDEX sqlite_autoindex_submissions_1 (id=?)") {
				t.Error(plan)
			}
			return err
		})
	}
}

func TestScopeLimitsRows(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		r := newRecords(t, s)
		me, _ := testkit.Person(t, s, "Karim Ali", "", "")
		by := func(s *store.Submission) { s.Account = me.ID }
		r.add("a", `{"district":"Rangpur","visit":{"code":5}}`, by)
		r.add("b", `{"district":"Cox's Bazar"}`)
		r.add("c", `{"district":"' OR 1=1 --","visit":{"code":"5"}}`)
		r.add("d", `{"district":""}`)
		r.add("e", `{}`, by)
		r.add("f", `{"district":"say \"hi\"","member":[{"district":"Rangpur"}]}`)
		r.add("g", `{"district":["Rangpur"]}`)
		r.add("h", ``, func(s *store.Submission) { s.Mode = "e2ee" })
		match := func(field string) authz.Rows { return authz.Rows{Kind: "match", Field: field, Property: "area"} }
		own := authz.Rows{Kind: "own"}
		person := func(area string) authz.Principal {
			return authz.Principal{Kind: "account", Account: me.ID, Properties: map[string]string{"area": area}}
		}
		for _, c := range []struct {
			name string
			who  authz.Principal
			rows []authz.Rows
			want string
		}{
			{"all", person(""), []authz.Rows{authz.AllRows}, "abcdefgh"},
			{"own", person(""), []authz.Rows{own}, "ae"},
			{"own without an account", authz.Principal{Kind: "link"}, []authz.Rows{own}, ""},
			{"match", person("Rangpur"), []authz.Rows{match("district")}, "a"},
			{"match a value with a quote", person("Cox's Bazar"), []authz.Rows{match("district")}, "b"},
			{"match a value that looks like SQL", person("' OR 1=1 --"), []authz.Rows{match("district")}, "c"},
			{"match a value with double quotes", person(`say "hi"`), []authz.Rows{match("district")}, "f"},
			{"match in a group, number or text", person("5"), []authz.Rows{match("visit/code")}, "ac"},
			{"match an empty property", person(""), []authz.Rows{match("district")}, ""},
			{"match without the property", authz.Principal{Account: me.ID}, []authz.Rows{match("district")}, ""},
			{"match an unknown field", person("Rangpur"), []authz.Rows{match("nowhere")}, ""},
			{"match a group", person("5"), []authz.Rows{match("visit")}, ""},
			{"match below a value", person("Rangpur"), []authz.Rows{match("district/x")}, ""},
			{"match a field that looks like SQL", person("Rangpur"), []authz.Rows{match(`district"') OR 1=1 --`)}, ""},
			{"match a field that looks like a path", person("Rangpur"), []authz.Rows{match(`member/0/district`)}, ""},
			{"match an empty part", person("Rangpur"), []authz.Rows{match(`district/`)}, ""},
			{"own or match", person("Cox's Bazar"), []authz.Rows{own, match("district")}, "abe"},
			{"unknown kind", person("Rangpur"), []authz.Rows{{Kind: "team"}}, ""},
			{"unknown kind and own", person("Rangpur"), []authz.Rows{{Kind: "team"}, own}, "ae"},
			{"all wins", person("Rangpur"), []authz.Rows{own, authz.AllRows}, "abcdefgh"},
		} {
			sc := r.scope(c.who, c.rows...)
			if got := r.find(store.SubmissionQuery{Scopes: []authz.Scope{sc}}); got != c.want {
				t.Errorf("%s: found %q, want %q", c.name, got, c.want)
			}
			err := s.DB.Read(context.Background(), func(tx *store.Tx) error {
				for _, id := range strings.Split("abcdefgh", "") {
					_, err := tx.Submission(id, sc)
					if err != nil && !errors.Is(err, store.ErrNotFound) {
						return err
					}
					if (err == nil) != strings.Contains(c.want, id) {
						t.Errorf("%s: record %s: %v", c.name, id, err)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		}

		// Every scope must allow a record, and without one nothing is found.
		both := []authz.Scope{r.scope(person("Rangpur"), own), r.scope(person("Rangpur"), match("district"))}
		if got := r.find(store.SubmissionQuery{Scopes: both}); got != "a" {
			t.Errorf("both scopes: %q", got)
		}
		if got := r.find(store.SubmissionQuery{}); got != "" {
			t.Errorf("no scope: %q", got)
		}
		if got := r.find(store.SubmissionQuery{Scopes: []authz.Scope{{}}}); got != "" {
			t.Errorf("zero scope: %q", got)
		}
		elsewhere, err := authz.Decide(authz.Principal{Grants: []authz.Grant{{Caps: authz.Every(), Rows: authz.AllRows}}}, authz.SubmissionRead, testkit.Project(t, s, "Schools"))
		if err != nil {
			t.Fatal(err)
		}
		if got := r.find(store.SubmissionQuery{Scopes: []authz.Scope{elsewhere}}); got != "" {
			t.Errorf("another project's scope: %q", got)
		}
	})
}

func TestConditions(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		r := newRecords(t, s)
		me, _ := testkit.Person(t, s, "রিনা দাস", "", "")
		r.add("a", `{"name":"Rina 100%","visit":{"age":41,"income":"10.50","crops":["rice","jute"],"at":"2026-12-26T10:00:00.000+06:00"},"calc":"30.5"}`,
			func(s *store.Submission) { s.Account, s.Review = me.ID, "approved" })
		r.add("b", `{"name":"রিনা","visit":{"age":7,"income":"9.75","crops":["fish"]},"member":[{"age":3},{"age":70,"illness":[{"what":"fever"}]}]}`,
			func(s *store.Submission) { s.Title = "Visit_1"; s.CompletedAt = 5 })
		r.add("c", `{"name":"100 taka","visit":{"age":"unknown","income":"-2","crops":"rice","at":"2026-12-27T00:10:00.000+06:00"},"member":[{"age":12}]}`,
			func(s *store.Submission) { s.Conflict = true })
		r.add("d", `{"member":{"age":99,"name":"alone"},"calc":"4"}`, func(s *store.Submission) { s.FilesMissing = 1 })
		r.add("q", `{"name":"held"}`, func(s *store.Submission) { s.Quarantine = "unreadable" })
		field := func(kind, path string, repeats ...string) *store.JSONField {
			f := &store.JSONField{Kind: kind, Path: strings.Split(path, "/")}
			for _, p := range repeats {
				f.Repeats = append(f.Repeats, strings.Split(p, "/"))
			}
			return f
		}
		age, income, crops := field(store.FieldNumber, "visit/age"), field(store.FieldNumber, "visit/income"), field(store.FieldList, "visit/crops")
		name, at := field(store.FieldText, "name"), field(store.FieldText, "visit/at")
		mAge, ill := field(store.FieldNumber, "age", "member"), field(store.FieldText, "what", "member", "illness")
		for i, c := range []struct {
			cond store.Cond
			want string
		}{
			{store.Cond{}, "abcd"},
			{store.Cond{Op: store.OpEq, Field: name, Values: []string{"রিনা"}}, "b"},
			{store.Cond{Op: store.OpNe, Field: name, Values: []string{"রিনা"}}, "acd"},
			{store.Cond{Op: store.OpContains, Field: name, Values: []string{"rina"}}, "a"},
			{store.Cond{Op: store.OpContains, Field: name, Values: []string{"100%"}}, "a"},
			{store.Cond{Op: store.OpContains, Field: name, Values: []string{"_"}}, ""},
			{store.Cond{Op: store.OpContains, Field: name, Values: []string{`\`}}, ""},
			{store.Cond{Op: store.OpContains, Field: name, Values: []string{"রি"}}, "b"},
			{store.Cond{Op: store.OpEmpty, Field: name}, "d"},
			{store.Cond{Op: store.OpFilled, Field: name}, "abc"},
			{store.Cond{Op: store.OpEq, Field: age, Values: []string{"41"}}, "a"},
			{store.Cond{Op: store.OpEq, Field: income, Values: []string{"10.5"}}, "a"},
			{store.Cond{Op: store.OpLt, Field: income, Values: []string{"10"}}, "bc"},
			{store.Cond{Op: store.OpGte, Field: age, Values: []string{"7"}}, "ab"},
			{store.Cond{Op: store.OpLt, Field: age, Values: []string{"8"}}, "b"},
			{store.Cond{Op: store.OpIn, Field: age, Values: []string{"7", "8"}}, "b"},
			{store.Cond{Op: store.OpGt, Field: field(store.FieldText, "calc"), Numbers: true, Values: []string{"5"}}, "a"},
			{store.Cond{Op: store.OpLte, Field: at, Values: []string{"2026-12-26"}}, "a"},
			{store.Cond{Op: store.OpEq, Field: crops, Values: []string{"rice"}}, "ac"},
			{store.Cond{Op: store.OpIn, Field: crops, Values: []string{"jute", "fish"}}, "ab"},
			{store.Cond{Op: store.OpNe, Field: crops, Values: []string{"rice"}}, "bd"},
			{store.Cond{Op: store.OpEmpty, Field: crops}, "d"},
			{store.Cond{Op: store.OpGt, Field: mAge, Values: []string{"60"}}, "bd"},
			{store.Cond{Op: store.OpFilled, Field: mAge}, "bcd"},
			{store.Cond{Op: store.OpEq, Field: ill, Values: []string{"fever"}}, "b"},
			{store.Cond{Op: store.OpEmpty, Field: ill}, "acd"},
			{store.Cond{Op: store.OpFilled, Field: field(store.FieldText, "member")}, "bcd"},
			{store.Cond{Op: store.OpEq, Column: "review", Values: []string{"approved"}}, "a"},
			{store.Cond{Op: store.OpIn, Column: "account", Values: []string{me.ID, "x"}}, "a"},
			{store.Cond{Op: store.OpEmpty, Column: "account"}, "bcd"},
			{store.Cond{Op: store.OpNe, Column: "account", Values: []string{me.ID}}, "bcd"},
			{store.Cond{Op: store.OpFilled, Column: "conflict"}, "c"},
			{store.Cond{Op: store.OpEmpty, Column: "conflict"}, "abd"},
			{store.Cond{Op: store.OpFilled, Column: "files"}, ""},
			{store.Cond{Op: store.OpFilled, Column: "missing"}, "d"},
			{store.Cond{Op: store.OpEmpty, Column: "flags"}, "abcd"},
			{store.Cond{Op: store.OpLt, Column: "completed", Values: []string{"6"}}, "b"},
			{store.Cond{Op: store.OpGte, Column: "received", Values: []string{"1000003"}}, "cd"},
			{store.Cond{Op: store.OpAny, Subs: []store.Cond{
				{Op: store.OpEq, Field: age, Values: []string{"41"}},
				{Op: store.OpAll, Subs: []store.Cond{{Op: store.OpEq, Field: crops, Values: []string{"rice"}}, {Op: store.OpFilled, Column: "conflict"}}},
			}}, "ac"},
		} {
			if got := r.find(store.SubmissionQuery{Scopes: []authz.Scope{r.all()}, Where: c.cond}); got != c.want {
				t.Errorf("condition %d %+v: found %q, want %q", i, c.cond, got, c.want)
			}
		}
		for i, c := range []struct {
			q    store.SubmissionQuery
			want string
		}{
			{store.SubmissionQuery{Search: "visit_"}, "b"},
			{store.SubmissionQuery{Search: "RECORD"}, "acd"},
			{store.SubmissionQuery{Search: "দাস"}, "a"},
			{store.SubmissionQuery{Search: "uuid:c"}, "c"},
			{store.SubmissionQuery{Search: "%"}, ""},
			{store.SubmissionQuery{Quarantined: store.With}, "abcdq"},
			{store.SubmissionQuery{Quarantined: store.Only}, "q"},
			{store.SubmissionQuery{Deleted: store.Only}, ""},
			{store.SubmissionQuery{Until: 1_000_002}, "ab"},
		} {
			c.q.Scopes = []authz.Scope{r.all()}
			if got := r.find(c.q); got != c.want {
				t.Errorf("query %d: found %q, want %q", i, got, c.want)
			}
		}
		bad := []store.Cond{
			{Op: store.OpEq, Column: "s.id", Values: []string{"a"}},
			{Op: "like", Field: name, Values: []string{"a"}},
			{Op: store.OpEq, Field: name},
			{Op: store.OpEq, Field: field(store.FieldText, `x"`), Values: []string{"a"}},
			{Op: store.OpEq, Column: "conflict", Values: []string{"1"}},
			{Op: store.OpGt, Column: "received", Values: []string{"now"}},
		}
		for _, c := range bad {
			err := s.DB.Read(context.Background(), func(tx *store.Tx) error {
				_, err := tx.SubmissionCount(store.SubmissionQuery{Form: r.form.ID, Scopes: []authz.Scope{r.all()}, Where: c}, 10)
				return err
			})
			if !errors.Is(err, store.ErrQuery) {
				t.Errorf("%+v: %v", c, err)
			}
		}
	})
}

func TestPagesHoldTogether(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		r := newRecords(t, s)
		me, _ := testkit.Person(t, s, "Karim Ali", "", "")
		for i := range 40 {
			d := map[string]any{}
			if i%4 != 0 {
				d["age"] = i % 7
				d["income"] = fmt.Sprintf("%d.%d", i%5, i%3)
				d["name"] = strings.Repeat("নাম", 100) + fmt.Sprint(i%6)
			}
			r.add(fmt.Sprintf("%02d", i), store.JSON(d), func(s *store.Submission) {
				s.ReceivedAt = int64(1000 + i/3) // several at the same moment
				s.Title = fmt.Sprintf("Visit %d", i%9)
				if i%2 == 0 {
					s.Account = me.ID
				}
			})
		}
		q := store.SubmissionQuery{Form: r.form.ID, Scopes: []authz.Scope{r.all()}}
		sorts := map[string]store.SubmissionSort{
			"received": {}, "completed": {Column: "completed"}, "updated": {Column: "updated"}, "title": {Column: "title"}, "collector": {Column: "collector"},
			"age":    {Field: &store.JSONField{Kind: store.FieldNumber, Path: []string{"age"}}},
			"income": {Field: &store.JSONField{Kind: store.FieldNumber, Path: []string{"income"}}},
			"name":   {Field: &store.JSONField{Kind: store.FieldText, Path: []string{"name"}}},
		}
		for name, by := range sorts {
			for _, desc := range []bool{false, true} {
				by.Desc = desc
				var seen []string
				var after *store.SubmissionMark
				for page := 0; ; page++ {
					var rows []store.SubmissionRow
					err := s.DB.Read(context.Background(), func(tx *store.Tx) (err error) {
						rows, after, err = tx.SubmissionPage(q, by, after, 7)
						return err
					})
					if err != nil {
						t.Fatal(name, err)
					}
					if len(rows) == 0 {
						break
					}
					for _, x := range rows {
						seen = append(seen, x.ID)
					}
					if page > 10 {
						t.Fatal(name, "never ends")
					}
				}
				if got := slices.Compact(slices.Sorted(slices.Values(seen))); len(seen) != 40 || len(got) != 40 {
					t.Errorf("%s desc=%v: %d rows, %d different", name, desc, len(seen), len(got))
				}
				if by.Field != nil && slices.IndexFunc(seen, func(id string) bool { return id == "00" }) < 30 {
					t.Errorf("%s desc=%v: records without an answer should come last: %v", name, desc, seen)
				}
				if name == "income" && !desc && seen[0] != "15" {
					t.Errorf("income: %v", seen)
				}
			}
		}
	})
}

// A page ends at a name, and the next one begins after it: both have to mean the same order.
func TestRecordsInTheOrderOfTheAlphabet(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		r := newRecords(t, s)
		for name, id := range map[string]string{"রানা": "1", "রা\u09dfহান": "2", "রা\u09af\u09bcহানা": "3", "রাশেদ": "4"} {
			r.add(id, store.JSON(map[string]any{"name": name}), func(s *store.Submission) { s.Title = name })
		}
		q := store.SubmissionQuery{Form: r.form.ID, Scopes: []authz.Scope{r.all()}}
		for _, by := range []store.SubmissionSort{{Column: "title"}, {Field: &store.JSONField{Kind: store.FieldText, Path: []string{"name"}}}} {
			var seen string
			var after *store.SubmissionMark
			for range 4 {
				err := s.DB.Read(context.Background(), func(tx *store.Tx) error {
					rows, next, err := tx.SubmissionPage(q, by, after, 1)
					for _, x := range rows {
						seen += x.ID
					}
					after = next
					return err
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			if seen != "1234" {
				t.Errorf("%+v: %s", by, seen)
			}
		}
	})
}

func TestReleasingFiles(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		r := newRecords(t, s)
		r.add("a", `{}`)
		r.add("b", `{}`)
		file := func(id, sha string) {
			if err := s.DB.Write(context.Background(), func(tx *store.Tx) error {
				if err := tx.KeepBlob(sha, 5, 1); err != nil {
					return err
				}
				return tx.AddSubmissionFiles(id, 1, []store.SubmissionFile{{Name: sha, Type: "image/jpeg", Size: 5, SHA: sha}})
			}); err != nil {
				t.Fatal(err)
			}
		}
		file("a", "one")
		file("a", "both")
		file("b", "both")
		err := s.DB.Write(context.Background(), func(tx *store.Tx) error {
			hashes, err := tx.PurgeSubmission(r.form.ID, "a", 7)
			if err != nil {
				return err
			}
			if !slices.Equal(hashes, []string{"both", "one"}) {
				t.Errorf("hashes: %v", hashes)
			}
			for sha, want := range map[string]bool{"one": true, "both": false} {
				free, err := tx.ReleaseBlob(sha, 8)
				if err != nil {
					return err
				}
				if free != want {
					t.Errorf("%s: free is %v", sha, free)
				}
			}
			var size int64
			if err := tx.Row(`SELECT size FROM blobs WHERE sha256 = 'both'`, nil, &size); err != nil || size != 5 {
				t.Errorf("size %d, %v", size, err)
			}
			if got, err := tx.UnusedBlobs(9, 10); err != nil || !slices.Equal(got, []string{"one"}) {
				t.Errorf("unused: %q %v", got, err)
			}
			if err := tx.KeepBlob("one", 5, 9); err != nil { // the same file came again
				return err
			}
			if got, err := tx.UnusedBlobs(9, 10); err != nil || len(got) != 0 {
				t.Errorf("unused although it was kept: %q %v", got, err)
			}
			was, _, err := tx.SubmissionPurged(r.form.ID, "uuid:a", "other")
			if err != nil || !was {
				t.Error("the purged record is not remembered", err)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}
