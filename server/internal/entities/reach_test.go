// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"slices"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// Which rows the records of somebody may change without asking a person.

// from applies changes as if they came with a record of somebody else: from a device, or as a correction
// that they made on the website when device is empty.
func (p *place) from(who authz.Principal, device string, c ...xform.EntityChange) []string {
	p.Helper()
	return p.sendRev(Source{Submission: id.New(), Rev: 1, Account: who.Account, Device: device}, c...)
}

var byArea = store.ListSettings{Access: "match", Property: "village", PersonProperty: "area"}

func TestPhoneChangesARowThatItCannotHave(t *testing.T) {
	each(t, func(p *place) {
		kamal := p.person("Kamal", "collector", authz.Rows{Kind: "own"}, vals{"area": "Hat"})
		p.form("visit", "project", "[]", p.list.ID)
		far, near := p.add("Far", vals{"village": "Char", "phone": "1"}, "").ID, p.add("Near", vals{"village": "Hat"}, "").ID
		for _, settings := range []store.ListSettings{byArea, {Access: "owner"}} {
			p.set(settings)
			p.problems(p.from(kamal, "phone", update(far, 1, vals{"village": "Hat"})), "row_outside:households")
			p.is(far, 1, false, vals{"village": "Char", "phone": "1"})
			if got := p.deviceSees(kamal, p.list.ID); slices.Contains(got, "Far") {
				t.Error("the phone got the row")
			}
		}
		p.waits("outside", "outside")
		p.apply(p.held()[0], "")
		p.is(far, 2, false, vals{"village": "Hat", "phone": "1"})

		p.set(byArea)
		p.problems(p.from(kamal, "phone", update(near, 1, vals{"size": "2"})))
		p.is(near, 2, false, vals{"village": "Hat", "size": "2"})
		// Nobody can have a row that is not there, so a change to it only waits for it.
		p.problems(p.from(kamal, "phone", update(id.Random(), 1, vals{"size": "2"})))
	})
}

// A row that a phone had was given to somebody else meanwhile. What comes from it now, a person decides,
// and also what comes after it.
func TestPhoneChangesARowThatWasGivenAway(t *testing.T) {
	each(t, func(p *place) {
		kamal := p.person("Kamal", "collector", authz.Rows{Kind: "own"}, nil)
		nila := p.person("Nila", "collector", authz.Rows{Kind: "own"}, nil)
		p.set(store.ListSettings{Access: "owner"})
		row := p.add("A", nil, kamal.Account).ID
		_, err := p.Assign(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, []string{row}, nila.Account, "")
		p.must(err)
		branch := id.New()
		p.problems(p.from(kamal, "phone", offline(branch, 1, update(row, 1, vals{"size": "2"}))), "row_outside:households")
		p.problems(p.from(kamal, "phone", offline(branch, 1, update(row, 2, vals{"size": "3"}))))
		p.is(row, 2, false, vals{})
		p.waits("outside", "earlier")
		p.problems(p.from(nila, "tablet", update(row, 2, vals{"phone": "9"})))
		p.apply(p.held()[0], "")
		p.is(row, 4, false, vals{"size": "2", "phone": "9"})
		p.waits("outside")
		p.apply(p.held()[0], "")
		p.is(row, 5, false, vals{"size": "3", "phone": "9"})
	})
}

// A phone goes on changing a row that its own records have moved out of the person's area, until it hears
// that they were carried out.
func TestPhoneMovesARowOutOfItsArea(t *testing.T) {
	each(t, func(p *place) {
		kamal := p.person("Kamal", "collector", authz.Rows{Kind: "own"}, vals{"area": "Hat"})
		p.set(byArea)
		row, made := p.add("A", vals{"village": "Hat"}, "").ID, id.Random()
		a, b := id.New(), id.New()
		p.problems(p.from(kamal, "phone", offline(a, 1, update(row, 1, vals{"village": "Char"}))))
		p.problems(p.from(kamal, "phone", offline(a, 1, update(row, 2, vals{"size": "2"}))))
		p.is(row, 3, false, vals{"village": "Char", "size": "2"})
		// It never was in their area.
		p.problems(p.from(kamal, "phone", create(made, "B", vals{"village": "Char"})))
		p.problems(p.from(kamal, "phone", offline(b, 0, update(made, 1, vals{"size": "3"}))))
		p.is(made, 2, false, vals{"village": "Char", "size": "3"})
		p.waits()

		// The office has changed the row since. Whether the phone has heard, nobody knows.
		_, err := p.ChangeRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, row, RowChange{Version: 3, Data: vals{"phone": "7"}}, "")
		p.must(err)
		p.problems(p.from(kamal, "phone", offline(a, 1, update(row, 3, vals{"size": "4"}))), "row_outside:households")
		p.waits("outside")
	})
}

// The same for a row that several teams share: the phone of one of them takes its own team out.
func TestPhoneMovesARowOutOfItsTeam(t *testing.T) {
	each(t, func(p *place) {
		kamal := p.person("Kamal", "collector", authz.Rows{Kind: "own"}, vals{"team": "north"})
		p.set(store.ListSettings{Access: "both", Property: "village", PersonProperty: "team", Several: true})
		row, branch := p.add("A", vals{"village": "east north"}, "").ID, id.New()
		p.problems(p.from(kamal, "phone", offline(branch, 1, update(row, 1, vals{"village": "east northern"}))))
		if got := p.deviceSees(kamal, p.list.ID); len(got) > 0 {
			t.Errorf("the phone still gets %q", got)
		}
		p.problems(p.from(kamal, "phone", offline(branch, 1, update(row, 2, vals{"size": "2"}))))
		p.is(row, 3, false, vals{"village": "east northern", "size": "2"})
		p.waits()

		_, err := p.ChangeRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, row, RowChange{Version: 3, Data: vals{"phone": "7"}}, "")
		p.must(err)
		p.problems(p.from(kamal, "phone", offline(branch, 1, update(row, 3, vals{"size": "4"}))), "row_outside:households")
		p.waits("outside")
	})
}

// Records still come after a form was closed or a role has ended.
func TestLateRecordsOfAClosedForm(t *testing.T) {
	each(t, func(p *place) {
		kamal := p.person("Kamal", "collector", authz.Rows{Kind: "own"}, nil)
		row := p.add("A", nil, "").ID
		p.write(func(t *store.Tx) error {
			_, err := t.Exec(`DELETE FROM grants WHERE account_id = ?`, kamal.Account)
			return err
		})
		p.problems(p.from(kamal, "phone", update(row, 1, vals{"size": "2"})))
		p.is(row, 2, false, vals{"size": "2"})
	})
}

// A correction on the website may change what its maker may change in the list by hand, and no more.
func TestCorrectionChangesRowsWithinTheRightsOfItsMaker(t *testing.T) {
	each(t, func(p *place) {
		area := authz.Rows{Kind: "match", Field: "village", Property: "area"}
		limited := p.person("Rahim", "data-manager", area, vals{"area": "Hat"})
		collector := p.person("Kamal", "collector", authz.Rows{Kind: "own"}, vals{"area": "Hat"})
		far, near := p.add("Far", vals{"village": "Char"}, "").ID, p.add("Near", vals{"village": "Hat"}, "").ID

		// Neither taking a row from elsewhere, nor giving one away.
		p.problems(p.from(limited, "", update(far, 1, vals{"village": "Hat"})), "row_outside:households")
		p.problems(p.from(limited, "", update(near, 1, vals{"village": "Char"})), "row_outside:households")
		p.problems(p.from(limited, "", create(id.Random(), "New", vals{"village": "Char"})), "row_outside:households")
		p.is(far, 1, false, vals{"village": "Char"})
		p.is(near, 1, false, vals{"village": "Hat"})
		p.waits("outside", "outside", "outside")
		if got := p.rows(limited, Query{}); !slices.Equal(got, []string{"Near"}) {
			t.Errorf("sees %q", got)
		}
		p.problems(p.from(limited, "", update(near, 1, vals{"size": "2"}), create(id.Random(), "Mine", vals{"village": "Hat"})))
		p.is(near, 2, false, vals{"village": "Hat", "size": "2"})

		// Without the right to change lists there is nothing that a correction may change in them, even
		// where the phone of the same person may.
		p.problems(p.from(collector, "", update(near, 2, vals{"size": "3"})), "row_outside:households")
		p.problems(p.from(collector, "", create(id.Random(), "New", vals{"village": "Hat"})), "row_outside:households")
		p.is(near, 2, false, vals{"village": "Hat", "size": "2"})
		p.problems(p.from(collector, "phone", update(near, 2, vals{"size": "3"})))

		for range 5 {
			p.apply(p.held()[0], "")
		}
		p.is(far, 2, false, vals{"village": "Hat"})
		p.waits()
		if got := p.rows(p.manager, Query{}); !slices.Equal(got, []string{"Far", "Mine", "Near", "New", "New"}) {
			t.Errorf("rows %q", got)
		}
	})
}

// Nobody decides about a change to a row that is deleted meanwhile, whatever it waited for.
func TestRowDeletedWhileAPersonIsAsked(t *testing.T) {
	each(t, func(p *place) {
		kamal := p.person("Kamal", "collector", authz.Rows{Kind: "own"}, nil)
		p.set(store.ListSettings{Access: "owner"})
		row := p.add("A", nil, "").ID
		p.problems(p.from(kamal, "phone", update(row, 1, vals{"size": "2"})), "row_outside:households")
		p.must(p.DeleteRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, row, ""))
		p.waits("deleted")
	})
}
