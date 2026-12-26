// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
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

// The letter য় can be typed as one character or as two, and nobody sees the difference. A list keeps what it
// was given, which can be a code that a form compares with; whoever asks for the word finds it either way.
func TestOneWordTypedInTwoWaysLimitsToTheSameRows(t *testing.T) {
	const one, two = "ম\u09dfমনসিংহ", "ম\u09af\u09bcমনসিংহ"
	each(t, func(p *place) {
		p.form("visit", "project", "[]", p.list.ID)
		p.add("One", vals{"village": one}, "")
		moves := p.add("Two", vals{"village": two}, "")
		p.add("Elsewhere", vals{"village": "রংপুর"}, "")
		want := []string{"One", "Two"}
		for _, typed := range []string{one, two} {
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
		for _, typed := range []string{one, two} {
			who := p.person("Collector", "collector", authz.Rows{Kind: "own"}, vals{"area": typed})
			if got := p.deviceSees(who, p.list.ID); !slices.Equal(got, want) {
				t.Errorf("a phone of %+q gets %q from the list", typed, got)
			}
			if got := p.rows(p.manager, Query{Values: vals{"village": typed}}); !slices.Equal(got, want) {
				t.Errorf("the filter for %+q finds %q in the column that decides", typed, got)
			}
		}
		if got := p.get(moves.ID).Data["village"]; got != two {
			t.Errorf("the list changed a value to %+q", got)
		}

		// A phone that had the row hears that it is gone.
		who := p.person("Collector", "collector", authz.Rows{Kind: "own"}, vals{"area": one})
		_, err := p.ChangeRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, moves.ID, RowChange{Version: 1, Data: vals{"village": "রংপুর"}}, "")
		p.must(err)
		p.read(func(t *store.Tx) error {
			got, err := p.RowsForDevice(t, who, []string{moves.Key})
			if item, told := got[moves.Key]; !told || item != nil {
				p.Errorf("the phone hears %s, %v", item, told)
			}
			return err
		})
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
