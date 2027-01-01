// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// outsider is a data manager of another project.
func outsider(p *place) (authz.Principal, string) {
	p.Helper()
	a, who := testkit.Person(p.T, p.Site, "Out Sider", "data-manager", testkit.Project(p.T, p.Site, "Another"))
	return who, a.ID
}

// deviceSees checks that the three ways a device asks for rows agree, and returns the labels.
func (p *place) deviceSees(who authz.Principal, lists ...string) []string {
	p.Helper()
	labels := []string{}
	p.read(func(t *store.Tx) error {
		var got, all []string
		for after := ""; ; {
			page, err := p.RowsFor(t, who, lists, after, 2)
			if err != nil {
				return err
			}
			got = append(got, page...)
			if len(page) < 2 {
				break
			}
			after = page[len(page)-1]
		}
		for _, list := range lists {
			l, err := t.List(list)
			if err != nil {
				return err
			}
			keys, err := t.EntityKeys(l, store.EveryRow(), "", 1000)
			if err != nil {
				return err
			}
			all = append(all, keys...)
		}
		batch, err := p.RowsForDevice(t, who, all)
		if err != nil {
			return err
		}
		rows, err := t.EntitiesByKey(all)
		for _, key := range all {
			item, err := p.rowForDevice(t, who, key)
			if err != nil {
				return err
			}
			ok := item != nil
			if inBatch := batch[key] != nil; ok != inBatch || ok != slices.Contains(got, key) {
				p.Errorf("a row is pulled %v, is in a batch %v and in the full list %v", ok, inBatch, !ok)
			}
			if ok {
				labels = append(labels, rows[key].Label)
			}
		}
		return err
	})
	slices.Sort(labels)
	return labels
}

func TestWhatDevicesGet(t *testing.T) {
	each(t, func(p *place) {
		all := authz.Rows{Kind: "own"} // as collectors usually are: this limits the records they see
		kamal := p.person("Kamal", "collector", all, vals{"area": "Hat"})
		nila := p.person("Nila", "collector", all, nil)
		away, _ := outsider(p)
		p.add("A", vals{"village": "Hat"}, kamal.Account)
		p.add("B", vals{"village": "Hat"}, "")
		p.add("C", vals{"village": "Char"}, nila.Account)
		p.must(p.DeleteRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, p.add("D", vals{"village": "Hat"}, kamal.Account).ID, ""))
		second := p.newList("clinics", store.ListSettings{})
		_, err := p.CreateRow(ctx, p.may(p.manager, authz.ListEdit), second.ID, RowNew{Label: "Clinic"}, "")
		p.must(err)

		sees := func(who authz.Principal, want ...string) {
			t.Helper()
			if got := p.deviceSees(who, p.list.ID, second.ID); !slices.Equal(got, want) {
				t.Errorf("%s gets %q, want %q", who.Name, got, want)
			}
		}
		// No form uses the list yet.
		sees(kamal)
		sees(p.manager, "A", "B", "C", "Clinic")
		sees(away)

		visit := p.form("visit", "project", "[]", p.list.ID)
		sees(kamal, "A", "B", "C")
		sees(away)
		p.set(store.ListSettings{Access: "owner"})
		sees(kamal, "A")
		sees(nila, "C")
		sees(p.manager, "A", "B", "C", "Clinic")
		p.set(store.ListSettings{Access: "match", Property: "village", PersonProperty: "area"})
		sees(kamal, "A", "B")
		sees(nila) // has no area

		p.write(func(t *store.Tx) error {
			return t.MustChange(`UPDATE forms SET access = 'listed' WHERE id = ?`, visit)
		})
		sees(kamal)
		p.write(func(t *store.Tx) error {
			_, err := t.Exec(`INSERT INTO form_access (form_id, account_id) VALUES (?, ?)`, visit, kamal.Account)
			return err
		})
		sees(kamal, "A", "B")
		project := func(status string) {
			p.write(func(t *store.Tx) error {
				return t.MustChange(`UPDATE projects SET status = ? WHERE id = ?`, status, p.project)
			})
		}
		project("archived")
		sees(kamal)
		project("active")
		sees(kamal, "A", "B")
		p.write(func(t *store.Tx) error {
			return t.MustChange(`UPDATE forms SET status = 'closed' WHERE id = ?`, visit)
		})
		sees(kamal)
	})
}

// A row can be for one person by name and for others by a detail, and a column can name several teams.
func TestRowsForOnePersonAndForTeams(t *testing.T) {
	each(t, func(p *place) {
		own := authz.Rows{Kind: "own"}
		kamal := p.person("Kamal", "collector", own, vals{"team": "north"})
		nila := p.person("Nila", "collector", own, vals{"team": "south"})
		sumi := p.person("Sumi", "collector", own, nil)
		area := p.person("Tareq", "supervisor", authz.Rows{Kind: "match", Field: "village", Property: "team"}, vals{"team": "east"})
		p.form("visit", "project", "[]", p.list.ID)
		p.add("A", vals{"village": "north"}, nila.Account)
		p.add("B", vals{"village": "north south"}, "")
		c := p.add("C", vals{"village": "south east"}, sumi.Account).ID
		p.add("D", nil, "")

		sees := func(when string, want ...string) {
			t.Helper()
			for i, who := range []authz.Principal{kamal, nila, sumi, area} {
				if got := strings.Join(p.deviceSees(who, p.list.ID), ""); got != want[i] {
					t.Errorf("%s: %s gets %q, want %q", when, who.Name, got, want[i])
				}
			}
			if got := strings.Join(p.rows(area, Query{}), ""); got != want[3] {
				t.Errorf("%s: the website shows %q, want %q", when, got, want[3])
			}
		}
		both := store.ListSettings{Access: "both", Property: "village", PersonProperty: "team"}
		sees("everybody gets every row", "ABCD", "ABCD", "ABCD", "")
		p.set(both)
		sees("both rules", "A", "A", "C", "")
		both.Several = true
		p.set(both)
		sees("both rules and several teams", "AB", "ABC", "C", "C")
		// Rows that are made or changed from now on are found as well.
		p.add("E", vals{"village": "east north"}, "")
		_, err := p.ChangeRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, c, RowChange{Version: 1, Data: vals{"village": "north"}}, "")
		p.must(err)
		sees("after changes", "ABCE", "AB", "C", "E")
		_, err = p.Assign(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, []string{c}, nila.Account, "")
		p.must(err)
		sees("for somebody else", "ABCE", "ABC", "", "E")
		both.Access = "match"
		p.set(both)
		sees("only the teams", "ABCE", "B", "", "E")
		both.Several = false
		p.set(both)
		sees("one team for each row", "AC", "", "", "")
		p.set(store.ListSettings{Access: "owner", Property: "village", Several: true}) // what does not apply is not kept
		sees("only by name", "", "AC", "", "")
		both.Several = true
		p.set(both)
		sees("several teams again", "ABCE", "B", "", "E")
	})
}

// A row that somebody no longer gets is taken from their devices, and nobody else hears of it.
func TestRowsLeaveWithTheirTeam(t *testing.T) {
	each(t, func(p *place) {
		own := authz.Rows{Kind: "own"}
		kamal := p.person("Kamal", "collector", own, vals{"team": "north"})
		nila := p.person("Nila", "collector", own, vals{"team": "south"})
		sumi := p.person("Sumi", "collector", own, vals{"team": "nor"})
		p.form("visit", "project", "[]", p.list.ID)
		p.set(store.ListSettings{Access: "both", Property: "village", PersonProperty: "team", Several: true})
		row := p.add("A", vals{"village": "north south"}, "")
		hears := func(when string, want ...string) {
			t.Helper()
			for i, who := range []authz.Principal{kamal, nila, sumi} {
				got := "nothing"
				p.read(func(t *store.Tx) error {
					items, err := p.RowsForDevice(t, who, []string{row.Key})
					if item, ok := items[row.Key]; ok {
						if got = "has it"; item == nil {
							got = "loses it"
						}
					}
					return err
				})
				if got != want[i] {
					t.Errorf("%s: %s %s, want %s", when, who.Name, got, want[i])
				}
			}
		}
		hears("two teams", "has it", "has it", "nothing")
		_, err := p.ChangeRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, row.ID, RowChange{Version: 1, Data: vals{"village": "south"}}, "")
		p.must(err)
		hears("one team is taken out", "loses it", "has it", "nothing")
		_, err = p.Assign(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, []string{row.ID}, sumi.Account, "")
		p.must(err)
		hears("given to a person", "loses it", "has it", "has it")
		_, err = p.Assign(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, []string{row.ID}, "", "")
		p.must(err)
		hears("taken back", "loses it", "has it", "loses it")
	})
}

func TestListsForDevices(t *testing.T) {
	each(t, func(p *place) {
		kamal := p.person("Kamal", "collector", authz.Rows{Kind: "own"}, nil)
		second := p.newList("clinics", store.ListSettings{})
		visit := p.form("visit", "project", "[]", p.list.ID)
		p.read(func(t *store.Tx) error {
			for _, c := range []struct {
				who   authz.Principal
				forms []string
				want  []string
			}{
				{kamal, []string{visit}, []string{p.list.ID}},
				{kamal, nil, nil},
				{p.manager, []string{visit}, []string{p.list.ID, second.ID}},
			} {
				got, err := p.VisibleLists(t, c.who, c.forms)
				if err != nil {
					return err
				}
				slices.Sort(c.want)
				if !slices.Equal(got, c.want) {
					p.Errorf("%s: %v, want %v", c.who.Name, got, c.want)
				}
			}
			item, err := p.ListForDevice(t, second.ID)
			if want := `{"project":"` + p.project + `","name":"clinics","title":"clinics","properties":[]}`; string(item) != want {
				p.Errorf("%s", item)
			}
			return err
		})
		row := p.add("A", vals{"village": "Hat"}, kamal.Account)
		p.read(func(t *store.Tx) error {
			item, err := p.rowForDevice(t, kamal, row.Key)
			if want := `{"list":"` + p.list.ID + `","uuid":"` + row.ID + `","label":"A","version":1,"owner":"` + kamal.Account + `","at":` + strconv.FormatInt(row.UpdatedAt, 10) + `,"data":{"village":"Hat"}}`; string(item) != want {
				p.Errorf("%s", item)
			}
			if err != nil {
				return err
			}
			none, err := p.RowsForDevice(t, kamal, []string{id.New()})
			if len(none) > 0 {
				p.Error("a row that does not exist")
			}
			return err
		})
	})
}

// Every change that decides what a device has must reach it: as a change of the row, or by asking
// again for everything.
func TestDevicesHear(t *testing.T) {
	each(t, func(p *place) {
		type state struct{ seq, perm int64 }
		now := func() (s state) {
			p.read(func(t *store.Tx) error {
				if err := t.Row(`SELECT MAX(c.seq) FROM changes c WHERE c.kind IN ('list', 'entity')`, nil, &s.seq); err != nil {
					return err
				}
				return t.Row(`SELECT a.perm_version FROM accounts a WHERE a.id = ?`, []any{p.manager.Account}, &s.perm)
			})
			return s
		}
		edit, manage := p.may(p.manager, authz.ListEdit), p.may(p.manager, authz.ListManage)
		row := p.add("A", vals{"village": "Hat"}, "").ID
		for _, c := range []struct {
			name string
			perm bool
			do   func() error
		}{
			{"assign", false, func() error {
				_, err := p.Assign(ctx, edit, p.list.ID, []string{row}, p.manager.Account, "")
				return err
			}},
			{"delete", false, func() error { return p.DeleteRow(ctx, edit, p.list.ID, row, "") }},
			{"restore", false, func() error { _, err := p.RestoreRow(ctx, edit, p.list.ID, row, ""); return err }},
			{"title", false, func() error { return p.ChangeList(ctx, manage, p.list.ID, "Title", store.ListSettings{}, "") }},
			{"access", true, func() error {
				return p.ChangeList(ctx, manage, p.list.ID, "Title", store.ListSettings{Access: "owner"}, "")
			}},
			{"both rules", true, func() error {
				return p.ChangeList(ctx, manage, p.list.ID, "Title", store.ListSettings{Access: "both", Property: "phone", PersonProperty: "area"}, "")
			}},
			{"several values", true, func() error {
				return p.ChangeList(ctx, manage, p.list.ID, "Title", store.ListSettings{Access: "both", Property: "phone", PersonProperty: "area", Several: true}, "")
			}},
			{"nothing else", false, func() error {
				return p.ChangeList(ctx, manage, p.list.ID, "Title", store.ListSettings{Access: "both", Property: "phone", PersonProperty: "area", Several: true}, "")
			}},
			{"remove property", false, func() error { return p.RemoveProperty(ctx, manage, p.list.ID, "village", true, "") }},
			{"property comes back", true, func() error { return p.AddProperties(ctx, manage, p.list.ID, []string{"village"}, "") }},
			{"new property", false, func() error { return p.AddProperties(ctx, manage, p.list.ID, []string{"colour"}, "") }},
			{"delete list", true, func() error { return p.DeleteList(ctx, manage, p.list.ID, "") }},
		} {
			before := now()
			p.must(c.do())
			after := now()
			if after.seq <= before.seq || (after.perm > before.perm) != c.perm {
				t.Errorf("%s: %+v then %+v", c.name, before, after)
			}
		}
	})
}

func (p *place) rowForDevice(t *store.Tx, who authz.Principal, key string) (json.RawMessage, error) {
	rows, err := p.RowsForDevice(t, who, []string{key})
	return rows[key], err
}
