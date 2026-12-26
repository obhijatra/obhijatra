// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"encoding/json"
	"slices"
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
			ids, err := t.EntityIDs(l, store.EveryRow(), "", 1000)
			if err != nil {
				return err
			}
			all = append(all, ids...)
		}
		batch, err := p.RowsForDevice(t, who, all)
		if err != nil {
			return err
		}
		for _, row := range all {
			_, ok, err := p.rowForDevice(t, who, row)
			if err != nil {
				return err
			}
			if _, inBatch := batch[row]; ok != inBatch || ok != slices.Contains(got, row) {
				p.Errorf("a row is pulled %v, is in a batch %v and in the full list %v", ok, inBatch, !ok)
			}
			if ok {
				e, err := t.EntityByID(row)
				if err != nil {
					return err
				}
				labels = append(labels, e.Label)
			}
		}
		return nil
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
		row := p.add("A", vals{"village": "Hat"}, kamal.Account).ID
		p.read(func(t *store.Tx) error {
			item, ok, err := p.rowForDevice(t, kamal, row)
			if want := `{"list":"` + p.list.ID + `","uuid":"` + row + `","label":"A","version":1,"owner":"` + kamal.Account + `","data":{"village":"Hat"}}`; !ok || string(item) != want {
				p.Errorf("%v %s", ok, item)
			}
			if err != nil {
				return err
			}
			_, ok, err = p.rowForDevice(t, kamal, id.New())
			if ok {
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

func (p *place) rowForDevice(t *store.Tx, who authz.Principal, row string) (json.RawMessage, bool, error) {
	rows, err := p.RowsForDevice(t, who, []string{row})
	data, ok := rows[row]
	return data, ok, err
}
