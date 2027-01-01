// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"encoding/csv"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

func TestNames(t *testing.T) {
	for name, want := range map[string]struct{ list, property bool }{
		"trees":                  {true, true},
		"_trees-2":               {true, true},
		"গ্রাম_১":                {true, true},
		"trees.2024":             {false, true},
		"a__b":                   {true, true},
		"__trees":                {false, false},
		"2trees":                 {false, false},
		"-trees":                 {false, false},
		"my trees":               {false, false},
		"a:b":                    {false, false},
		"a/b":                    {false, false},
		"":                       {false, false},
		"name":                   {true, false},
		"Label":                  {true, false},
		"a\x00":                  {false, false},
		"a\xff":                  {false, false},
		strings.Repeat("a", 100): {true, true},
		strings.Repeat("a", 101): {false, false},
	} {
		if err := CheckListName(name); (err == nil) != want.list {
			t.Errorf("list %q: %v", name, err)
		}
		if err := CheckPropertyName(name); (err == nil) != want.property {
			t.Errorf("property %q: %v", name, err)
		}
	}
}

func TestMakingLists(t *testing.T) {
	each(t, func(p *place) {
		manage := p.may(p.manager, authz.ListManage)
		for _, c := range []struct {
			in   ListNew
			want error
		}{
			{ListNew{Name: "a.b"}, Refused{"name", "list_name_invalid"}},
			{ListNew{Name: "Households"}, Refused{"name", "list_name_taken"}},
			{ListNew{Name: "x", Title: strings.Repeat("a", MaxTitle+1)}, Refused{"title", "title_invalid"}},
			{ListNew{Name: "x", Properties: []string{"Label"}}, Refused{"properties", "property_name_reserved"}},
			{ListNew{Name: "x", Properties: []string{"age", "Age"}}, Refused{"properties", "property_name_case"}},
			{ListNew{Name: "x", Settings: store.ListSettings{Access: "some"}}, Refused{"access", "choice"}},
			{ListNew{Name: "x", Settings: store.ListSettings{Conflicts: "oldest"}}, Refused{"conflicts", "choice"}},
			{ListNew{Name: "x", Settings: store.ListSettings{Access: "match", Property: "area", PersonProperty: "area"}}, Refused{"property", "property_unknown"}},
			{ListNew{Name: "x", Properties: []string{"area"}, Settings: store.ListSettings{Access: "match", Property: "area"}}, Refused{"person_property", "required"}},
			{ListNew{Name: "x", Settings: store.ListSettings{Access: "both", Property: "area", PersonProperty: "area"}}, Refused{"property", "property_unknown"}},
			{ListNew{Name: "x", Properties: []string{"area"}, Settings: store.ListSettings{Access: "both", Property: "area"}}, Refused{"person_property", "required"}},
		} {
			_, err := p.CreateList(ctx, manage, c.in, "")
			p.refused(err, c.want)
		}
		_, err := p.CreateList(ctx, authz.Scope{}, ListNew{Name: "x"}, "")
		p.refused(err, authz.ErrDenied)

		l := p.newList("wells", store.ListSettings{Access: "match", Property: "area", PersonProperty: " area "}, "area")
		rules, err := l.Rules()
		p.must(err)
		if l.Title != "wells" || rules != (store.ListSettings{Access: "match", Property: "area", PersonProperty: "area", Conflicts: "newest"}) {
			t.Errorf("%+v %+v", l, rules)
		}

		// The name is free again after the list is gone, and another project has its own names.
		p.must(p.DeleteList(ctx, manage, l.ID, ""))
		p.newList("wells", store.ListSettings{})
		p.refused(p.DeleteList(ctx, manage, l.ID, ""), store.ErrNotFound)
	})
}

func TestPublishingMakesLists(t *testing.T) {
	each(t, func(p *place) {
		ensure := func(name string, properties ...string) (l store.List, err error) {
			err = p.Site.DB.Write(ctx, func(t *store.Tx) error {
				l, err = p.EnsureList(t, p.manager, p.project, name, properties, "")
				return err
			})
			return l, err
		}
		l, err := ensure("wells", "depth", "owner_name")
		p.must(err)
		again, err := ensure("wells", "depth", "colour")
		p.must(err)
		if again.ID != l.ID || !slices.Equal(again.Properties, []string{"depth", "owner_name", "colour"}) {
			t.Errorf("%+v", again)
		}
		_, err = ensure("Wells")
		p.refused(err, Refused{"name", "list_name_taken"})
		_, err = ensure("wells", "Depth")
		p.refused(err, Refused{"properties", "property_name_case"})
		many := make([]string, MaxProperties+1)
		for i := range many {
			many[i] = "p" + strconv.Itoa(i)
		}
		_, err = ensure("wide", many...)
		p.refused(err, Refused{"properties", "too_many_properties"})
		_, err = ensure("wide", many[1:]...)
		p.must(err)
	})
}

func TestPropertiesComeAndGo(t *testing.T) {
	each(t, func(p *place) {
		manage := p.may(p.manager, authz.ListManage)
		full := p.add("Rina", vals{"village": "Char", "size": "4"}, "").ID
		remove := func(name string, confirmed bool) error {
			return p.RemoveProperty(ctx, manage, p.list.ID, name, confirmed, "")
		}
		p.refused(remove("colour", true), store.ErrNotFound)
		p.must(remove("phone", false)) // nobody uses it
		p.refused(remove("village", false), ErrPropertyInUse)
		p.must(remove("village", true))
		show := func() store.Entity {
			var e store.Entity
			p.read(func(t *store.Tx) (err error) {
				e, err = p.Row(t, p.may(p.manager, authz.ListRead), p.list.ID, full)
				return err
			})
			return e
		}
		if _, there := show().Data["village"]; there || len(p.rows(p.manager, Query{Text: "char"})) != 0 {
			t.Error("a value of a removed property is still there")
		}
		// A phone that has not heard yet still sends it.
		p.problems(p.send("a", update(full, 1, vals{"village": "Hat", "size": "5"})), "property_unknown:households")
		p.must(p.AddProperties(ctx, manage, p.list.ID, []string{"size", "village"}, ""))
		if show().Data["village"] != "Char" || show().Data["size"] != "5" || len(p.rows(p.manager, Query{Text: "char"})) != 1 {
			t.Errorf("the value did not come back: %+v", show())
		}

		p.set(store.ListSettings{Access: "match", Property: "village", PersonProperty: "village"})
		p.refused(remove("village", true), Refused{Code: "property_decides_access"})
	})
}

// Many rows are brought up to date with few statements, and each has to get what is its own.
func TestManyRowsFollowTheirList(t *testing.T) {
	each(t, func(p *place) {
		const rows = 1203 // more than two statements take
		long := strings.Repeat("গ্রাম ", 60)
		villages := []string{"Hat", "", "গ্রাম ৭", `O'Hara "x" \\ %_`, long + "1", long + "2"}
		var file strings.Builder
		w := csv.NewWriter(&file)
		p.must(w.Write([]string{"label", "village", "phone"}))
		for i := range rows {
			p.must(w.Write([]string{fmt.Sprint("Row ", i), villages[i%len(villages)], fmt.Sprintf("017%06d", i)}))
		}
		w.Flush()
		_, err := p.importFile(file.String(), ImportOptions{})
		p.must(err)
		count := func(may store.RowAccess, q store.EntityQuery) (n int) {
			p.read(func(t *store.Tx) error {
				l, err := t.List(p.list.ID)
				if err != nil {
					return err
				}
				return t.EachEntity(l, may, q, func(store.Entity, store.EntityCursor) error { n++; return nil })
			})
			return n
		}
		manage := p.may(p.manager, authz.ListManage)
		check := func(when string, phones int) {
			t.Helper()
			for i, v := range villages {
				want := (rows - i + len(villages) - 1) / len(villages)
				if v == "" {
					want = 0
				}
				if n := count(store.MatchingRows("village", v), store.EntityQuery{}); n != want {
					t.Errorf("%s: %d rows of village %d, want %d", when, n, i, want)
				}
			}
			if n := count(store.EveryRow(), store.EntityQuery{Words: []string{"0170"}}); n != phones {
				t.Errorf("%s: %d rows found by their phone, want %d", when, n, phones)
			}
		}
		check("new", rows)
		p.set(byArea)
		check("the village decides", rows)
		several := byArea
		several.Several = true
		p.set(several)
		check("there can be several villages", rows)
		for value, want := range map[string]int{"%_": rows / len(villages), "গ্রাম": rows/len(villages)*3 + 1, "O'Hara": rows / len(villages), "O'Har": 0} {
			if n := count(store.MatchingRows("village", value), store.EntityQuery{}); n != want {
				t.Errorf("%d rows have %q among others, want %d", n, value, want)
			}
		}
		p.set(store.ListSettings{Access: "match", Property: "phone", PersonProperty: "area"})
		if n := count(store.MatchingRows("phone", "017000007"), store.EntityQuery{}); n != 1 {
			t.Errorf("%d rows with one phone", n)
		}
		check("the phone decides", rows)
		p.set(store.ListSettings{})
		p.must(p.RemoveProperty(ctx, manage, p.list.ID, "phone", true, ""))
		check("without phones", 0)
		p.must(p.AddProperties(ctx, manage, p.list.ID, []string{"phone"}, ""))
		check("phones are back", rows)
	})
}

func TestListsInUse(t *testing.T) {
	each(t, func(p *place) {
		manage := p.may(p.manager, authz.ListManage)
		p.form("visit", "project", `[]`, p.list.ID)
		p.form("register", "project", `[{"list":"households","mode":"create","save_to":{"phone":"/data/phone","size":"/data/size"}},{"list":"others","save_to":{"x":"/data/x"}}]`)
		p.form("unrelated", "project", `null`)
		p.read(func(t *store.Tx) error {
			forms, err := p.UsedBy(t, p.list)
			if len(forms) != 2 || forms[0].Name != "register" || forms[0].Reads || !slices.Equal(forms[0].Writes, []string{"phone", "size"}) ||
				!forms[1].Reads || forms[1].Writes != nil {
				p.Errorf("%+v", forms)
			}
			return err
		})
		p.refused(p.DeleteList(ctx, manage, p.list.ID, ""), ErrListInUse)
		p.refused(p.RemoveProperty(ctx, manage, p.list.ID, "phone", false, ""), ErrPropertyInUse)
		p.must(p.RemoveProperty(ctx, manage, p.list.ID, "village", false, ""))
	})
}

// Someone who may see only some rows must not decide over all of them.
func TestLimitedRolesDoNotManage(t *testing.T) {
	each(t, func(p *place) {
		may := p.may(p.person("Kamal", "data-manager", authz.Rows{Kind: "own"}, nil), authz.ListManage)
		_, err := p.CreateList(ctx, may, ListNew{Name: "x"}, "")
		errs := []error{err,
			p.ChangeList(ctx, may, p.list.ID, "x", store.ListSettings{}, ""),
			p.AddProperties(ctx, may, p.list.ID, []string{"x"}, ""),
			p.RemoveProperty(ctx, may, p.list.ID, "size", true, ""),
			p.DeleteList(ctx, may, p.list.ID, ""),
			p.DropHeld(ctx, may, p.list.ID, id.New(), "")}
		_, err = p.ApplyHeld(ctx, may, p.list.ID, id.New(), "", "")
		errs = append(errs, err)
		_, err = p.Import(ctx, may, p.list.ID, strings.NewReader("label\nx"), ImportOptions{Format: "csv"}, "")
		errs = append(errs, err)
		p.read(func(t *store.Tx) error {
			_, _, err := p.Held(t, may, p.list.ID, "")
			errs = append(errs, err)
			return nil
		})
		for i, err := range errs {
			if !errors.Is(err, authz.ErrDenied) {
				t.Errorf("%d: %v", i, err)
			}
		}
	})
}
