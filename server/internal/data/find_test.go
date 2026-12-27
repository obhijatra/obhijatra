// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package data_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/data/datatest"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

func (w *world) list(who authz.Principal, rq data.RecordQuery) data.Page {
	w.t.Helper()
	p, err := w.svc.List(ctx, w.scope(who, authz.SubmissionRead), w.form.ID, rq)
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

func instances(p data.Page) string {
	var out []string
	for _, r := range p.Rows {
		out = append(out, strings.TrimPrefix(r.CurrentInstance, "uuid:"))
	}
	return strings.Join(out, "")
}

func (w *world) fill() {
	w.t.Helper()
	for i, answers := range []string{
		`{"name":"Rina","district":"Rangpur","visit":{"date":"2026-12-20","age":41,"income":"10.50","water":"yes","crops":["rice","jute"]},
			"place":{"lat":25.75,"lon":89.25,"alt":0,"acc":4.5},"member":[{"name":"Tuli","age":3},{"name":"Babu","age":70}]}`,
		`{"name":"Karim","district":"Dhaka","visit":{"date":"2026-12-21","age":7,"income":"9.75","water":"no","crops":["fish"]},"member":[{"age":12}]}`,
		`{"name":"Mina","district":"Rangpur","visit":{"age":41,"water":"yes"},"place":{"lat":"25.5","lon":"89.5"}}`,
		`{"name":"` + strings.Repeat("ক", 700) + `","district":"Khulna"}`,
	} {
		w.clk.Add(time.Hour)
		w.send(w.collector, rec("uuid:"+string(rune('a'+i)), "", answers), "accepted")
	}
}

func TestFind(t *testing.T) {
	each(t, "", func(w *world) {
		w.fill()
		filter := func(f string) *data.RecordFilter {
			var out data.RecordFilter
			if err := json.Unmarshal([]byte(f), &out); err != nil {
				w.t.Fatal(err)
			}
			return &out
		}
		for _, c := range []struct{ filter, want string }{
			{`{}`, "abcd"},
			{`{"field":"visit/age","op":"eq","value":"41"}`, "ac"},
			{`{"field":"visit/income","op":"lt","value":"10"}`, "b"},
			{`{"field":"visit/water","op":"in","values":["yes","maybe"]}`, "ac"},
			{`{"field":"visit/crops","op":"eq","value":"rice"}`, "a"},
			{`{"field":"visit/date","op":"gte","value":"2026-12-21"}`, "b"},
			{`{"field":"place","op":"filled"}`, "ac"},
			{`{"field":"member","op":"empty"}`, "cd"},
			{`{"field":"member/age","op":"gt","value":"60"}`, "a"},
			{`{"field":"@account","op":"eq","value":"` + w.collector.Account + `"}`, "abcd"},
			{`{"field":"@review","op":"ne","value":"received"}`, ""},
			{`{"any":[{"field":"name","op":"eq","value":"Karim"},{"all":[{"field":"district","op":"eq","value":"Rangpur"},{"field":"visit/crops","op":"empty"}]}]}`, "bc"},
			{`{"field":"@received","op":"lt","value":"` + fmt.Sprint(w.s.Clock.Ms()-3600_000) + `"}`, "ab"},
		} {
			p := w.list(w.manager, data.RecordQuery{RecordSelection: data.RecordSelection{Where: filter(c.filter)}, Count: true})
			if got := instances(p); got != c.want || p.Total != len(c.want) {
				w.t.Errorf("%s: %q of %d, want %q", c.filter, got, p.Total, c.want)
			}
		}
		deep := `{"field":"name","op":"filled"}`
		for range 6 {
			deep = `{"all":[` + deep + `]}`
		}
		for _, c := range []struct{ filter, want string }{
			{`{"field":"nowhere","op":"eq","value":"1"}`, "nowhere: unknown_field"},
			{`{"field":"visit","op":"filled"}`, "visit: unknown_field"},
			{`{"field":"@nothing","op":"eq","value":"1"}`, "@nothing: unknown_field"},
			{`{"field":"name","op":"like","value":"1"}`, "name: op"},
			{`{"field":"name","op":"eq"}`, "name: value"},
			{`{"field":"name","op":"in"}`, "name: values"},
			{`{"field":"name","op":"gt","value":"b"}`, "name: value"},
			{`{"field":"visit/age","op":"eq","value":"1 OR 1=1"}`, "visit/age: value"},
			{`{"field":"visit/crops","op":"lt","value":"1"}`, "visit/crops: op"},
			{`{"field":"place","op":"eq","value":"1"}`, "place: op"},
			{`{"field":"@received","op":"gt","value":"yesterday"}`, "@received: value"},
			{`{"field":"@conflict","op":"eq","value":"1"}`, "@conflict: op"},
			{`{"field":"name","op":"filled","all":[]}`, "where: group_and_field"},
			{`{"all":[],"any":[]}`, "where: shape"},
			{`{"value":"x"}`, "where: shape"},
			{deep, "where: too_long"},
			{`{"any":[` + strings.TrimSuffix(strings.Repeat(`{"field":"name","op":"filled"},`, 60), ",") + `]}`, "where: too_long"},
			{`{"field":"name","op":"eq","value":"a\u0000"}`, "name: value"},
		} {
			_, err := w.svc.List(ctx, w.scope(w.manager, authz.SubmissionRead), w.form.ID, data.RecordQuery{RecordSelection: data.RecordSelection{Where: filter(c.filter)}})
			if err == nil || err.Error() != "query "+c.want {
				w.t.Errorf("%s: %v, want %s", c.filter, err, c.want)
			}
		}

		p := w.list(w.manager, data.RecordQuery{Sort: "visit/age", Desc: true, Limit: 2, Fields: []string{"name", "visit/age", "visit/crops", "place", "member"}})
		q := w.list(w.manager, data.RecordQuery{Sort: "visit/age", Desc: true, Limit: 2, Cursor: p.Cursor})
		want(w.t, "sorted", instances(p)+instances(q), "cabd")
		want(w.t, "values", store.JSON(p.Rows[1].Values), `{"member":2,"name":"Rina","place":{"acc":4.5,"alt":0,"lat":25.75,"lon":89.25},"visit/age":41,"visit/crops":["rice","jute"]}`)
		p = w.list(w.manager, data.RecordQuery{RecordSelection: data.RecordSelection{Search: "uuid:d"}, Fields: []string{"name"}})
		want(w.t, "long text", len([]rune(string(p.Rows[0].Values["name"]))), 502)
		want(w.t, "search by collector", instances(w.list(w.manager, data.RecordQuery{RecordSelection: data.RecordSelection{Search: "karim"}})), "abcd")
		for name, rq := range map[string]data.RecordQuery{
			"sort by nothing":      {Sort: "nowhere"},
			"sort inside a repeat": {Sort: "member/age"},
			"sort by a place":      {Sort: "place"},
			"cursor of junk":       {Cursor: "junk"},
			"cursor of other sort": {Cursor: q.Cursor, Sort: "name"},
			"unknown column":       {Fields: []string{"nowhere"}},
			"too many columns":     {Fields: slices.Repeat([]string{"name"}, 100)},
		} {
			var bad data.BadQuery
			if _, err := w.svc.List(ctx, w.scope(w.manager, authz.SubmissionRead), w.form.ID, rq); !errors.As(err, &bad) {
				w.t.Errorf("%s: %v", name, err)
			}
		}
	})
}

// incomes are amounts the way devices write them: Java writes ten million as 1.0E7.
func (w *world) incomes(texts ...string) {
	w.t.Helper()
	for i, text := range texts {
		w.clk.Add(time.Minute)
		w.send(w.collector, rec("uuid:"+string(rune('a'+i)), "", `{"visit":{"income":`+store.JSON(text)+`}}`), "accepted")
	}
}

func TestFindNumbersHoweverTheyAreWritten(t *testing.T) {
	each(t, "", func(w *world) {
		w.incomes("1.0E7", "12345678.5", "5", "+6000000.50", "5.0E-4", "", "not known", ".5", "-1.23456785E7", "1."+strings.Repeat("3", 17_000), strings.Repeat("9", 140_000))
		where := func(op string, values ...string) string {
			f := data.RecordFilter{Field: "visit/income", Op: op, Value: values[0]}
			if op == "in" {
				f.Value, f.Values = "", values
			}
			return instances(w.list(w.manager, data.RecordQuery{Sort: "visit/income", RecordSelection: data.RecordSelection{Where: &f}}))
		}
		want(w.t, "from five million", where("gt", "5000000"), "dab")
		want(w.t, "from five million, as Java writes it", where("gte", "5.0E6"), "dab")
		want(w.t, "ten million", where("eq", "10000000")+where("eq", "+1e7"), "aa")
		want(w.t, "less than one", where("lt", "1"), "ieh")
		want(w.t, "one of", where("in", "6000000.5", ".50", "5.00"), "hcd")
		for i, desc := range []bool{false, true} {
			rq := data.RecordQuery{Sort: "visit/income", Desc: desc, Limit: 2}
			got := ""
			for range 20 {
				p := w.list(w.manager, rq)
				got += instances(p)
				if rq.Cursor = p.Cursor; p.Cursor == "" {
					break
				}
			}
			want(w.t, "sorted, page by page", got, []string{"iehcdabfgjk", "badcheikjgf"}[i])
		}
		for _, bad := range []string{"1e999", "0x10", "1 000", strings.Repeat("9", 200)} {
			_, err := w.svc.List(ctx, w.scope(w.manager, authz.SubmissionRead), w.form.ID, data.RecordQuery{RecordSelection: data.RecordSelection{Where: &data.RecordFilter{Field: "visit/income", Op: "gt", Value: bad}}})
			want(w.t, bad, err, "query visit/income: value")
		}
		sum, err := w.svc.Summarise(ctx, w.scope(w.manager, authz.SubmissionSummary), w.form.ID, data.SummaryQuery{Questions: []string{"visit/income"}})
		if err != nil {
			w.t.Fatal(err)
		}
		q := sum.Questions[0]
		want(w.t, "the summary counts the same numbers", say(q.Answered, q.Other, q.Numbers.Min, q.Numbers.Max), "10 3 -1.23456785e+07 1.23456785e+07")
	})
}

// Names in every script are found in capitals and small letters, on both databases.
func TestFindIgnoresCase(t *testing.T) {
	each(t, "", func(w *world) {
		_, other := testkit.Person(w.t, w.s, "Élodie Ñandú", "collector", w.project)
		for i, name := range []string{"Élan Vert", "ЖАННА", "Ωmega", "İpek", "Plain 100%"} {
			w.clk.Add(time.Minute)
			who := w.collector
			if i == 0 {
				who = other
			}
			r := rec("uuid:"+string(rune('a'+i)), "", `{"name":"`+name+`"}`)
			r.Name = "Visit " + name
			w.send(who, r, "accepted")
		}
		for text, found := range map[string]string{"élodie": "a", "ñANDÚ": "a", "ÉLAN v": "a", "жанна": "b", "ω": "c", "ipek": "d", "PLAIN": "e", "100%": "e", "visit": "abcde", "é_": ""} {
			want(w.t, "search "+text, instances(w.list(w.manager, data.RecordQuery{RecordSelection: data.RecordSelection{Search: text}})), found)
			if text == "élodie" || text == "ñANDÚ" || text == "visit" {
				continue // names of the person and the record, not answers
			}
			f := data.RecordFilter{Field: "name", Op: "contains", Value: text}
			want(w.t, "contains "+text, instances(w.list(w.manager, data.RecordQuery{RecordSelection: data.RecordSelection{Where: &f}})), found)
		}
	})
}

// The letter য় can be typed as one character or as two, and nobody sees the difference. Answers are
// stored with one.
func TestFindComposedLetters(t *testing.T) {
	const one, two = "ম\u09dfমনসিংহ", "ম\u09af\u09bcমনসিংহ"
	each(t, "", func(w *world) {
		r := rec("uuid:a", "", `{"district":"`+one+`","visit":{"water":"`+one+`"}}`)
		r.Name = two
		w.send(w.collector, r, "accepted")
		w.send(w.collector, rec("uuid:b", "", `{"district":"Rangpur"}`), "accepted")
		for _, typed := range []string{one, two} {
			for _, f := range []data.RecordFilter{
				{Field: "district", Op: "eq", Value: typed}, {Field: "district", Op: "contains", Value: typed[:6]}, {Field: "district", Op: "in", Values: []string{"Dhaka", typed}}, {Field: "@title", Op: "eq", Value: typed},
			} {
				want(w.t, fmt.Sprintf("%s %+q", f.Op, typed), instances(w.list(w.manager, data.RecordQuery{RecordSelection: data.RecordSelection{Where: &f}})), "a")
			}
			for _, part := range []string{typed, typed[:6]} {
				want(w.t, fmt.Sprintf("search %+q", part), instances(w.list(w.manager, data.RecordQuery{RecordSelection: data.RecordSelection{Search: part}})), "a")
			}
			_, who := datatest.Limited(w.t, w.s, "Limited "+typed, "data-manager", w.project,
				authz.Rows{Kind: "match", Field: "district", Property: "area"}, map[string]string{"area": typed})
			want(w.t, fmt.Sprintf("rows of %+q", typed), instances(w.list(who, data.RecordQuery{})), "a")
		}
		// The name of a choice is the form's, letter for letter.
		for typed, found := range map[string]string{one: "a", two: ""} {
			f := data.RecordFilter{Field: "visit/water", Op: "eq", Value: typed}
			want(w.t, fmt.Sprintf("choice %+q", typed), instances(w.list(w.manager, data.RecordQuery{RecordSelection: data.RecordSelection{Where: &f}})), found)
		}
		for _, typed := range []string{one, two} {
			_, who := datatest.Limited(w.t, w.s, "Limited by a choice "+typed, "data-manager", w.project,
				authz.Rows{Kind: "match", Field: "visit/water", Property: "area"}, map[string]string{"area": typed})
			want(w.t, fmt.Sprintf("rows of the choice %+q", typed), instances(w.list(who, data.RecordQuery{})), "a")
		}
	})
}

// Calculated answers are text to XForms, and people see 1.0E7 as 10000000.
func TestFindCalculatedNumbers(t *testing.T) {
	each(t, "", func(w *world) {
		w.schema.Version = "2"
		w.schema.Fields = append(w.schema.Fields, xform.Field{Path: "worth", Kind: xform.KindValue, Type: "string", Calculated: true})
		w.version = datatest.Version(w.t, w.s, w.form, w.schema)
		for i, worth := range []string{"1.0E7", "+5", "007", "12345678901234567", "none"} {
			w.clk.Add(time.Minute)
			w.send(w.collector, rec("uuid:"+string(rune('a'+i)), "", `{"worth":"`+worth+`"}`), "accepted")
		}
		for _, c := range []struct{ filter, want string }{
			{`{"op":"eq","value":"10000000"}`, "a"}, {`{"op":"in","values":["10000000","+5","007"]}`, "abc"}, {`{"op":"ne","value":"10000000"}`, "bcde"}, {`{"op":"gt","value":"9999999"}`, "ad"},
			{`{"op":"eq","value":"12345678901234568"}`, ""}, {`{"op":"eq","value":"12345678901234567"}`, "d"}, {`{"op":"eq","value":"none"}`, "e"}, {`{"op":"contains","value":"0"}`, "acd"},
		} {
			f := data.RecordFilter{}
			if err := json.Unmarshal([]byte(c.filter), &f); err != nil {
				w.t.Fatal(err)
			}
			f.Field = "worth"
			want(w.t, c.filter, instances(w.list(w.manager, data.RecordQuery{Sort: "@received", RecordSelection: data.RecordSelection{Where: &f}})), c.want)
		}
	})
}

// A code that happens to be a number, such as village and house 0105, or village 10, block E, house 1, is
// not the same as another one with that value.
func TestFindCalculatedCodes(t *testing.T) {
	each(t, "", func(w *world) {
		w.schema.Version = "2"
		w.schema.Fields = append(w.schema.Fields, xform.Field{Path: "worth", Kind: xform.KindValue, Type: "string", Calculated: true})
		w.version = datatest.Version(w.t, w.s, w.form, w.schema)
		for i, code := range []string{"12E4", "1E2", "10E1", "100", "007", "7", "0105", "105", "1.50", "1.5", "+880", "880", "1.0E2"} {
			w.send(w.collector, rec("uuid:"+string(rune('a'+i)), "", `{"worth":"`+code+`"}`), "accepted")
		}
		for _, c := range []struct {
			op     string
			values []string
			want   string
		}{
			{"eq", []string{"10E1"}, "c"}, {"eq", []string{"007"}, "e"}, {"eq", []string{"0105"}, "g"}, {"eq", []string{"12E4"}, "a"}, {"eq", []string{"120000"}, ""},
			{"eq", []string{"100"}, "dm"}, {"eq", []string{"7"}, "f"}, {"eq", []string{"1.5"}, "j"}, {"eq", []string{"1.50"}, "i"}, {"eq", []string{"880"}, "l"}, {"eq", []string{".7E1"}, "f"},
			{"in", []string{"100", "007", "none"}, "dem"}, {"ne", []string{"007"}, "abcdfghijklm"}, {"ne", []string{"100"}, "abcefghijkl"},
		} {
			f := data.RecordFilter{Field: "worth", Op: c.op, Value: c.values[0]}
			if c.op == "in" {
				f.Value, f.Values = "", c.values
			}
			want(w.t, fmt.Sprint(c.op, c.values), instances(w.list(w.manager, data.RecordQuery{Sort: "@received", RecordSelection: data.RecordSelection{Where: &f}})), c.want)
		}
	})
}

// Someone can make up a cursor. That is their mistake, not a fault of the server.
func TestMadeUpCursors(t *testing.T) {
	each(t, "", func(w *world) {
		w.incomes("1.0E7", "5", "")
		for sort, values := range map[string][]string{
			"visit/income": {`"1e999"`, `"abc"`, `""`, `"0x1p4"`, `"NaN"`, `"1e+999"`, `"` + strings.Repeat("9", 140_000) + `"`, `"1\u0000"`, `5`},
			"@received":    {`""`, `"abc"`, `"99999999999999999999"`, `"1.5"`},
		} {
			for _, v := range values {
				c := base64.RawURLEncoding.EncodeToString([]byte(`{"s":"` + sort + `","i":"x","v":` + v + `}`))
				_, err := w.svc.List(ctx, w.scope(w.manager, authz.SubmissionRead), w.form.ID, data.RecordQuery{Sort: sort, Cursor: c})
				want(w.t, fmt.Sprintf("%s after %.20s", sort, v), err, "query cursor: invalid")
			}
		}
	})
}

// TestRowLimitsEverywhere checks that someone who may see only some rows gets nothing of the
// others, whichever way they ask.
func TestRowLimitsEverywhere(t *testing.T) {
	each(t, "", func(w *world) {
		w.fill()
		photo := rec("uuid:p", "", `{"district":"Dhaka","photo":"p.jpg","place":{"lat":1,"lon":2}}`)
		photo.Files = []string{"p.jpg"}
		hidden := w.send(w.collector, photo, "accepted", w.file("p.jpg", "photo"))
		_, who := datatest.Limited(w.t, w.s, "Limited", "data-manager", w.project,
			authz.Rows{Kind: "match", Field: "district", Property: "area"}, map[string]string{"area": "Rangpur"})
		read := w.scope(who, authz.SubmissionRead)

		p := w.list(who, data.RecordQuery{Count: true})
		want(w.t, "list", say(instances(p), p.Total), "ac 2")
		sum, err := w.svc.Summarise(ctx, w.scope(who, authz.SubmissionSummary), w.form.ID, data.SummaryQuery{Questions: []string{"visit/water"}})
		if err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "summary", say(sum.Total, sum.Collectors[0].Count, sum.Days[0].Count, sum.Questions[0].Choices), "2 2 2 [{yes 2} {no 0}]")
		points, _, err := w.svc.Points(ctx, read, w.form.ID, data.RecordSelection{}, "place")
		if err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "places", len(points), 2)

		_, err = w.svc.Get(ctx, read, hidden)
		fails(w.t, "get", err, store.ErrNotFound)
		_, err = w.svc.GetRevision(ctx, read, hidden, 1)
		fails(w.t, "revision", err, store.ErrNotFound)
		_, _, err = w.svc.Original(ctx, read, hidden, 1)
		fails(w.t, "original", err, store.ErrNotFound)
		_, _, err = w.svc.OpenFile(ctx, read, hidden, 0, "p.jpg")
		fails(w.t, "file", err, store.ErrNotFound)
		review := w.scope(who, authz.SubmissionReview)
		fails(w.t, "review", w.svc.Review(ctx, review, hidden, 1, "approved", "", data.Origin{}), store.ErrNotFound)
		fails(w.t, "comment", w.svc.Comment(ctx, review, hidden, "x", data.Origin{}), store.ErrNotFound)
		fails(w.t, "settle", w.svc.Settle(ctx, review, hidden, 1, 1, data.Origin{}), store.ErrNotFound)
		fails(w.t, "accept", w.svc.Accept(ctx, review, hidden, "", data.Origin{}), store.ErrNotFound)
		fails(w.t, "refuse", w.svc.Refuse(ctx, review, hidden, "", data.Origin{}), store.ErrNotFound)
		del := w.scope(who, authz.SubmissionDelete)
		for name, fn := range map[string]func() (data.RecordBulk, error){
			"review many": func() (data.RecordBulk, error) {
				return w.svc.ReviewMany(ctx, review, w.form.ID, []string{hidden}, "approved", "", data.Origin{})
			},
			"delete": func() (data.RecordBulk, error) {
				return w.svc.Delete(ctx, del, w.form.ID, []string{hidden}, data.Origin{})
			},
			"restore": func() (data.RecordBulk, error) {
				return w.svc.Restore(ctx, del, w.form.ID, []string{hidden}, data.Origin{})
			},
			"purge": func() (data.RecordBulk, error) {
				return w.svc.Purge(ctx, del, w.form.ID, []string{hidden}, data.Origin{})
			},
		} {
			out, err := fn()
			if err != nil || out.Changed != 0 || !slices.Equal(out.Skipped, []string{hidden}) {
				w.t.Errorf("%s: %+v %v", name, out, err)
			}
		}
		f, r, err := w.svc.OpenFile(ctx, w.scope(w.manager, authz.SubmissionRead), hidden, 0, "p.jpg")
		if err != nil {
			w.t.Fatal(err)
		}
		_ = r.Close()
		want(w.t, "file for someone who may", f.Size, 5)
	})
}

// TestChoicesThatMayBePeople: choices that come from a file or a shared list are named only when
// every record that is counted is one the person may read.
func TestChoicesThatMayBePeople(t *testing.T) {
	each(t, "", func(w *world) {
		schema := datatest.Household()
		schema.Version = "2"
		schema.Fields = append(schema.Fields, xform.Field{Path: "head", Kind: xform.KindValue, Type: "select1", Control: "select1", ChoicesFrom: "people.csv"})
		v := datatest.Version(w.t, w.s, w.form, schema)
		for i, district := range []string{"Rangpur", "Dhaka"} {
			in := datatest.Incoming(w.collector, w.form, v, schema, rec(fmt.Sprint("uuid:h", i), "", `{"district":"`+district+`","head":"from `+district+`"}`))
			want(w.t, "sent", w.receive(w.collector, in).Status, "accepted")
		}
		near := authz.Rows{Kind: "match", Field: "district", Property: "area"}
		person := func(name string, roles ...store.Grant) authz.Principal {
			a, _ := testkit.Person(w.t, w.s, name, "", "")
			a.Properties = map[string]string{"area": "Rangpur"}
			var p authz.Principal
			if err := w.s.DB.Write(ctx, func(t *store.Tx) error {
				if err := t.UpdateAccount(a); err != nil {
					return err
				}
				for _, g := range roles {
					g.ID, g.Account, g.Project = id.New(), a.ID, w.project
					if err := t.CreateGrant(g); err != nil {
						return err
					}
				}
				var err error
				p, err = t.Principal(a, w.s.Clock.Ms())
				return err
			}); err != nil {
				w.t.Fatal(err)
			}
			return p
		}
		viewer := store.Grant{Role: "viewer", Rows: authz.AllRows}
		for name, tc := range map[string]struct {
			who  authz.Principal
			want string
		}{
			"sees totals only":                    {person("A", viewer), "2 [] 2"},
			"reads everything":                    {person("B", store.Grant{Role: "data-manager", Rows: authz.AllRows}), "2 [{from Dhaka 1} {from Rangpur 1}] 0"},
			"reads what is counted":               {person("C", store.Grant{Role: "data-manager", Rows: near}), "1 [{from Rangpur 1}] 0"},
			"totals of all, records of one place": {person("D", viewer, store.Grant{Role: "data-manager", Rows: near}), "2 [] 2"},
		} {
			sum, err := w.svc.Summarise(ctx, w.scope(tc.who, authz.SubmissionSummary), w.form.ID, data.SummaryQuery{Questions: []string{"head"}})
			if err != nil {
				w.t.Fatal(err)
			}
			q := sum.Questions[0]
			want(w.t, name, say(q.Answered, q.Choices, q.Other), tc.want)
		}
	})
}

func TestSummary(t *testing.T) {
	each(t, "", func(w *world) {
		w.fill()
		_, viewer := testkit.Person(w.t, w.s, "Summary Viewer", "viewer", w.project)
		dhaka, err := time.LoadLocation("Asia/Dhaka")
		if err != nil {
			w.t.Fatal(err)
		}
		sum := func(who authz.Principal, q data.SummaryQuery) (data.Summary, error) {
			return w.svc.Summarise(ctx, w.scope(who, authz.SubmissionSummary), w.form.ID, q)
		}
		got, err := sum(viewer, data.SummaryQuery{Zone: dhaka, Questions: []string{"visit/water", "visit/crops", "visit/age", "visit/income", "visit/date", "name", "member/age"}})
		if err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "totals", say(got.Total, got.Quarantined, got.Conflicts, got.Reviews, got.Days), "4 0 0 [{received 4}] [{2026-12-26 4}]")
		want(w.t, "collectors", say(got.Collectors[0].Name, got.Collectors[0].Count), "Karim Ali 4")
		q := got.Questions
		want(w.t, "one choice", say(q[0].Answered, q[0].Empty, q[0].Choices), "3 1 [{yes 2} {no 1}]")
		want(w.t, "many choices", say(q[1].Answered, q[1].Choices), "2 [{rice 1} {jute 1} {fish 1}]")
		n := q[2].Numbers
		want(w.t, "whole numbers", say(n.Min, n.Max, n.Median, n.Approximate, math.Round(n.Mean*100)/100), "7 41 41 false 29.67")
		want(w.t, "decimals", say(q[3].Numbers.Min, q[3].Numbers.Max, q[3].Numbers.Median), "9.75 10.5 10.125")
		want(w.t, "dates", say(q[4].Kind, q[4].First, q[4].Last, q[4].Empty), "dates 2026-12-20 2026-12-21 2")
		want(w.t, "text is only counted", store.JSON(q[5]), `{"path":"name","kind":"answers","answered":4,"empty":0,"choices":[],"other":0,"numbers":null,"first":"","last":""}`)
		want(w.t, "in a repeat", say(q[6].Answered, q[6].Numbers.Max), "3 70")

		// Days begin at midnight where the person is, and a query can count by completion.
		w.clk.Add(8 * time.Hour) // 18:00 UTC, midnight in Dhaka
		in := w.incoming(w.collector, rec("uuid:late", "", `{}`))
		in.CompletedAt = w.s.Clock.Ms() - 86_400_000
		w.receive(w.collector, in)
		got, _ = sum(viewer, data.SummaryQuery{Zone: dhaka})
		want(w.t, "days in Dhaka", got.Days, "[{2026-12-26 4} {2026-12-27 1}]")
		got, _ = sum(viewer, data.SummaryQuery{})
		want(w.t, "days in UTC", got.Days, "[{2026-12-26 5}]")
		got, _ = sum(viewer, data.SummaryQuery{ByCompletion: true})
		want(w.t, "days of completion", got.Days, "[{2026-12-25 1} {2026-12-26 4}]")

		// Someone who sees only totals cannot use them to ask about answers.
		for name, sel := range map[string]data.RecordSelection{
			"answer": {Where: &data.RecordFilter{All: []data.RecordFilter{{Any: []data.RecordFilter{{Field: "name", Op: "eq", Value: "Rina"}}}}}},
			"title":  {Where: &data.RecordFilter{Field: "@title", Op: "filled"}},
			"search": {Search: "Rina"},
		} {
			_, err := sum(viewer, data.SummaryQuery{RecordSelection: sel})
			fails(w.t, name, err, authz.ErrDenied)
			if _, err := sum(w.manager, data.SummaryQuery{RecordSelection: sel}); err != nil {
				w.t.Errorf("%s for someone who may read: %v", name, err)
			}
		}
		if _, err := sum(viewer, data.SummaryQuery{RecordSelection: data.RecordSelection{Where: &data.RecordFilter{Field: "@review", Op: "eq", Value: "received"}}}); err != nil {
			w.t.Error(err)
		}
		_, err = sum(viewer, data.SummaryQuery{Questions: []string{"visit"}})
		want(w.t, "a group", err, "query visit: unknown_field")
	})
}

// TestManyNumbers compares the summary of more numbers than are kept with the exact result.
func TestManyNumbers(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	schema := &xform.Schema{Fields: []xform.Field{{Path: "n", Kind: xform.KindValue, Type: "decimal"}}}
	c := data.CountQuestion(data.Merge([]*xform.Schema{schema}), "n")
	var all []float64
	for range 200_000 {
		v := math.Exp(r.NormFloat64()) * 1000
		all = append(all, v)
		c.Add(map[string]any{"n": fmt.Sprintf("%.6f", v)})
	}
	slices.Sort(all)
	got := c.Summary().Numbers
	exact := all[len(all)/2]
	if !got.Approximate || math.Abs(got.Median-exact)/exact > 0.005 {
		t.Errorf("median %v, exactly %v", got.Median, exact)
	}
	if math.Abs(got.Min-all[0]) > 1e-6 || math.Abs(got.Max-all[len(all)-1]) > 1e-6 {
		t.Errorf("from %v to %v", got.Min, got.Max)
	}
	sum := int64(0)
	for i, b := range got.Bins {
		lo, _ := slices.BinarySearch(all, b.From)
		hi, _ := slices.BinarySearch(all, b.To)
		if diff := math.Abs(float64(b.Count) - float64(hi-lo)); diff > 0.005*float64(len(all)) {
			t.Errorf("bin %d has %d, exactly %d", i, b.Count, hi-lo)
		}
		sum += b.Count
	}
	if sum != int64(len(all)) || len(got.Bins) > 25 {
		t.Errorf("%d numbers in %d bins", sum, len(got.Bins))
	}
}

// Numbers nobody types in earnest must not break the chart of everybody else.
func TestExtremeNumbers(t *testing.T) {
	schema := &xform.Schema{Fields: []xform.Field{{Path: "n", Kind: xform.KindValue, Type: "decimal"}}}
	for _, c := range []struct {
		answers []string
		want    string
	}{
		{[]string{"1.0E308", "-1.0E308", "5"}, "2 5 5 1"},
		{[]string{"5.0E-324", "0"}, "1 0 0 1"},
		{[]string{"1e99", "-1e99"}, "0 -1e+99 1e+99 2"},
		{[]string{"1e-99", "0"}, "0 0 1e-99 2"},
		{[]string{"1e16", "10000000000000002"}, "0 1e+16 1.0000000000000002e+16 2"},
	} {
		n := data.CountQuestion(data.Merge([]*xform.Schema{schema}), "n")
		for _, a := range c.answers {
			n.Add(map[string]any{"n": a})
		}
		got := n.Summary()
		in := int64(0)
		for _, b := range got.Numbers.Bins {
			in += b.Count
		}
		want(t, fmt.Sprint(c.answers), say(got.Other, got.Numbers.Min, got.Numbers.Max, in), c.want)
		if len(got.Numbers.Bins) > 50 {
			t.Errorf("%v: %d bins", c.answers, len(got.Numbers.Bins))
		}
	}
}

func TestMergeVersions(t *testing.T) {
	f := func(path, kind, typ string, choices ...string) xform.Field {
		out := xform.Field{Path: path, Kind: kind, Type: typ, Label: xform.Text{"": path}}
		for _, c := range choices {
			out.Choices = append(out.Choices, xform.Choice{Value: c, Label: xform.Text{"": strings.ToUpper(c)}})
		}
		return out
	}
	v3 := &xform.Schema{Languages: []string{"bn"}, DefaultLanguage: "bn", Fields: []xform.Field{
		f("name", "value", "string"), f("home", "group", ""), f("home/water", "value", "select1", "b", "c"), f("age", "value", "decimal"), f("kids", "repeat", ""), f("kids/name", "value", "string")}}
	v1 := &xform.Schema{Languages: []string{"en", "bn"}, DefaultLanguage: "en", Fields: []xform.Field{
		f("first", "value", "string"), f("name", "value", "string"), f("age", "value", "int"), f("home", "group", ""), f("home/roof", "value", "string"), f("home/wall", "value", "string"),
		f("home/water", "value", "select", "a", "b"), f("kids", "group", ""), f("kids/name", "value", "string"), f("last", "value", "date")}}
	sh := data.Merge([]*xform.Schema{v3, v1})
	var got []string
	for _, x := range sh.Fields {
		s := x.Path + ":" + x.Kind + ":" + x.Type
		for _, c := range x.Choices {
			s += ":" + c.Value
		}
		got = append(got, s)
	}
	want(t, "fields", strings.Join(got, " "), "first:value:string name:value:string home:group: home/roof:value:string home/wall:value:string home/water:value:select:b:c:a "+
		"age:value:decimal kids:repeat: kids/name:value:string last:value:date")
	want(t, "languages", say(sh.Languages, sh.DefaultLanguage), "[bn en] bn")
	want(t, "versions are not changed", len(v3.Fields[2].Choices), 2)
	repeats, rest := sh.Repeats("kids/name")
	want(t, "repeats", say(repeats, rest), "[kids] name")
}

// A name can stand for a question in one version and for a group or repeat in another. Neither may
// push the other out.
func TestMergeQuestionsAndGroups(t *testing.T) {
	version := func(fields ...string) *xform.Schema {
		out := &xform.Schema{}
		for _, f := range fields {
			path, kind, _ := strings.Cut(f, ":")
			x := xform.Field{Path: path, Kind: kind}
			if kind != xform.KindGroup && kind != xform.KindRepeat {
				x.Kind, x.Type = xform.KindValue, kind
			}
			out.Fields = append(out.Fields, x)
		}
		return out
	}
	for _, c := range []struct {
		name     string
		versions []*xform.Schema
		want     string
	}{
		{"question to repeat", []*xform.Schema{version("a:int", "who:repeat", "who/x:int", "b:int"), version("a:int", "who:int", "b:int"), version("who:string")},
			"a:value:int who#:value:string who:repeat: who/x:value:int b:value:int"},
		{"repeat to question", []*xform.Schema{version("a:int", "who:string", "b:int"), version("a:int", "who:repeat", "who/x:int", "who/y:int", "b:int")},
			"a:value:int who#:value:string who:repeat: who/x:value:int who/y:value:int b:value:int"},
		{"there and back", []*xform.Schema{version("who:int"), version("who:group", "who/x:int"), version("who:decimal"), version("who:repeat", "who/x:string")},
			"who#:value:decimal who:repeat: who/x:value:string"},
		{"inside a repeat", []*xform.Schema{version("kid:repeat", "kid/who:group", "kid/who/x:int"), version("kid:repeat", "kid/who:int")},
			"kid:repeat: kid/who#:value:int kid/who:group: kid/who/x:value:int"},
	} {
		var got []string
		for _, f := range data.Merge(c.versions).Fields {
			got = append(got, f.Path+":"+f.Kind+":"+f.Type)
		}
		want(t, c.name, strings.Join(got, " "), c.want)
	}
}

// Area codes often begin anew in every district. What a code stood for must not get lost when the
// next version has fewer places.
func TestMergeCodesWithSeveralMeanings(t *testing.T) {
	list := func(labels ...string) *xform.Schema {
		f := xform.Field{Path: "union", Kind: xform.KindValue, Type: "select1"}
		for _, l := range labels {
			code, name, _ := strings.Cut(l, " ")
			f.Choices = append(f.Choices, xform.Choice{Value: code, Label: xform.Text{"en": name}})
		}
		return &xform.Schema{Fields: []xform.Field{f}}
	}
	var got []string
	for _, c := range data.Merge([]*xform.Schema{list("1 Alpha", "3 New name"), list("1 Alpha", "1 Beta", "2 Gamma", "2 Delta", "3 Old name"), list("1 Beta", "1 Alpha", "4 East", "4 East")}).Fields[0].Choices {
		got = append(got, c.Value+" "+c.Label["en"])
	}
	want(t, "choices", strings.Join(got, ", "), "1 Alpha, 3 New name, 1 Beta, 2 Gamma, 2 Delta, 4 East")
}

// A village list can be part of the form, and many versions can follow. Every one of them is merged
// after a restart, while people wait.
func TestLongListsMergeQuickly(t *testing.T) {
	const villages, versions = 50_000, 5
	var all []*xform.Schema
	for v := range versions {
		choices := make([]xform.Choice, villages)
		for i := range choices {
			choices[i] = xform.Choice{Value: fmt.Sprintf("%d_%d", v*(i/(villages-1)), i), Label: xform.Text{"": "Village"}}
		}
		s := &xform.Schema{}
		for _, q := range []string{"home", "work", "birth"} {
			s.Fields = append(s.Fields, xform.Field{Path: q, Kind: xform.KindValue, Type: "select1", Choices: choices})
		}
		all = append(all, s)
	}
	began := time.Now()
	sh := data.Merge(all)
	if took := time.Since(began); took > testkit.Allowed(2*time.Second) {
		t.Errorf("merging took %v", took)
	}
	for _, f := range sh.Fields {
		want(t, f.Path, len(f.Choices), villages+versions-1)
	}
}

// People who open a form at the same time wait for one merge instead of making one each. The list is so
// long that a merge takes far longer than it takes everybody to ask for it.
func TestVersionsAreMergedOnce(t *testing.T) {
	each(t, "", func(w *world) {
		long := datatest.Household()
		long.Version = "2"
		village := xform.Field{Path: "village", Kind: xform.KindValue, Type: "select1"}
		for i := range 50_000 {
			village.Choices = append(village.Choices, xform.Choice{Value: fmt.Sprint(i), Label: xform.Text{"": "Village"}})
		}
		long.Fields = append(long.Fields, village)
		datatest.Version(w.t, w.s, w.form, long)
		got := make([]*data.Shape, 8)
		var g sync.WaitGroup
		start := make(chan struct{})
		for i := range got {
			g.Go(func() {
				<-start
				if err := w.s.DB.Read(ctx, func(t *store.Tx) (err error) {
					got[i], err = w.svc.Shape(t, w.form.ID)
					return err
				}); err != nil {
					w.t.Error(err)
				}
			})
		}
		close(start)
		g.Wait()
		if slices.ContainsFunc(got, func(sh *data.Shape) bool { return sh == nil || sh != got[0] }) {
			w.t.Error("the same versions were merged more than once")
		}
	})
}

func TestVersionsSideBySide(t *testing.T) {
	each(t, "", func(w *world) {
		w.fill()
		w.clk.Add(time.Hour)
		next := datatest.Household()
		next.Version = "2"
		next.Fields = append(next.Fields[:1:1], xform.Field{Path: "phone", Kind: xform.KindValue, Type: "string"})
		w.version, w.schema = datatest.Version(w.t, w.s, w.form, next), next
		w.send(w.collector, rec("uuid:new", "", `{"phone":"01700 000000"}`), "accepted")
		p := w.list(w.manager, data.RecordQuery{Sort: "phone", Fields: []string{"phone", "name"}})
		want(w.t, "old and new questions", say(instances(p), store.JSON(p.Rows[0].Values), store.JSON(p.Rows[1].Values)), `newabcd {"phone":"01700 000000"} {"name":"Rina"}`)
	})
}

// Lists, sums and exports of many records are read in parts. Whoever loses the right gets no more.
func TestEachPartIsChecked(t *testing.T) {
	each(t, "", func(w *world) {
		w.fill()
		parts, gone := 0, errors.New("no longer allowed")
		ctx := store.Checked(ctx, func(*store.Tx) error {
			if parts++; parts == 2 {
				return gone
			}
			return nil
		})
		got := 0
		err := w.svc.Each(ctx, store.SubmissionQuery{Form: w.form.ID, Scopes: []authz.Scope{w.scope(w.manager, authz.SubmissionRead)}}, func(rows []store.SubmissionRow) error {
			got += len(rows)
			return nil
		})
		if !errors.Is(err, gone) || got == 0 {
			w.t.Errorf("%d records, then %v", got, err)
		}
	})
}

// twoShapes sends record a to a version in which who and place are questions and kids is a repeat,
// and record b to one where it is the other way round.
func (w *world) twoShapes() (a, b string) {
	w.t.Helper()
	version := func(name string, fields ...string) {
		w.schema = &xform.Schema{ID: "household", Version: name}
		for _, f := range fields {
			path, kind, _ := strings.Cut(f, ":")
			x := xform.Field{Path: path, Kind: kind}
			if kind != xform.KindGroup && kind != xform.KindRepeat {
				x.Kind, x.Type = xform.KindValue, kind
			}
			w.schema.Fields = append(w.schema.Fields, x)
		}
		w.version = datatest.Version(w.t, w.s, w.form, w.schema)
		w.clk.Add(time.Hour)
	}
	version("2", "who:string", "kids:repeat", "kids/age:int", "place:geopoint", "tree:repeat", "tree/size:int")
	a = w.send(w.collector, rec("uuid:a", "", `{"who":"Rina","kids":[{"age":3},{"age":5}],"place":{"lat":25.5,"lon":89.5},"tree":[{"size":7},{"size":9}]}`), "accepted")
	version("3", "who:repeat", "who/name:string", "kids:select", "place:group", "place/lat:string", "tree:repeat", "tree/size:group", "tree/size/tall:int")
	b = w.send(w.collector, rec("uuid:b", "", `{"who":[{"name":"Karim"}],"kids":["none","all"],"place":{"lat":"north"},"tree":[{"size":{"tall":7}}]}`), "accepted")
	return a, b
}

func TestFindQuestionsThatBecameGroups(t *testing.T) {
	each(t, "", func(w *world) {
		w.twoShapes()
		for _, c := range []struct{ filter, want string }{
			{`{"field":"who#","op":"filled"}`, "a"},
			{`{"field":"who#","op":"eq","value":"Rina"}`, "a"},
			{`{"field":"who#","op":"ne","value":"Rina"}`, "b"},
			{`{"field":"who#","op":"contains","value":"kar"}`, ""},
			{`{"field":"who","op":"filled"}`, "b"},
			{`{"field":"who","op":"empty"}`, "a"},
			{`{"field":"who/name","op":"eq","value":"Karim"}`, "b"},
			{`{"field":"kids#","op":"eq","value":"none"}`, "b"},
			{`{"field":"kids","op":"filled"}`, "a"},
			{`{"field":"kids/age","op":"gt","value":"4"}`, "a"},
			{`{"field":"place#","op":"filled"}`, "a"},
			{`{"field":"place/lat","op":"filled"}`, "b"},
			{`{"field":"tree/size#","op":"eq","value":"7"}`, "a"},
			{`{"field":"tree/size/tall","op":"eq","value":"7"}`, "b"},
		} {
			var f data.RecordFilter
			if err := json.Unmarshal([]byte(c.filter), &f); err != nil {
				w.t.Fatal(err)
			}
			want(w.t, c.filter, instances(w.list(w.manager, data.RecordQuery{RecordSelection: data.RecordSelection{Where: &f}})), c.want)
		}
		want(w.t, "sorted by who", instances(w.list(w.manager, data.RecordQuery{Sort: "who#"})), "ab")
		page := w.list(w.manager, data.RecordQuery{Sort: "kids#", Fields: []string{"who", "who#", "kids", "kids#", "place#", "place/lat"}})
		want(w.t, "sorted by kids", instances(page), "ba")
		want(w.t, "answers of b", store.JSON(page.Rows[0].Values), `{"kids#":["none","all"],"place/lat":"north","who":1}`)
		want(w.t, "answers of a", store.JSON(page.Rows[1].Values), `{"kids":2,"place#":{"lat":25.5,"lon":89.5},"who#":"Rina"}`)

		sum, err := w.svc.Summarise(ctx, w.scope(w.manager, authz.SubmissionSummary), w.form.ID, data.SummaryQuery{Questions: []string{"who#", "who/name", "kids#", "kids/age", "tree/size#", "tree/size/tall"}})
		if err != nil {
			w.t.Fatal(err)
		}
		var answered []string
		for _, q := range sum.Questions {
			answered = append(answered, fmt.Sprint(q.Path, " ", q.Answered))
		}
		want(w.t, "answered", strings.Join(answered, ", "), "who# 1, who/name 1, kids# 1, kids/age 2, tree/size# 2, tree/size/tall 1")
		points, _, err := w.svc.Points(ctx, w.scope(w.manager, authz.SubmissionRead), w.form.ID, data.RecordSelection{}, "place#")
		if err != nil || len(points) != 1 || points[0].Lat != 25.5 {
			w.t.Errorf("points: %+v %v", points, err)
		}
	})
}

func TestHistoryWhereAQuestionBecameAGroup(t *testing.T) {
	each(t, `{"allow_edit_sent":true}`, func(w *world) {
		a, _ := w.twoShapes()
		w.send(w.collector, rec("uuid:c", "uuid:a", `{"who":[{"name":"Rina"}],"kids":["all"],"tree":[{"size":{"tall":9}}]}`), "accepted")
		now := w.get(a)
		want(w.t, "now", string(now.Data), `{"kids#":["all"],"tree":[{"size":{"tall":9}}],"who":[{"name":"Rina"}]}`)
		before, err := w.svc.GetRevision(ctx, w.scope(w.manager, authz.SubmissionRead), a, 1)
		if err != nil {
			w.t.Fatal(err)
		}
		want(w.t, "before", string(before.Data), `{"kids":[{"age":3},{"age":5}],"place#":{"lat":25.5,"lon":89.5},"tree":[{"size#":7},{"size#":9}],"who#":"Rina"}`)
		var got []string
		for _, d := range now.Revisions[0].Differences {
			got = append(got, fmt.Sprintf("%s %s %s>%s", d.Path, d.At, d.From, d.To))
		}
		want(w.t, "differences", strings.Join(got, "\n"), `who# who# "Rina">null
who/name who[1]/name null>"Rina"
kids# kids# null>["all"]
kids/age kids[1]/age 3>null
kids/age kids[2]/age 5>null
place# place# {"lat":25.5,"lon":89.5}>null
tree/size# tree[1]/size# 7>null
tree/size# tree[2]/size# 9>null
tree/size/tall tree[1]/size/tall null>9`)
	})
}
