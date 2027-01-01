// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

// The limit for a search counts letters, so it is the same for every script: a Bangla letter is three bytes long.
func TestSearchForALongName(t *testing.T) {
	each(t, func(p *place) {
		for _, letter := range []string{"a", "ক"} {
			name := strings.Repeat(letter, 200)
			_, err := p.CreateRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, RowNew{Label: name}, "")
			p.must(err)
			if got := p.rows(p.manager, Query{Text: name}); len(got) != 1 {
				t.Errorf("200 times %s finds %d rows", letter, len(got))
			}
			p.read(func(tx *store.Tx) error {
				_, _, err := p.Rows(tx, p.may(p.manager, authz.ListRead), p.list.ID, Query{Text: name + letter})
				p.refused(err, Refused{"q", "text_invalid"})
				return nil
			})
		}
	})
}

func TestRowsByHand(t *testing.T) {
	each(t, func(p *place) {
		edit := p.may(p.manager, authz.ListEdit)
		for _, c := range []struct {
			in   RowNew
			want error
		}{
			{RowNew{Label: " "}, Refused{"label", "label_missing"}},
			{RowNew{Label: strings.Repeat("a", MaxLabel+1)}, Refused{"label", "label_too_long"}},
			{RowNew{Label: "a\x00"}, Refused{"label", "text_invalid"}},
			{RowNew{Label: "a", ID: "7"}, Refused{"id", "id_invalid"}},
			{RowNew{Label: "a", Data: vals{"colour": "red"}}, Refused{"data.colour", "property_unknown"}},
			{RowNew{Label: "a", Data: vals{"size": "\xff"}}, Refused{"data.size", "text_invalid"}},
			{RowNew{Label: "a", Data: vals{"size": strings.Repeat("a", MaxRow)}}, Refused{"data", "row_too_large"}},
			{RowNew{Label: "a", Owner: "me"}, Refused{"owner", "person_invalid"}},
			{RowNew{Label: "a", Owner: id.New()}, Refused{"owner", "person_invalid"}},
		} {
			_, err := p.CreateRow(ctx, edit, p.list.ID, c.in, "")
			p.refused(err, c.want)
		}
		row, err := p.CreateRow(ctx, edit, p.list.ID, RowNew{ID: "UUID:" + strings.ToUpper(id.Random()), Label: "Rina", Data: vals{"size": "4", "phone": ""}, Owner: p.manager.Account}, "")
		p.must(err)
		if row.OwnerName != "Mita Roy" || row.CreatedAt != p.clock.Now().UnixMilli() {
			t.Errorf("%+v", row)
		}
		_, err = p.CreateRow(ctx, edit, p.list.ID, RowNew{ID: row.ID, Label: "Again"}, "")
		p.refused(err, ErrRowExists)

		label := "Rina Das"
		_, err = p.ChangeRow(ctx, edit, p.list.ID, row.ID, RowChange{Version: 2, Label: &label}, "")
		p.refused(err, ErrRowChanged)
		row, err = p.ChangeRow(ctx, edit, p.list.ID, row.ID, RowChange{Version: 1, Label: &label, Data: vals{"size": "", "village": "Hat"}}, "")
		p.must(err)
		if row.Label != label || row.Version != 2 {
			t.Errorf("%+v", row)
		}
		p.is(row.ID, 2, false, vals{"village": "Hat"})
		// Saving without a change makes no version.
		_, err = p.ChangeRow(ctx, edit, p.list.ID, row.ID, RowChange{Version: 2, Label: &label, Data: vals{"village": "Hat"}}, "")
		p.must(err)
		p.is(row.ID, 2, false, vals{"village": "Hat"})

		p.must(p.DeleteRow(ctx, edit, p.list.ID, row.ID, ""))
		p.refused(p.DeleteRow(ctx, edit, p.list.ID, row.ID, ""), ErrRowDeleted)
		_, err = p.ChangeRow(ctx, edit, p.list.ID, row.ID, RowChange{Version: 3}, "")
		p.refused(err, ErrRowDeleted)
		if len(p.rows(p.manager, Query{})) != 0 || len(p.rows(p.manager, Query{Deleted: true})) != 1 {
			t.Error("a deleted row is in the wrong place")
		}
		for range 2 { // restoring twice is harmless
			_, err = p.RestoreRow(ctx, edit, p.list.ID, row.ID, "")
			p.must(err)
		}
		p.is(row.ID, 4, false, vals{"village": "Hat"})
		var actions []string
		for _, h := range p.history(row.ID) {
			actions = append(actions, h.Action)
			if h.Source != "person" || h.Name != "Mita Roy" {
				t.Errorf("%+v", h)
			}
		}
		if !slices.Equal(actions, []string{"restore", "delete", "update", "create"}) {
			t.Error(actions)
		}

		other := p.newList("clinics", store.ListSettings{})
		_, err = p.ChangeRow(ctx, edit, other.ID, row.ID, RowChange{Version: 4, Label: &label}, "")
		p.refused(err, store.ErrNotFound)
	})
}

// Of several people who save at the same moment, one wins and the others hear about it.
func TestSavingAtTheSameTime(t *testing.T) {
	each(t, func(p *place) {
		row := p.add("Rina", nil, "").ID
		var wg sync.WaitGroup
		results := make([]error, 6)
		for i := range results {
			wg.Go(func() {
				_, results[i] = p.ChangeRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, row, RowChange{Version: 1, Data: vals{"size": strconv.Itoa(i + 1)}}, "")
			})
		}
		wg.Wait()
		won := 0
		for _, err := range results {
			if err == nil {
				won++
			} else {
				p.refused(err, ErrRowChanged)
			}
		}
		if won != 1 || p.get(row).Version != 2 {
			t.Errorf("%d saved", won)
		}
	})
}

func TestFindingRows(t *testing.T) {
	each(t, func(p *place) {
		kamal := p.person("Kamal", "collector", authz.Rows{Kind: "own"}, nil)
		p.add("রিনা দাস", vals{"village": "চর ১২", "size": "4"}, kamal.Account)
		p.clock.Add(time.Second)
		p.add("Salma 100%", vals{"village": "Hat_Bazar", "size": "4"}, "")
		p.clock.Add(time.Second)
		salma := p.add("salma Begum", vals{"village": "HatXBazar", "size": "5"}, "")
		p.clock.Add(time.Second)
		long := p.add("Long", vals{"village": strings.Repeat("ক ", 3000) + "needle"}, "")

		for _, c := range []struct {
			q    Query
			want []string
		}{
			{Query{}, []string{"Long", "Salma 100%", "salma Begum", "রিনা দাস"}},
			{Query{Newest: true}, []string{"Long", "salma Begum", "Salma 100%", "রিনা দাস"}},
			{Query{Text: "SALMA"}, []string{"Salma 100%", "salma Begum"}},
			{Query{Text: "begum salma"}, []string{"salma Begum"}},
			{Query{Text: "100%"}, []string{"Salma 100%"}},
			{Query{Text: "t_b"}, []string{"Salma 100%"}},
			{Query{Text: "দাস 12"}, []string{"রিনা দাস"}},
			{Query{Text: "needle"}, []string{"Long"}},
			{Query{Text: "nothing"}, []string{}},
			{Query{Text: "uuid:" + salma.ID}, []string{"salma Begum"}},
			{Query{Text: id.Random()}, []string{}},
			{Query{Values: vals{"size": "4"}}, []string{"Salma 100%", "রিনা দাস"}},
			{Query{Values: vals{"village": "চর ১২"}}, []string{"রিনা দাস"}},
			{Query{Values: vals{"village": "চর 12"}}, []string{}},
			{Query{Values: vals{"village": "Hat_Bazar"}}, []string{"Salma 100%"}},
			{Query{Values: vals{"village": long.Data["village"]}}, []string{"Long"}},
			{Query{Values: vals{"size": ""}}, []string{"Long"}},
			{Query{Values: vals{"size": "4"}, Text: "salma"}, []string{"Salma 100%"}},
			{Query{Owner: kamal.Account}, []string{"রিনা দাস"}},
			{Query{Owner: "none", Text: "salma"}, []string{"Salma 100%", "salma Begum"}},
		} {
			if got := p.rows(p.manager, c.q); !slices.Equal(got, c.want) {
				t.Errorf("%.80v: %q, want %q", c.q, got, c.want)
			}
		}
		for _, q := range []Query{{Values: vals{"colour": "red"}}, {Text: "a\x00"}, {Text: strings.Repeat("a ", 9)}, {After: "!"}, {After: "e30"}, {Owner: "\x00"}} {
			err := p.Site.DB.Read(ctx, func(t *store.Tx) error {
				_, _, err := p.Rows(t, p.may(p.manager, authz.ListRead), p.list.ID, q)
				return err
			})
			if _, ok := err.(Refused); !ok {
				t.Errorf("%v: %v", q, err)
			}
		}
	})
}

func TestPagesAreComplete(t *testing.T) {
	each(t, func(p *place) {
		// Several rows have the same label and the same time.
		for i := range 23 {
			p.add("Row "+strconv.Itoa(i%4), vals{"size": strconv.Itoa(i)}, "")
		}
		for _, newest := range []bool{false, true} {
			seen := map[string]bool{}
			after, pages := "", 0
			for {
				var rows []store.Entity
				var next string
				p.read(func(t *store.Tx) (err error) {
					rows, next, err = p.Rows(t, p.may(p.manager, authz.ListRead), p.list.ID, Query{Newest: newest, After: after, Limit: 5})
					return err
				})
				for _, e := range rows {
					if seen[e.ID] {
						t.Error("a row is on two pages")
					}
					seen[e.ID] = true
				}
				pages++
				if after = next; after == "" {
					break
				}
			}
			if len(seen) != 23 || pages != 5 {
				t.Errorf("%d rows on %d pages", len(seen), pages)
			}
		}
	})
}

func TestLimitedRolesSeeTheirRows(t *testing.T) {
	each(t, func(p *place) {
		own := p.person("Kamal", "data-manager", authz.Rows{Kind: "own"}, nil)
		match := p.person("Nila", "data-manager", authz.Rows{Kind: "match", Field: "village", Property: "area"}, vals{"area": "Hat"})
		blank := p.person("Tuli", "data-manager", authz.Rows{Kind: "match", Field: "village", Property: "area"}, nil)
		mine := p.add("Mine", vals{"village": "Char"}, own.Account)
		hat := p.add("Hat", vals{"village": "Hat"}, "")
		p.add("Neither", nil, "")

		for name, c := range map[string]struct {
			who  authz.Principal
			want []string
		}{"own": {own, []string{"Mine"}}, "match": {match, []string{"Hat"}}, "blank": {blank, []string{}}} {
			if got := p.rows(c.who, Query{}); !slices.Equal(got, c.want) {
				t.Errorf("%s sees %q", name, got)
			}
			if got := p.rows(c.who, Query{Text: "neither"}); len(got) != 0 {
				t.Errorf("%s finds %q", name, got)
			}
		}
		if got := p.rows(match, Query{Text: mine.ID}); len(got) != 0 {
			t.Error("a row is found by its ID in spite of the limit")
		}

		edit := p.may(own, authz.ListEdit)
		_, err := p.ChangeRow(ctx, edit, p.list.ID, hat.ID, RowChange{Version: 1, Data: vals{"size": "1"}}, "")
		p.refused(err, store.ErrNotFound)
		p.refused(p.DeleteRow(ctx, edit, p.list.ID, hat.ID, ""), store.ErrNotFound)
		_, err = p.RestoreRow(ctx, edit, p.list.ID, hat.ID, "")
		p.refused(err, store.ErrNotFound)
		p.read(func(t *store.Tx) error {
			_, _, err := p.History(t, p.may(own, authz.ListRead), p.list.ID, hat.ID, 0)
			p.refused(err, store.ErrNotFound)
			return nil
		})
		n, err := p.Assign(ctx, edit, p.list.ID, []string{hat.ID}, own.Account, "")
		if n != 0 || err != nil {
			t.Error("a row was taken that this person may not see")
		}

		// What they add stays in their sight, and they cannot push a row out of it.
		e, err := p.CreateRow(ctx, edit, p.list.ID, RowNew{Label: "New"}, "")
		p.must(err)
		if e.Owner != own.Account {
			t.Error("the row has no owner")
		}
		_, err = p.CreateRow(ctx, edit, p.list.ID, RowNew{Label: "New", Owner: match.Account}, "")
		p.refused(err, ErrOutsideRows)
		_, err = p.Assign(ctx, edit, p.list.ID, []string{mine.ID}, "", "")
		p.refused(err, ErrOutsideRows)
		edit = p.may(match, authz.ListEdit)
		_, err = p.CreateRow(ctx, edit, p.list.ID, RowNew{Label: "New", Data: vals{"village": "Char"}}, "")
		p.refused(err, ErrOutsideRows)
		_, err = p.ChangeRow(ctx, edit, p.list.ID, hat.ID, RowChange{Version: 1, Data: vals{"village": "Char"}}, "")
		p.refused(err, ErrOutsideRows)
		_, err = p.ChangeRow(ctx, edit, p.list.ID, hat.ID, RowChange{Version: 1, Data: vals{"size": "2"}}, "")
		p.must(err)
	})
}

// The letter য় can be typed as one character or as two, and nobody sees the difference. One is what is kept.
const (
	oneSign  = "ম\u09dfমনসিংহ"
	twoSigns = "ম\u09af\u09bcমনসিংহ"
)

// old puts a row into the list as a server did that kept text the way it was typed.
func (p *place) old(label string, data vals) store.Entity {
	p.Helper()
	row := id.New()
	p.write(func(t *store.Tx) error {
		return t.SaveEntities(p.list, []store.EntityWrite{p.next(0, store.Entity{ID: row, Label: label, Data: data}, store.EntityVersion{Action: "create", Source: "person"})})
	})
	return p.get(row)
}

// Whoever asks for a word, or whose role is limited to it, gets the rows with it, also those from before
// the server brought text into one spelling.
func TestOneWordTypedInTwoWaysLimitsToTheSameRows(t *testing.T) {
	each(t, func(p *place) {
		p.form("visit", "project", "[]", p.list.ID)
		moves := []store.Entity{p.old("One", vals{"village": oneSign}), p.old("Two", vals{"village": twoSigns})}
		p.add("Elsewhere", vals{"village": "রংপুর"}, "")
		want := []string{"One", "Two"}
		for _, typed := range []string{oneSign, twoSigns} {
			if got := p.rows(p.manager, Query{Values: vals{"village": typed}}); !slices.Equal(got, want) {
				t.Errorf("the filter for %+q finds %q", typed, got)
			}
			limited := p.person("Limited", "data-manager", authz.Rows{Kind: "match", Field: "village", Property: "area"}, vals{"area": typed})
			if got := p.rows(limited, Query{}); !slices.Equal(got, want) {
				t.Errorf("a role for %+q shows %q", typed, got)
			}
			if got := p.deviceSees(limited, p.list.ID); !slices.Equal(got, want) {
				t.Errorf("a phone with a role for %+q gets %q", typed, got)
			}
		}

		p.set(store.ListSettings{Access: "match", Property: "village", PersonProperty: "area"})
		for _, typed := range []string{oneSign, twoSigns} {
			who := p.person("Collector", "collector", authz.Rows{Kind: "own"}, vals{"area": typed})
			if got := p.deviceSees(who, p.list.ID); !slices.Equal(got, want) {
				t.Errorf("a phone of %+q gets %q from the list", typed, got)
			}
			if got := p.rows(p.manager, Query{Values: vals{"village": typed}}); !slices.Equal(got, want) {
				t.Errorf("the filter for %+q finds %q in the column that decides", typed, got)
			}
		}

		// A phone that had the rows hears that they are gone.
		who := p.person("Collector", "collector", authz.Rows{Kind: "own"}, vals{"area": oneSign})
		for _, row := range moves {
			_, err := p.ChangeRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, row.ID, RowChange{Version: 1, Data: vals{"village": "রংপুর"}}, "")
			p.must(err)
			p.read(func(t *store.Tx) error {
				got, err := p.RowsForDevice(t, who, []string{row.Key})
				if item, told := got[row.Key]; !told || item != nil {
					p.Errorf("the phone hears %s, %v of %s", item, told, row.Label)
				}
				return err
			})
		}
	})
}

// Forms compare letter for letter, so a list holds one spelling, whoever writes to it and however they type.
func TestRowsHoldOneSpelling(t *testing.T) {
	const property, typedProperty = "এলাকা\u09df", "এলাকা\u09af\u09bc"
	each(t, func(p *place) {
		edit, manage := p.may(p.manager, authz.ListEdit), p.may(p.manager, authz.ListManage)
		p.list = p.newList("গ্রাম\u09af\u09bc", store.ListSettings{Access: "match", Property: typedProperty, PersonProperty: typedProperty}, typedProperty, "geometry")
		p.must(p.AddProperties(ctx, manage, p.list.ID, []string{"size", typedProperty}, ""))
		p.read(func(t *store.Tx) (err error) {
			p.list, err = t.List(p.list.ID)
			return err
		})
		if rules, err := p.list.Rules(); err != nil || p.list.Name != "গ্রাম\u09df" || !slices.Equal(p.list.Properties, []string{property, "geometry", "size"}) || rules.Property != property || rules.PersonProperty != property {
			t.Errorf("the list is %+q, %+q, %+v, %v", p.list.Name, p.list.Properties, rules, err)
		}

		typed, want := vals{typedProperty: twoSigns}, vals{property: oneSign}
		holds := func(how, row string, want vals) {
			t.Helper()
			if e := p.get(row); e.Label != oneSign || !maps.Equal(e.Data, want) {
				t.Errorf("%s: %+q, %+q", how, e.Label, e.Data)
			}
		}
		holds("typed", p.add(twoSigns, typed, "").ID, want)
		label, row := twoSigns, p.add("Rina", nil, "")
		_, err := p.ChangeRow(ctx, edit, p.list.ID, row.ID, RowChange{Version: 1, Label: &label, Data: typed}, "")
		p.must(err)
		holds("changed", row.ID, want)

		csv, geo := id.Random(), id.Random()
		p.imports("__id,label,"+typedProperty+"\n"+csv+","+twoSigns+","+twoSigns+"\n", ImportOptions{}, "1: 1+ 0~ 0= 0!")
		holds("from a table", csv, want)
		p.imports("__id,who,where\n"+csv+","+twoSigns+","+twoSigns+"\n", ImportOptions{Columns: map[int]string{1: "label", 2: typedProperty}}, "1: 0+ 0~ 1= 0!")
		p.imports(`{"features":[{"id":"`+geo+`","properties":{"label":"`+twoSigns+`","`+typedProperty+`":"`+twoSigns+`"}}]}`, ImportOptions{Format: "geojson"}, "1: 1+ 0~ 0= 0!")
		holds("from a map", geo, want)

		made := create(id.Random(), twoSigns, vals{property: twoSigns})
		made.List = p.list.Name
		p.problems(p.send("phone", made))
		holds("from a record", made.ID, want)
		changes := update(made.ID, 1, vals{property: "রংপুর", "size": twoSigns})
		changes.List = p.list.Name
		p.problems(p.send("phone", changes))
		holds("from another record", made.ID, vals{property: "রংপুর", "size": oneSign})

		waits := update(id.Random(), 1, vals{property: twoSigns})
		waits.List = p.list.Name
		p.problems(p.send("phone", waits))
		_, err = p.ApplyHeld(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, p.held()[0].ID, twoSigns, "")
		p.must(err)
		holds("named by a person", waits.ID, want)

		if got := p.rows(p.manager, Query{Values: vals{typedProperty: twoSigns}}); len(got) != 5 {
			t.Errorf("the filter finds %+q", got)
		}
		p.set(store.ListSettings{})
		p.must(p.RemoveProperty(ctx, manage, p.list.ID, typedProperty, true, ""))
	})
}

// A form sends back what the phone showed. That is no change, however the row was written before.
func TestARecordComparesHoweverAWordWasTyped(t *testing.T) {
	each(t, func(p *place) {
		row := p.old(oneSign, vals{"village": oneSign})
		_, err := p.ChangeRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, row.ID, RowChange{Version: 1, Data: vals{"village": "রংপুর"}}, "")
		p.must(err)
		visit := update(row.ID, 1, vals{"village": oneSign, "size": "5"})
		visit.Label = oneSign
		p.problems(p.send("phone", visit))
		p.is(row.ID, 3, false, vals{"village": "রংপুর", "size": "5"})
	})
}

func TestAssigning(t *testing.T) {
	each(t, func(p *place) {
		edit := p.may(p.manager, authz.ListEdit)
		kamal := p.person("Kamal", "collector", authz.Rows{Kind: "own"}, nil)
		a, b, gone := p.add("A", nil, ""), p.add("B", nil, kamal.Account), p.add("C", nil, "")
		p.must(p.DeleteRow(ctx, edit, p.list.ID, gone.ID, ""))
		n, err := p.Assign(ctx, edit, p.list.ID, []string{a.ID, a.ID, b.ID, gone.ID, id.New(), "x"}, kamal.Account, "")
		p.must(err)
		if e := p.get(a.ID); n != 1 || e.Owner != kamal.Account || e.Version != 2 {
			t.Errorf("%d, %+v", n, e)
		}
		if h := p.history(a.ID)[0]; h.Action != "assign" || h.OwnerName != "Kamal" {
			t.Errorf("%+v", h)
		}
		n, err = p.Assign(ctx, edit, p.list.ID, []string{a.ID, b.ID}, "", "")
		p.must(err)
		if n != 2 || p.get(b.ID).Owner != "" {
			t.Errorf("%d changed hands", n)
		}
		_, stranger := outsider(p)
		_, err = p.Assign(ctx, edit, p.list.ID, []string{a.ID}, stranger, "")
		p.refused(err, Refused{"owner", "person_invalid"})
		_, err = p.Assign(ctx, edit, p.list.ID, make([]string, MaxAssign+1), "", "")
		p.refused(err, Refused{"rows", "count"})
		_, err = p.Assign(ctx, edit, p.list.ID, nil, "", "")
		p.refused(err, Refused{"rows", "count"})
	})
}

// A person's change and a record that did not know of it are merged like two records.
func TestRecordAfterPerson(t *testing.T) {
	each(t, func(p *place) {
		row := p.add("Rina", vals{"size": "4", "phone": "1"}, "")
		_, err := p.ChangeRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, row.ID, RowChange{Version: 1, Data: vals{"size": "5"}}, "")
		p.must(err)
		p.send("a", update(row.ID, 1, vals{"size": "4", "phone": "2"}))
		p.is(row.ID, 3, false, vals{"size": "5", "phone": "2"})
	})
}
