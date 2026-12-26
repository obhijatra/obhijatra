// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"maps"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

func create(row, label string, values map[string]string) xform.EntityChange {
	return xform.EntityChange{List: "households", ID: row, Create: true, Label: label, Values: values}
}

func update(row string, base int64, values map[string]string) xform.EntityChange {
	return xform.EntityChange{List: "households", ID: row, Update: true, Base: base, Values: values}
}

// offline makes a change one of several that a device made since it had version trunk from the server.
func offline(branch string, trunk int64, c xform.EntityChange) xform.EntityChange {
	c.Trunk, c.Branch = trunk, branch
	return c
}

type vals = map[string]string

func (p *place) is(row string, version int64, conflict bool, data vals) {
	p.Helper()
	e := p.get(row)
	if e.Version != version || e.Conflict != conflict || !maps.Equal(e.Data, data) {
		p.Errorf("version %d, conflict %v, %v; want %d, %v, %v", e.Version, e.Conflict, e.Data, version, conflict, data)
	}
}

func (p *place) problems(got []string, want ...string) {
	p.Helper()
	if !slices.Equal(got, want) {
		p.Errorf("problems %v, want %v", got, want)
	}
}

func TestMerge(t *testing.T) {
	seen := vals{"a": "1", "b": "1", "label": "L"}
	for name, c := range map[string]struct {
		stored, asked, ours vals
		later               []string
		keep, unknown, gap  bool
		values              vals
		clashes             []store.Clash
	}{
		"nobody else":                 {stored: seen, asked: vals{"a": "2", "b": "1"}, values: vals{"a": "2"}},
		"others changed another":      {stored: vals{"a": "1", "b": "9", "label": "L"}, asked: vals{"a": "2", "b": "1"}, values: vals{"a": "2"}},
		"both to the same value":      {stored: vals{"a": "2", "b": "1", "label": "L"}, asked: vals{"a": "2"}, values: vals{}},
		"both, newest counts":         {stored: vals{"a": "9", "b": "1", "label": "L"}, asked: vals{"a": "2"}, values: vals{"a": "2"}, clashes: []store.Clash{{Property: "a", Stored: "9", Arrived: "2"}}},
		"both, stored counts":         {stored: vals{"a": "9", "b": "1", "label": "L"}, asked: vals{"a": "2"}, keep: true, values: vals{}, clashes: []store.Clash{{Property: "a", Stored: "9", Arrived: "2"}}},
		"cleared":                     {stored: seen, asked: vals{"a": ""}, values: vals{"a": ""}},
		"cleared here, changed there": {stored: vals{"a": "9", "b": "1"}, asked: vals{"a": ""}, values: vals{"a": ""}, clashes: []store.Clash{{Property: "a", Stored: "9", Arrived: ""}}},
		"own later change stands":     {stored: vals{"a": "3", "b": "1"}, later: []string{"a"}, asked: vals{"a": "2", "b": "5"}, values: vals{"b": "5"}},
		"changed after own later one": {stored: vals{"a": "9", "b": "1"}, later: []string{"a"}, asked: vals{"a": "2"}, values: vals{}},
		"own change dropped here":     {stored: vals{"a": "0", "b": "1"}, ours: vals{"a": "0"}, asked: vals{"a": "2", "b": "1"}, values: vals{"a": "2"}},
		"others set what it showed":   {stored: seen, ours: vals{"a": "0"}, asked: vals{"a": "2", "b": "1"}, values: vals{"a": "2"}},
		"not known what it showed":    {stored: vals{"a": "1", "c": "7"}, unknown: true, asked: vals{"a": "2", "c": "8", "d": ""}, values: vals{"a": "2", "c": "8"}, clashes: []store.Clash{{Property: "c", Stored: "7", Arrived: "8"}}},
		"a change before is missing":  {stored: vals{"a": "1", "b": "9", "label": "L"}, ours: vals{"a": "0", "b": "1"}, gap: true, asked: vals{"a": "2", "b": "1"}, values: vals{"a": "2"}, clashes: []store.Clash{{Property: "a", Stored: "1", Arrived: "2"}}},
	} {
		if c.ours == nil {
			c.ours = seen
		}
		later := map[string]bool{}
		for _, p := range c.later {
			later[p] = true
		}
		values, _, clashes := merge(sides{seen: seen, ours: c.ours, unknown: c.unknown, gap: c.gap, stored: c.stored, later: later, asked: c.asked}, c.keep)
		if !maps.Equal(values, c.values) || !slices.Equal(clashes, c.clashes) {
			t.Errorf("%s: %v %v, want %v %v", name, values, clashes, c.values, c.clashes)
		}
	}
}

func TestRecordCreatesAndUpdates(t *testing.T) {
	each(t, func(p *place) {
		row := id.Random()
		p.problems(p.send("phone", create("uuid:"+strings.ToUpper(row), " Rina Das ", vals{"village": "Char", "phone": "", "size": "4"})))
		e := p.get(row)
		if e.Label != "Rina Das" || e.Version != 1 || e.Owner != p.manager.Account || e.CreatedBy != p.manager.Account {
			t.Fatalf("%+v", e)
		}
		p.is(row, 1, false, vals{"village": "Char", "size": "4"})
		c := update(row, 1, vals{"size": "5", "village": ""})
		c.Label = "Rina Das (moved)"
		p.problems(p.send("phone", c))
		p.is(row, 2, false, vals{"size": "5"})
		h := p.history(row)
		if len(h) != 2 || h[0].Source != "record" || h[0].Submission == "" || h[0].Device != "phone" || !slices.Equal(h[0].Changed, []string{"label", "size", "village"}) || h[1].Action != "create" {
			t.Errorf("%+v", h)
		}
		if p.get(row).Label != "Rina Das (moved)" {
			t.Error("the label did not change")
		}
		// An update without a new value still counts, because the device has counted it.
		p.problems(p.send("phone", update(row, 2, vals{"size": "5"})))
		p.is(row, 3, false, vals{"size": "5"})

		both := create(row, "Rina Das", vals{"phone": "017"})
		both.Update, both.Base = true, 3
		p.problems(p.send("phone", both))
		p.is(row, 4, false, vals{"size": "5", "phone": "017"})
		both.ID = id.Random()
		p.problems(p.send("phone", both))
		p.is(both.ID, 1, false, vals{"phone": "017"})
	})
}

func TestRecordProblems(t *testing.T) {
	each(t, func(p *place) {
		row := id.Random()
		p.problems(p.send("a", create(row, "Rina", nil)))
		p.problems(p.send("a", xform.EntityChange{List: "nowhere", ID: row, Create: true, Label: "x"}), "list_unknown:nowhere")
		p.problems(p.send("a", create("not an id", "x", nil)), "id_invalid:households")
		p.problems(p.send("a", create(id.Random(), "  ", nil)), "label_missing:households")
		p.problems(p.send("a", create(row, "Again", nil)), "row_exists:households")
		big := id.Random()
		p.problems(p.send("a", create(big, "x", vals{"village": strings.Repeat("a", MaxRow)})), "row_too_large:households")
		// What can be used is used.
		part := id.Random()
		p.problems(p.send("a", create(part, strings.Repeat("ল", MaxLabel+1), vals{"nothing": "1", "size": "3", "phone": "a\x00"})),
			"label_too_long:households", "property_unknown:households", "text_invalid:households")
		p.is(part, 1, false, vals{"size": "3"})
		// Neither create nor update: the condition in the form was false.
		p.problems(p.send("a", xform.EntityChange{List: "nowhere", ID: "x"}))
		many := make([]xform.EntityChange, MaxChanges+1)
		for i := range many {
			many[i] = xform.EntityChange{List: "nowhere", ID: "x"}
		}
		p.problems(p.sendAll(id.New(), "a", many...), "too_many_rows:nowhere")
	})
}

// The ID of a row is the one of its list. Another list may have a row with the same one, for example a list
// made again from its own export.
func TestSameIDInTwoLists(t *testing.T) {
	each(t, func(p *place) {
		row := p.add("Rina", vals{"size": "1"}, "").ID
		households := p.list
		clinics := p.newList("clinics", store.ListSettings{}, "size")
		in := func(l store.List, check func()) {
			p.Helper()
			p.list = l
			check()
			p.list = households
		}
		c := create(row, "Clinic", vals{"size": "7"})
		c.List = "clinics"
		p.problems(p.sendAll(id.New(), "a", c, update(row, 1, vals{"size": "2"})))
		p.is(row, 2, false, vals{"size": "2"})
		in(clinics, func() { p.is(row, 1, false, vals{"size": "7"}) })

		// Changes that wait, the history and deleting are of one row alone.
		later := offline("x", 1, update(row, 2, vals{"size": "9"}))
		later.List = "clinics"
		p.problems(p.send("a", later))
		p.waits()
		in(clinics, func() { p.waits("earlier") })
		p.must(p.DeleteRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, row, ""))
		first := offline("x", 1, update(row, 1, vals{"size": "8"}))
		first.List = "clinics"
		p.problems(p.send("a", first))
		in(clinics, func() {
			p.waits()
			p.is(row, 3, false, vals{"size": "9"})
			if h := p.history(row); len(h) != 3 {
				t.Errorf("%d versions", len(h))
			}
		})
		if h := p.history(row); len(h) != 3 || h[0].Action != "delete" {
			t.Errorf("%+v", h)
		}
	})
}

func TestSameRecordAgain(t *testing.T) {
	each(t, func(p *place) {
		row, sub := id.Random(), id.New()
		changes := []xform.EntityChange{create(row, "Rina", vals{"size": "1"}), update(row, 1, vals{"size": "2"}), create(id.Random(), "", nil)}
		p.problems(p.sendAll(sub, "a", changes...), "label_missing:households")
		p.is(row, 2, false, vals{"size": "2"})
		p.problems(p.sendAll(sub, "a", changes...), "label_missing:households")
		p.is(row, 2, false, vals{"size": "2"})
	})
}

func TestTwoPeopleOffline(t *testing.T) {
	for _, policy := range []string{"newest", "review"} {
		t.Run(policy, func(t *testing.T) {
			each(t, func(p *place) {
				p.set(store.ListSettings{Conflicts: policy})
				row := p.add("Rina", vals{"village": "Char", "size": "4", "phone": "1"}, "").ID
				// Forms send back every value they were filled with, changed or not.
				p.send("a", update(row, 1, vals{"village": "Char", "size": "5", "phone": "1"}))
				p.send("b", update(row, 1, vals{"village": "Hat", "size": "4", "phone": "1"}))
				p.is(row, 3, false, vals{"village": "Hat", "size": "5", "phone": "1"})

				p.send("a", update(row, 3, vals{"phone": "2"}))
				p.send("b", update(row, 3, vals{"phone": "3", "size": "6"}))
				want := vals{"village": "Hat", "size": "6", "phone": map[string]string{"newest": "3", "review": "2"}[policy]}
				p.is(row, 5, true, want)
				h := p.history(row)
				if len(h[0].Clashes) != 1 || h[0].Clashes[0] != (store.Clash{Property: "phone", Stored: "2", Arrived: "3"}) || !h[0].Conflict {
					t.Errorf("the history does not hold both values: %+v", h[0])
				}
				if got := p.rows(p.manager, Query{Conflict: true}); len(got) != 1 {
					t.Error("the row is not among the conflicts")
				}

				edit := p.may(p.manager, authz.ListEdit)
				_, err := p.SettleRow(ctx, edit, p.list.ID, row, RowChange{Version: 4, Data: vals{"phone": "3"}}, "")
				p.refused(err, ErrRowChanged)
				_, err = p.SettleRow(ctx, edit, p.list.ID, row, RowChange{Version: 5, Data: vals{"phone": "3"}}, "")
				p.must(err)
				want["phone"] = "3"
				p.is(row, 6, false, want)
			})
		})
	}
}

// A device numbers its own changes. When somebody else's change got in between, its version 2 is not
// ours.
func TestOfflineSeries(t *testing.T) {
	each(t, func(p *place) {
		row := p.add("Rina", vals{"village": "Char", "size": "4", "phone": "1"}, "").ID
		p.send("b", update(row, 1, vals{"size": "9"})) // version 2 here
		p.send("a", offline("x", 1, update(row, 1, vals{"phone": "2"})))
		p.is(row, 3, false, vals{"village": "Char", "size": "9", "phone": "2"})
		// On device a this is version 3, on top of its own 2, and the size it shows is still 4.
		p.send("a", offline("x", 1, update(row, 2, vals{"phone": "3", "size": "4"})))
		p.is(row, 4, false, vals{"village": "Char", "size": "9", "phone": "3"})
		p.send("a", offline("x", 1, update(row, 3, vals{"phone": "3", "size": "5"})))
		p.is(row, 5, true, vals{"village": "Char", "size": "5", "phone": "3"})
		if h := p.history(row); h[0].Trunk != 1 || h[0].Base != 3 || h[0].Clashes[0].Stored != "9" {
			t.Errorf("%+v", h[0])
		}
		// It has had version 5 since. A new run of changes begins, with a size of 5 on the screen.
		p.send("a", offline("y", 5, update(row, 5, vals{"phone": "3", "size": "6"})))
		if h := p.history(row); h[0].Trunk != 5 || len(h[0].Clashes) != 0 || !slices.Equal(h[0].Changed, []string{"size"}) {
			t.Errorf("%+v", h[0])
		}
	})
}

// Without a branch, as from forms made before there were any, the base version is one of ours.
func TestChangeWithoutBranch(t *testing.T) {
	each(t, func(p *place) {
		row := p.add("Rina", vals{"size": "4", "phone": "1"}, "").ID
		p.send("b", update(row, 1, vals{"size": "9"}))
		p.send("a", update(row, 2, vals{"size": "9", "phone": "2"}))
		p.is(row, 3, false, vals{"size": "9", "phone": "2"})
		c := update(row, 2, vals{"phone": "3"})
		c.Trunk, c.Branch = 1, strings.Repeat("x", 256) // no ID that could be kept
		p.send("a", c)
		if h := p.history(row); h[0].Trunk != 2 || h[0].Branch != "" || len(h[0].Clashes) != 1 {
			t.Errorf("%+v", h[0])
		}
	})
}

// A row made on a device without internet and changed there before anything was sent.
func TestOwnRowChangedOffline(t *testing.T) {
	each(t, func(p *place) {
		row := id.Random()
		third := offline("x", 0, update(row, 2, vals{"size": "3", "phone": "1"}))
		p.problems(p.send("a", third))
		p.problems(p.send("a", create(row, "Rina", vals{"size": "1", "phone": "1"})))
		p.send("b", update(row, 1, vals{"phone": "9"}))
		p.is(row, 2, false, vals{"size": "1", "phone": "9"})
		if h := p.held(); len(h) != 1 || h[0].Reason != "create" {
			t.Fatalf("the change before it is still missing: %+v", h)
		}
		p.problems(p.send("a", offline("x", 0, update(row, 1, vals{"size": "2", "phone": "1"}))))
		p.is(row, 4, false, vals{"size": "3", "phone": "9"})
		if h := p.history(row); len(p.held()) != 0 || h[0].Trunk != 1 || h[0].Base != 2 {
			t.Errorf("%+v", h[0])
		}
	})
}

func TestOwnChangesOutOfOrder(t *testing.T) {
	each(t, func(p *place) {
		row := p.add("Rina", vals{"size": "1"}, "").ID
		// The second change arrives first and waits.
		p.problems(p.send("a", offline("x", 1, update(row, 2, vals{"size": "3"}))))
		if h := p.held(); len(h) != 1 || h[0].Reason != "earlier" || h[0].Data["size"] != "3" || h[0].Name != "Mita Roy" || h[0].Trunk != 1 || h[0].Branch != "x" {
			t.Fatalf("%+v", h)
		}
		p.is(row, 1, false, vals{"size": "1"})
		p.send("a", offline("x", 1, update(row, 1, vals{"size": "2", "phone": "5"})))
		p.is(row, 3, false, vals{"size": "3", "phone": "5"})
		if len(p.held()) != 0 {
			t.Error("still waiting")
		}

		// Somebody else's change has the number that the late change should have had. The later one
		// waits all the same, and then nobody seems to have changed the size twice.
		p.send("b", update(row, 3, vals{"size": "8"}))
		p.send("a", offline("y", 3, update(row, 4, vals{"size": "3", "phone": "7"})))
		if len(p.held()) != 1 {
			t.Error("the change does not wait for the one before it")
		}
		p.send("a", offline("y", 3, update(row, 3, vals{"size": "3", "phone": "6"})))
		p.is(row, 6, false, vals{"size": "8", "phone": "7"})

		// The one before it never comes, and a person decides. When it does come after all, what the
		// device said last still stands.
		p.send("a", offline("z", 6, update(row, 7, vals{"size": "10"})))
		_, err := p.ApplyHeld(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, p.held()[0].ID, "", "")
		p.must(err)
		p.is(row, 7, false, vals{"size": "10", "phone": "7"})
		p.send("a", offline("z", 6, update(row, 6, vals{"size": "9", "village": "Hat"})))
		p.is(row, 8, false, vals{"size": "10", "phone": "7", "village": "Hat"})
	})
}

func TestUpdatesWaitForTheirRow(t *testing.T) {
	each(t, func(p *place) {
		row := id.Random()
		p.problems(p.send("a", update(row, 2, vals{"size": "3"})))
		p.problems(p.send("a", update(row, 1, vals{"size": "2", "village": "Hat"})))
		if h := p.held(); len(h) != 2 || h[0].Reason != "create" {
			t.Fatalf("%+v", h)
		}
		p.clock.Add(HoldFor - time.Minute)
		p.problems(p.send("a", create(row, "Rina", vals{"size": "1"})))
		p.is(row, 3, false, vals{"size": "3", "village": "Hat"})
		if len(p.held()) != 0 {
			t.Error("still waiting")
		}
	})
}

func TestWaitingTooLong(t *testing.T) {
	each(t, func(p *place) {
		edit := p.may(p.manager, authz.ListEdit)
		row := id.Random()
		named := update(row, 1, vals{"size": "2"})
		p.send("a", named)
		p.clock.Add(HoldFor + time.Minute)
		h := p.held()
		if len(h) != 1 || h[0].ExpiresAt > p.clock.Now().UnixMilli() {
			t.Fatalf("%+v", h)
		}
		// Nobody has decided when the row comes after all, so there is nothing left to decide.
		p.send("a", create(row, "Rina", nil))
		p.is(row, 2, false, vals{"size": "2"})
		if len(p.held()) != 0 {
			t.Error("still waiting")
		}
		_, err := p.ApplyHeld(ctx, edit, p.list.ID, h[0].ID, "", "")
		p.refused(err, store.ErrNotFound)

		// Without a row, a change with a label can become one.
		nameless, labelled := update(id.Random(), 4, vals{"size": "2"}), update(id.Random(), 4, vals{"size": "2"})
		labelled.Label = "Salma"
		p.send("a", nameless)
		p.send("a", labelled)
		for _, h := range p.held() {
			_, err := p.ApplyHeld(ctx, edit, p.list.ID, h.ID, "", "")
			if h.Row == nameless.ID {
				p.refused(err, Refused{"label", "label_missing"})
				_, err = p.ApplyHeld(ctx, edit, p.list.ID, h.ID, " Rina Begum ", "")
				p.must(err)
				if e := p.get(nameless.ID); e.Label != "Rina Begum" {
					t.Errorf("called %q", e.Label)
				}
				continue
			}
			p.must(err)
			p.is(labelled.ID, 1, false, vals{"size": "2"})
		}
		if len(p.held()) != 0 {
			t.Error("still waiting")
		}
	})
}

func TestDeletedRowsStayDeleted(t *testing.T) {
	each(t, func(p *place) {
		edit := p.may(p.manager, authz.ListEdit)
		row := p.add("Rina", vals{"size": "1"}, "").ID
		p.must(p.DeleteRow(ctx, edit, p.list.ID, row, ""))
		p.problems(p.send("a", update(row, 1, vals{"size": "2"})), "row_deleted:households")
		p.problems(p.send("a", create(row, "Rina", nil)), "row_deleted:households")
		if e := p.get(row); e.DeletedAt == 0 || e.Data["size"] != "1" {
			t.Fatalf("%+v", e)
		}
		h := p.held()
		if len(h) != 2 || h[0].Reason != "deleted" || h[1].Reason != "deleted" || h[1].ExpiresAt > p.clock.Now().UnixMilli() {
			t.Fatalf("%+v", h)
		}
		_, err := p.ApplyHeld(ctx, edit, p.list.ID, h[0].ID, "", "")
		p.refused(err, ErrRowDeleted)
		_, err = p.RestoreRow(ctx, edit, p.list.ID, row, "")
		p.must(err)
		p.is(row, 3, false, vals{"size": "1"})
		_, err = p.ApplyHeld(ctx, edit, p.list.ID, h[0].ID, "", "")
		p.must(err)
		p.is(row, 4, false, vals{"size": "2"})
	})
}

func TestApproval(t *testing.T) {
	each(t, func(p *place) {
		p.set(store.ListSettings{Approval: true})
		row, sub := id.Random(), id.New()
		p.problems(p.send("a", update(row, 1, vals{"size": "2"})))
		p.problems(p.sendAll(sub, "a", create(row, "Rina", vals{"size": "1"})))
		p.problems(p.send("a", update(row, 2, vals{"phone": "7"})))
		if h := p.held(); len(h) != 3 {
			t.Fatalf("%+v", h)
		}
		review := func(state string) (problems []string) {
			p.write(func(t *store.Tx) (err error) {
				problems, err = p.Reviewed(t, sub, state, p.manager)
				return err
			})
			return problems
		}
		p.clock.Add(30 * 24 * time.Hour)
		for _, h := range p.held() {
			if h.ExpiresAt != 0 {
				t.Errorf("%s has a limit although the record was not approved yet", h.Reason)
			}
		}
		p.problems(review("rejected"))
		if len(p.held()) != 3 {
			t.Error("a rejected record changed something")
		}
		p.problems(review("approved"))
		p.is(row, 3, false, vals{"size": "2", "phone": "7"})
		p.problems(review("approved"))
		p.is(row, 3, false, vals{"size": "2", "phone": "7"})
		// Changes to rows need no approval.
		p.send("a", update(row, 3, vals{"size": "3"}))
		p.is(row, 4, false, vals{"size": "3", "phone": "7"})

		p.sendAll(sub+"2", "a", create(row, "Rina", nil), create(id.Random(), "Salma", nil))
		if h := p.held(); len(h) != 2 || h[0].Reason != "exists" || h[1].Reason != "approval" {
			t.Errorf("%+v", h)
		}
	})
}

func TestRowsForRejectedRecordsAreNotShown(t *testing.T) {
	each(t, func(p *place) {
		p.set(store.ListSettings{Approval: true})
		sub := id.New()
		p.record(sub, p.form("f", "project", "[]"))
		p.sendAll(sub, "a", create(id.Random(), "Rina", nil))
		if len(p.held()) != 1 {
			t.Fatal("not waiting")
		}
		p.write(func(t *store.Tx) error {
			return t.MustChange(`UPDATE submissions SET review = 'rejected' WHERE id = ?`, sub)
		})
		if len(p.held()) != 0 {
			t.Error("a rejected row is shown")
		}
	})
}

// Two phones change different things of the same row for days without internet. Whatever the order in
// which their records arrive, some of them twice, nothing is lost and nothing is called a conflict.
func TestAnyOrderOfArrival(t *testing.T) {
	each(t, func(p *place) {
		r := rand.New(rand.NewPCG(1, 2))
		for range 25 {
			row := id.Random()
			type sent struct {
				submission, device string
				change             xform.EntityChange
			}
			post := []sent{{id.New(), "office", create(row, "Rina", vals{"village": "0", "size": "0"})}}
			for device, property := range map[string]string{"a": "village", "b": "size"} {
				for i := range 4 {
					post = append(post, sent{id.New(), device, offline(device+row, 1, update(row, int64(i+1), vals{property: strconv.Itoa(i + 1)}))})
				}
			}
			post = append(post, post[r.IntN(len(post))])
			r.Shuffle(len(post), func(i, j int) { post[i], post[j] = post[j], post[i] })
			var order []string
			for _, s := range post {
				p.problems(p.sendAll(s.submission, s.device, s.change))
				order = append(order, s.device+strconv.FormatInt(s.change.Base, 10))
			}
			p.is(row, 9, false, vals{"village": "4", "size": "4"})
			if t.Failed() {
				t.Fatal(order)
			}
		}
		if h := p.held(); len(h) != 0 {
			t.Errorf("%d changes still wait", len(h))
		}
	})
}

// A change that waited can turn out to be impossible once its turn comes. It must not get lost.
func TestWaitedInVain(t *testing.T) {
	each(t, func(p *place) {
		row := id.Random()
		large := strings.Repeat("a", MaxRow*2/3)
		p.problems(p.send("a", update(row, 1, vals{"village": large})))
		p.problems(p.send("a", update(row, 1, vals{"size": "2"})))
		p.problems(p.send("b", create(row, "Rina", vals{"phone": large})))
		p.is(row, 2, false, vals{"phone": large, "size": "2"})
		h := p.held()
		if len(h) != 1 || h[0].Data["village"] != large || h[0].ExpiresAt > p.clock.Now().UnixMilli() {
			t.Fatalf("%d changes wait", len(h))
		}
		_, err := p.ApplyHeld(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, h[0].ID, "", "")
		p.refused(err, Refused{Code: "row_too_large"})
		if len(p.held()) != 1 {
			t.Error("the change is gone although it was not made")
		}
	})
}

func TestTwoRecordsApprovedForOneRow(t *testing.T) {
	each(t, func(p *place) {
		p.set(store.ListSettings{Approval: true})
		row := id.Random()
		subs := []string{id.New(), id.New()}
		var got [][]string
		for _, sub := range subs {
			p.problems(p.sendAll(sub, "a", create(row, "Rina", nil)))
		}
		for _, sub := range subs {
			p.write(func(t *store.Tx) error {
				problems, err := p.Reviewed(t, sub, "approved", p.manager)
				got = append(got, problems)
				return err
			})
		}
		if len(got[0]) != 0 || !slices.Equal(got[1], []string{"row_exists:households"}) || p.get(row).Version != 1 {
			t.Error(got)
		}
	})
}
