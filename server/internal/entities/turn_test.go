// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

func (p *place) apply(h store.EntityChange, label string) store.Entity {
	p.Helper()
	e, err := p.ApplyHeld(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, h.ID, label, "")
	p.must(err)
	return e
}

func (p *place) drop(h store.EntityChange) {
	p.Helper()
	p.must(p.DropHeld(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, h.ID, ""))
}

// waits checks for what reasons the list waits, oldest change first.
func (p *place) waits(want ...string) []store.EntityChange {
	p.Helper()
	h := p.held()
	var got []string
	for _, c := range h {
		got = append(got, c.Reason)
	}
	if !slices.Equal(got, want) {
		p.Fatalf("waiting: %v, want %v", got, want)
	}
	return h
}

// What a device asked for is on its screen, whatever people made of it at the office.
func TestDroppedChangeStillCounts(t *testing.T) {
	each(t, func(p *place) {
		row := p.add("Rina", vals{"size": "1"}, "").ID
		second, third := id.New(), id.New()
		p.sendAll(second, "a", offline("x", 1, update(row, 2, vals{"size": "3"})))
		p.sendAll(third, "a", offline("x", 1, update(row, 3, vals{"size": "3", "phone": "7"})))
		h := p.waits("earlier", "earlier")
		p.settled(third, false)
		p.drop(h[0])
		p.settled(second, true)
		p.settled(third, true)
		// The third one has not changed the size, so the size does not come back by it.
		p.is(row, 2, false, vals{"size": "1", "phone": "7"})
		p.waits()
		// The first one sets what the third did not: the row is as if they had come in their order.
		p.send("a", offline("x", 1, update(row, 1, vals{"size": "2", "phone": "5", "village": "Hat"})))
		p.is(row, 3, false, vals{"size": "2", "phone": "7", "village": "Hat"})
	})
}

// A value that the row had already is not noted as changed, yet the device showed it from then on.
func TestSameValueFromTwoPeople(t *testing.T) {
	each(t, func(p *place) {
		row := p.add("Rina", vals{"size": "4"}, "").ID
		p.send("b", update(row, 1, vals{"size": "9"}))
		p.send("a", offline("x", 1, update(row, 1, vals{"size": "9"})))
		p.send("b", update(row, 3, vals{"size": "8"}))
		p.send("a", offline("x", 1, update(row, 2, vals{"size": "9", "phone": "2"})))
		p.is(row, 5, false, vals{"size": "8", "phone": "2"})
	})
}

// Two visits begun side by side: both forms showed the same version of the row.
func TestSideBySide(t *testing.T) {
	each(t, func(p *place) {
		row := p.add("Rina", vals{"size": "4"}, "").ID
		p.send("a", offline("x", 1, update(row, 1, vals{"size": "5"})))
		p.send("a", offline("x", 1, update(row, 1, vals{"size": "6", "phone": "1"})))
		p.is(row, 3, true, vals{"size": "6", "phone": "1"})
		p.send("a", offline("x", 1, update(row, 2, vals{"size": "7", "phone": "1"})))
		p.is(row, 4, true, vals{"size": "7", "phone": "1"})
		p.waits()
	})
}

// A person makes a row from a change to it, and then the record that makes the row comes after all.
func TestRowComesAfterItsChange(t *testing.T) {
	for policy, label := range map[string]string{"newest": "Rina", "review": "Rina Begum"} {
		t.Run(policy, func(t *testing.T) {
			each(t, func(p *place) {
				p.set(store.ListSettings{Conflicts: policy})
				row := id.Random()
				p.send("a", offline("x", 0, update(row, 1, vals{"size": "2"})))
				if e := p.apply(p.waits("create")[0], "Rina Begum"); e.Label != "Rina Begum" || e.Version != 1 {
					t.Errorf("%+v", e)
				}
				p.problems(p.send("a", create(row, "Rina", vals{"size": "1", "village": "Hat"})))
				p.is(row, 2, true, vals{"size": "2", "village": "Hat"})
				h := p.history(row)
				if e := p.get(row); e.Label != label || !slices.Equal(h[0].Clashes, []store.Clash{{Property: "label", Stored: "Rina Begum", Arrived: "Rina"}}) {
					t.Errorf("%q, %+v", e.Label, h[0].Clashes)
				}
				// What the device goes on to do compares with what it had made.
				p.send("a", offline("x", 0, update(row, 2, vals{"size": "2", "village": "Hat", "phone": "5"})))
				p.is(row, 3, true, vals{"size": "2", "village": "Hat", "phone": "5"})
				if h := p.history(row); len(h[0].Clashes) != 0 || !slices.Equal(h[0].Changed, []string{"phone"}) {
					t.Errorf("%+v", h[0])
				}
				p.waits()

				// Any further record that makes the row is a mistake somewhere, and nothing gets lost by it.
				p.problems(p.send("b", create(row, "Salma", vals{"size": "9"})), "row_exists:households")
				p.is(row, 3, true, vals{"size": "2", "village": "Hat", "phone": "5"})
				p.apply(p.waits("exists")[0], "")
				want := map[string]string{"newest": "9", "review": "2"}[policy]
				p.is(row, 4, true, vals{"size": want, "village": "Hat", "phone": "5"})
			})
		})
	}
}

// The same, but the change to it had emptied a property. The office sees that nothing is there, and so does
// the phone, whatever the record that makes the row says.
func TestRowComesAfterItsChangeHasEmptiedAProperty(t *testing.T) {
	each(t, func(p *place) {
		row := id.Random()
		p.send("a", offline("x", 0, update(row, 1, vals{"phone": "5", "village": ""})))
		p.apply(p.waits("create")[0], "Rina")
		p.problems(p.send("a", create(row, "Rina", vals{"village": "Hat", "size": "1"})))
		p.is(row, 2, false, vals{"phone": "5", "size": "1"})
	})
}

// A phone sets a property and then puts it back to what it was. The last of its changes is carried out
// first, by a person: that it brings the value of before does not mean that it changes nothing.
func TestValueSetBackBeforeEarlierChangesArrive(t *testing.T) {
	each(t, func(p *place) {
		row := p.add("Rina", vals{"village": "Hat", "size": "1"}, "").ID
		p.send("a", offline("x", 1, update(row, 3, vals{"village": "Hat"})))
		p.apply(p.waits("earlier")[0], "")
		p.is(row, 2, false, vals{"village": "Hat", "size": "1"})
		p.send("a", offline("x", 1, update(row, 1, vals{"village": "Char", "size": "2"})))
		p.send("a", offline("x", 1, update(row, 2, vals{"village": ""})))
		p.is(row, 4, false, vals{"village": "Hat", "size": "2"})
		p.waits()
	})
}

// One transaction keeps everybody else waiting, so there is a limit to what a record can set off.
func TestManyChangesToOneRow(t *testing.T) {
	each(t, func(p *place) {
		series := func(row string, from, to int) (all []xform.EntityChange) {
			for i := from; i <= to; i++ {
				all = append(all, offline("x", 1, update(row, int64(i), vals{"size": strconv.Itoa(i)})))
			}
			return all
		}
		one, two := p.add("One", nil, "").ID, p.add("Two", nil, "").ID
		many := slices.Concat(series(one, 1, 60), series(two, 1, 2), series(one, 61, 120))
		p.problems(p.sendAll(id.New(), "a", many...), "too_many_changes:households")
		p.is(one, 101, false, vals{"size": "100"})
		p.is(two, 3, false, vals{"size": "2"})

		const waiting = 650
		row := p.add("Three", nil, "").ID
		for from := 2; from < waiting; from += 100 {
			p.problems(p.sendAll(id.New(), "a", series(row, from, min(from+99, waiting))...))
		}
		p.problems(p.sendAll(id.New(), "a", series(row, 1, 1)...))
		p.is(row, 502, false, vals{"size": "501"})
		p.problems(p.sendAll(id.New(), "a", series(row, waiting+1, waiting+1)...))
		p.is(row, waiting+2, false, vals{"size": strconv.Itoa(waiting + 1)})
		p.waits()
	})
}

// Two phones make rows with the same ID. Each goes on from what it had made itself.
func TestTwoDevicesMakeOneRow(t *testing.T) {
	each(t, func(p *place) {
		row := id.Random()
		p.send("a", create(row, "Rina", vals{"size": "1"}))
		p.problems(p.send("b", create(row, "Salma", vals{"size": "2"})), "row_exists:households")
		p.send("b", offline("y", 0, update(row, 1, vals{"size": "2", "phone": "5"})))
		p.is(row, 2, false, vals{"size": "1", "phone": "5"})
	})
}

// The database was put back from a backup: devices have seen versions that it does not know.
func TestAfterRestore(t *testing.T) {
	for policy, size := range map[string]string{"newest": "6", "review": "5"} {
		t.Run(policy, func(t *testing.T) {
			each(t, func(p *place) {
				p.set(store.ListSettings{Conflicts: policy})
				row, same := p.add("Rina", vals{"size": "5"}, "").ID, p.add("Salma", vals{"size": "5"}, "").ID
				floor := func() (n int64) {
					p.write(func(t *store.Tx) (err error) {
						if err := t.RaiseVersionFloor(p.clock.Now().UnixMilli()); err != nil {
							return err
						}
						n, err = t.VersionFloor()
						return err
					})
					return n
				}
				first := floor()
				if first < 1_000_000 {
					t.Fatalf("counts from %d", first)
				}
				// The device had version 7. Whether it changed the size or found it so cannot be told.
				p.send("a", offline("x", 7, update(row, 7, vals{"size": "6", "phone": "1"})))
				p.is(row, first+1, true, vals{"size": size, "phone": "1"})
				if h := p.history(row); !slices.Equal(h[0].Clashes, []store.Clash{{Property: "size", Stored: "5", Arrived: "6"}}) || h[0].Trunk != 7 {
					t.Errorf("%+v", h[0])
				}
				// Its next change is compared with its own one before.
				p.send("a", offline("x", 7, update(row, 8, vals{"size": "6", "phone": "2"})))
				p.is(row, first+2, true, vals{"size": size, "phone": "2"})
				if h := p.history(row); !slices.Equal(h[0].Changed, []string{"phone"}) {
					t.Errorf("%+v", h[0])
				}
				// A person has to look even when the values are the same by chance.
				p.send("a", offline("y", 7, update(same, 7, vals{"size": "5"})))
				p.is(same, first+1, true, vals{"size": "5"})
				p.waits()

				// New rows count from there too: a device may have had this very row.
				if e := p.add("Babu", nil, ""); e.Version != first+1 {
					t.Errorf("a new row has version %d", e.Version)
				}
				p.set(store.ListSettings{Approval: true})
				p.set(store.ListSettings{})
				made := id.Random()
				p.send("b", create(made, "Tuli", vals{"size": "1"}))
				p.send("b", offline("z", 0, update(made, 1, vals{"size": "2"})))
				p.is(made, first+2, false, vals{"size": "2"})
				// Put back again, even from the same backup, it counts from somewhere else.
				p.clock.Add(time.Hour)
				if second := floor(); second <= first+3000 {
					t.Errorf("counts from %d after %d", second, first)
				}
				p.write(func(t *store.Tx) error { return t.PutSetting("entities.version_floor", 0, 1) })
				if again := floor(); again <= first+3000 {
					t.Errorf("counts from %d after %d", again, first)
				}
			})
		})
	}
}

// The history of a row says when two people changed different things in it.
func TestParallelChangesInHistory(t *testing.T) {
	each(t, func(p *place) {
		row := p.add("Rina", vals{"size": "1", "phone": "1"}, "").ID
		p.write(func(t *store.Tx) error { return t.RaiseVersionFloor(p.clock.Now().UnixMilli()) })
		p.send("a", offline("x", 1, update(row, 1, vals{"size": "2"})))
		p.send("a", offline("x", 1, update(row, 2, vals{"size": "3"})))
		p.send("b", offline("y", 1, update(row, 1, vals{"phone": "2"})))
		p.send("a", offline("x", 1, update(row, 3, vals{"size": "4"})))
		p.send("a", offline("z", p.get(row).Version, update(row, p.get(row).Version, vals{"size": "5"})))
		var got []bool
		for _, s := range p.history(row) {
			got = append(got, s.Parallel)
		}
		// Neither the device's own changes nor the jump in the numbers after a restore count.
		if !slices.Equal(got, []bool{false, true, true, false, false, false}) {
			t.Errorf("%v", got)
		}
	})
}

// The changes of a record that is held back wait with it, and those that build on them wait for them.
func TestHeldBackRecord(t *testing.T) {
	each(t, func(p *place) {
		row := p.add("Rina", vals{"size": "1"}, "").ID
		held := func(changes ...xform.EntityChange) (sub, next string) {
			sub, next = id.New(), id.New()
			p.problems(p.sendRev(Source{Submission: sub, Rev: 1, Device: "a", Waits: true}, changes...))
			return sub, next
		}
		accept := func(sub string) (problems []string) {
			p.write(func(t *store.Tx) (err error) { problems, err = p.Accept(t, sub, []int64{1}); return err })
			return problems
		}
		refuse := func(sub string) { p.write(func(t *store.Tx) error { return p.Refuse(t, sub) }) }

		made := id.Random()
		sub, next := held(offline("x", 1, update(row, 1, vals{"size": "2"})), create(made, "Salma", nil))
		p.sendAll(next, "a", offline("x", 1, update(row, 2, vals{"size": "2", "phone": "5"})), offline("m", 0, update(made, 1, vals{"size": "8"})))
		p.is(row, 1, false, vals{"size": "1"})
		// The decision is made where the record is, so the list does not offer it.
		p.waits("earlier", "create")
		p.settled(sub, false)
		p.settled(next, false)
		p.problems(accept(sub))
		p.is(row, 3, false, vals{"size": "2", "phone": "5"})
		p.is(made, 2, false, vals{"size": "8"})
		p.settled(sub, true)
		p.settled(next, true)
		p.problems(accept(sub))
		p.is(row, 3, false, vals{"size": "2", "phone": "5"})

		sub, next = held(offline("y", 3, update(row, 3, vals{"size": "7", "village": "Hat"})))
		p.sendAll(next, "a", offline("y", 3, update(row, 4, vals{"size": "7", "phone": "6"})))
		p.waits("earlier")
		refuse(sub)
		p.settled(sub, true)
		p.settled(next, true)
		p.is(row, 4, false, vals{"size": "2", "phone": "6"})
		// The record was taken out of the bin and accepted after all.
		p.problems(accept(sub))
		p.is(row, 5, false, vals{"size": "7", "phone": "6", "village": "Hat"})

		// Problems are found when the changes are made, not when they come.
		sub, _ = held(create(id.Random(), "", nil))
		p.problems(accept(sub), "label_missing:households")
		p.waits("create")
	})
}

func TestEditOfRecord(t *testing.T) {
	each(t, func(p *place) {
		row, added := p.add("Rina", vals{"size": "1"}, "").ID, id.Random()
		sub := id.New()
		edit := func(rev int64, change []xform.EntityChange, want ...string) {
			p.problems(p.sendRev(Source{Submission: sub, Rev: rev, Device: "a"}, change...), want...)
		}
		first := offline("x", 1, update(row, 1, vals{"size": "2"}))
		edit(1, []xform.EntityChange{first})
		p.is(row, 2, false, vals{"size": "2"})
		// The correction leaves the row alone, and makes the one of a new entry.
		edit(2, []xform.EntityChange{offline("x", 1, update(row, 1, vals{"size": "3"})), create(added, "Salma", vals{"size": "4"})}, "row_kept:households")
		p.is(row, 2, false, vals{"size": "2"})
		p.is(added, 1, false, vals{"size": "4"})
		edit(3, []xform.EntityChange{create(added, "Selma", vals{"size": "5"})}, "row_kept:households")
		p.is(added, 1, false, vals{"size": "4"})
		// Nothing is reported to people when a correction says about the row what the record had said.
		edit(4, []xform.EntityChange{create(added, "Selma", vals{"size": "5"})})
		p.settled(sub, true)
		// The device does not show what the correction said about the row either.
		p.send("a", offline("x", 1, update(row, 2, vals{"size": "2", "phone": "5"})))
		p.is(row, 3, false, vals{"size": "2", "phone": "5"})

		p.read(func(t *store.Tx) error {
			kept, err := p.PassedOver(t, sub, 4)
			var got []string
			for _, k := range kept {
				got = append(got, fmt.Sprintf("%d %s %q %s: %s>%s", k.Revision, k.Name, k.Label, k.Property, k.From, k.To))
			}
			want := []string{`2 households "" size: 2>3`, `3 households "Salma" label: Salma>Selma`, `3 households "Salma" size: 4>5`}
			if !slices.Equal(got, want) {
				p.Errorf("shown to the reviewer: %q", got)
			}
			return err
		})

		// Doing it again changes nothing, and says the same.
		edit(2, []xform.EntityChange{create(id.Random(), "Babu", nil)}, "row_kept:households")
		if n := len(p.rows(p.manager, Query{})); n != 2 {
			t.Errorf("%d rows", n)
		}
	})
}

// overtaken sends a record after a correction of it that a person has let count already, as if both had come
// with these changes. The record has the correction as its second revision then.
func (p *place) overtaken(correction []xform.EntityChange, meanwhile func(), record ...xform.EntityChange) (sub string) {
	p.Helper()
	sub = id.New()
	early := id.New()
	p.problems(p.sendRev(Source{Submission: early, Rev: 1, Device: "a", Waits: true}, correction...))
	p.write(func(t *store.Tx) error { _, err := p.Accept(t, early, []int64{1}); return err })
	meanwhile()
	p.problems(p.sendRev(Source{Submission: sub, Rev: 1, Device: "a", Waits: true}, record...))
	p.write(func(t *store.Tx) error {
		if err := p.Moved(t, early, 1, sub, 2); err != nil {
			return err
		}
		problems, err := p.AcceptLate(t, sub, []int64{1}, 2)
		p.problems(problems)
		return err
	})
	return sub
}

// A phone shows what its record has said about a row, not what the correction has made of it. Its next visit
// goes through at once, and does not undo the correction with values that nobody touched.
func TestVisitAfterRecordOvertakenByItsCorrection(t *testing.T) {
	for _, policy := range []string{"newest", "review"} {
		t.Run(policy, func(t *testing.T) {
			each(t, func(p *place) {
				p.set(store.ListSettings{Conflicts: policy})
				row := p.add("Rina", vals{"size": "1"}, "").ID
				correction := offline("x", 1, update(row, 1, vals{"size": "2", "phone": "6", "village": "Hat"}))
				p.overtaken([]xform.EntityChange{correction}, func() {}, offline("x", 1, update(row, 1, vals{"size": "2", "phone": "5", "village": "Hat"})))
				p.is(row, 2, false, vals{"size": "2", "phone": "6", "village": "Hat"})
				p.problems(p.send("a", offline("x", 1, update(row, 2, vals{"size": "3", "phone": "5", "village": "Hat"}))))
				p.waits()
				// The size is what the phone has shown, so nobody's change gets lost with it.
				p.is(row, 3, false, vals{"size": "3", "phone": "6", "village": "Hat"})
				// Here is something to look at: the visit changes what the correction has changed too.
				p.problems(p.send("a", offline("x", 1, update(row, 3, vals{"size": "3", "phone": "7", "village": "Hat"}))))
				want := map[string]string{"newest": "7", "review": "6"}[policy]
				p.is(row, 4, true, vals{"size": "3", "phone": want, "village": "Hat"})
			})
		})
	}
}

// The same with a row that the record makes.
func TestVisitToRowOfRecordOvertakenByItsCorrection(t *testing.T) {
	each(t, func(p *place) {
		row := id.Random()
		p.overtaken([]xform.EntityChange{create(row, "Selina", vals{"size": "2"})}, func() {}, create(row, "Salma", vals{"size": "2"}))
		visit := offline("x", 0, update(row, 1, vals{"size": "3", "phone": "5"}))
		visit.Label = "Salma"
		p.problems(p.send("a", visit))
		p.waits()
		p.is(row, 2, false, vals{"size": "3", "phone": "5"})
		if e := p.get(row); e.Label != "Selina" {
			t.Errorf("the correction was undone: %q", e.Label)
		}
	})
}

// The record changes the row twice and its correction only once. What was made on top of the second change
// waited for it, and goes on when it turns out that nothing is to be done for it.
func TestRecordOvertakenByItsCorrectionLetsOthersGoOn(t *testing.T) {
	each(t, func(p *place) {
		row, next := p.add("Rina", vals{"size": "1"}, "").ID, id.New()
		sub := p.overtaken([]xform.EntityChange{offline("x", 1, update(row, 1, vals{"size": "2"}))}, func() {
			p.sendAll(next, "a", offline("x", 1, update(row, 3, vals{"phone": "7"})))
			p.waits("earlier")
		}, offline("x", 1, update(row, 1, vals{"size": "2"})), offline("x", 1, update(row, 2, vals{"size": "2", "phone": "5"})))
		p.waits()
		p.is(row, 3, false, vals{"size": "2", "phone": "7"})
		p.settled(sub, true)
		p.settled(next, true)
	})
}

// A record names a row twice, for example in a repeat. The last correction only repeats what the one before it had said
// in either of the two, so the visit in between is newer.
func TestSettledRecordNamesARowTwice(t *testing.T) {
	for _, c := range []struct {
		name                        string
		second, twice, third, again vals
		want                        vals
	}{
		{"two properties", vals{"size": "5"}, vals{"phone": "1"}, vals{"size": "5"}, vals{"phone": "2"}, vals{"size": "7", "phone": "2"}},
		{"one property", vals{"size": "5"}, vals{"size": "6"}, vals{"size": "5"}, vals{"size": "6"}, vals{"size": "7"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			each(t, func(p *place) {
				row, sub := p.add("Rina", vals{"size": "1"}, "").ID, id.New()
				from := func(rev int64, waits bool) Source {
					return Source{Submission: sub, Rev: rev, Device: "a", Waits: waits}
				}
				p.sendRev(from(1, false))
				p.sendRev(from(2, true), offline("x", 1, update(row, 1, c.second)), offline("x", 1, update(row, 1, c.twice)))
				p.sendAll(id.New(), "a", offline("x", 1, update(row, 2, vals{"size": "7"})))
				p.sendRev(from(3, true), offline("x", 1, update(row, 3, c.third)), offline("x", 1, update(row, 3, c.again)))
				p.write(func(t *store.Tx) error {
					if err := p.Settle(t, sub, 3, []int64{2}); err != nil {
						return err
					}
					_, err := p.Accept(t, sub, []int64{3})
					return err
				})
				if e := p.get(row); !maps.Equal(e.Data, c.want) || e.Conflict {
					t.Errorf("%+v", e)
				}
				p.settled(sub, true)
			})
		})
	}
}

// Two revisions of one record are in conflict, and both change the same row of a list.
func TestSettledRecord(t *testing.T) {
	each(t, func(p *place) {
		row, one, other := p.add("Rina", vals{"size": "1"}, "").ID, id.Random(), id.Random()
		sub, next := id.New(), id.New()
		p.sendRev(Source{Submission: sub, Rev: 1, Device: "a"})
		p.sendRev(Source{Submission: sub, Rev: 2, Device: "a", Waits: true}, offline("x", 1, update(row, 1, vals{"size": "5"})), create(one, "Salma", nil))
		p.sendRev(Source{Submission: sub, Rev: 3, Device: "a", Waits: true}, offline("x", 1, update(row, 1, vals{"size": "5", "phone": "1"})), create(other, "Babu", nil))
		p.sendAll(next, "a", offline("x", 1, update(row, 2, vals{"size": "5", "village": "Hat"})))
		p.waits("earlier")
		p.is(row, 1, false, vals{"size": "1"})
		var problems []string
		p.write(func(t *store.Tx) (err error) {
			if err = p.Settle(t, sub, 3, []int64{2}); err != nil {
				return err
			}
			problems, err = p.Accept(t, sub, []int64{3})
			return err
		})
		p.problems(problems)
		// The size is that of the third revision, although the second, which is dropped, had it too.
		if e := p.get(row); e.Data["size"] != "5" || e.Data["phone"] != "1" || e.Data["village"] != "Hat" {
			t.Errorf("%+v", e)
		}
		p.is(other, 1, false, vals{})
		p.read(func(t *store.Tx) error {
			if _, err := t.EntityByID(p.list.ID, one); err == nil {
				p.Error("a row of the revision that does not count was made")
			}
			return nil
		})
		p.settled(sub, true)
		p.settled(next, true)
		p.waits()

		// People go back to the second after all. The list has moved on, and so does the phone.
		p.write(func(t *store.Tx) (err error) {
			if err = p.Settle(t, sub, 2, nil); err != nil {
				return err
			}
			problems, err = p.Accept(t, sub, []int64{2})
			return err
		})
		p.problems(problems, "row_kept:households")
		p.send("a", offline("x", 1, update(row, 3, vals{"size": "6"})))
		p.waits()
		p.is(row, 4, false, vals{"size": "6", "phone": "1", "village": "Hat"})
	})
}

// A list that takes new rows only from approved records takes them as the record is when it is approved.
func TestApprovalOfCorrectedRecord(t *testing.T) {
	each(t, func(p *place) {
		p.set(store.ListSettings{Approval: true})
		first, second := id.Random(), id.Random()
		sub := id.New()
		edit := func(rev int64, changes ...xform.EntityChange) {
			p.problems(p.sendRev(Source{Submission: sub, Rev: rev, Device: "a"}, changes...))
		}
		edit(1, create(first, "Rina", vals{"size": "1"}), create(second, "Salma", nil))
		p.waits("approval", "approval")
		p.send("a", offline("x", 0, update(first, 1, vals{"size": "1", "phone": "5"})))
		edit(2, create(first, "Rina Begum", vals{"size": "2"}))
		p.waits("create", "approval")
		review := func() {
			p.write(func(t *store.Tx) error {
				problems, err := p.Reviewed(t, sub, "approved", p.manager)
				p.problems(problems)
				return err
			})
		}
		review()
		// The device showed a size of 1 and has not touched it.
		p.is(first, 2, false, vals{"size": "2", "phone": "5"})
		if n := len(p.rows(p.manager, Query{})); n != 1 {
			t.Errorf("%d rows; the second was taken out of the record", n)
		}

		// A correction without any row leaves none to approve, until a person goes back to the one before.
		third := id.Random()
		sub = id.New()
		edit(1, create(third, "Babu", nil))
		edit(2)
		p.waits()
		p.settled(sub, true)
		p.write(func(t *store.Tx) error {
			if err := p.Settle(t, sub, 1, nil); err != nil {
				return err
			}
			_, err := p.Accept(t, sub, []int64{1})
			return err
		})
		p.waits("approval")
		review()
		p.is(third, 1, false, vals{})
	})
}

// Somebody who may not change the list corrects a record whose new rows wait for its approval. They wait on, and
// whoever approves the record decides about what was corrected, if they may.
func TestApprovalOfRecordCorrectedWithoutRightsToTheList(t *testing.T) {
	each(t, func(p *place) {
		limited := p.person("Rahim", "data-manager", authz.Rows{Kind: "match", Field: "district", Property: "area"}, vals{"area": "Hat"})
		kamal := p.person("Kamal", "collector", authz.Rows{Kind: "own"}, nil)
		p.form("visit", "project", "[]", p.list.ID)
		p.set(store.ListSettings{Approval: true, Access: "owner"})
		// corrected is a record with two new rows. The correction changes one of them, and names a third.
		corrected := func() (sub, one, two, more string) {
			sub, one, two, more = id.New(), id.Random(), id.Random(), id.Random()
			p.problems(p.sendRev(Source{Submission: sub, Rev: 1, Account: kamal.Account, Device: "phone"}, create(one, "Karin", nil), create(two, "Tuli", vals{"size": "1"})))
			p.problems(p.from(kamal, "phone", offline("x", 0, update(one, 1, vals{"phone": "5"}))))
			p.problems(p.sendRev(Source{Submission: sub, Rev: 2, Account: limited.Account}, create(one, "Karim", nil), create(two, "Tuli", vals{"size": "1"}), create(more, "Babu", nil)))
			p.waits("create", "approval", "approval", "approval")
			return sub, one, two, more
		}
		approve := func(sub string, who authz.Principal, want ...string) {
			t.Helper()
			p.write(func(t *store.Tx) error {
				problems, err := p.Reviewed(t, sub, "approved", who)
				p.problems(problems, want...)
				return err
			})
		}
		sub, one, _, more := corrected()
		approve(sub, p.manager)
		p.waits()
		p.is(one, 2, false, vals{"phone": "5"})
		if e := p.get(one); e.Label != "Karim" {
			t.Errorf("%+v", e)
		}
		// The rows that the phone has registered are its own, also those that the office has corrected.
		if got := p.deviceSees(kamal, p.list.ID); !slices.Equal(got, []string{"Karim", "Tuli"}) {
			t.Errorf("the phone gets %q", got)
		}
		if e := p.get(more); e.Owner != limited.Account {
			t.Errorf("%+v", e)
		}

		// What the correction has left as it was is not its doing.
		sub, one, two, _ := corrected()
		approve(sub, limited, "row_outside:households")
		p.waits("create", "outside", "outside")
		p.is(two, 1, false, vals{"size": "1"})
		h := p.held()
		p.apply(h[1], "")
		p.apply(h[2], "")
		p.is(one, 2, false, vals{"phone": "5"})
		p.waits()
	})
}

// What waits for something about a row goes to a person as soon as the row is deleted.
func TestRowDeletedWhileChangesWait(t *testing.T) {
	each(t, func(p *place) {
		row := p.add("Rina", vals{"size": "1"}, "").ID
		p.send("a", offline("x", 1, update(row, 2, vals{"size": "3"})))
		p.clock.Add(time.Minute)
		p.must(p.DeleteRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, row, ""))
		if h := p.waits("deleted"); h[0].ExpiresAt > p.clock.Now().UnixMilli() {
			t.Errorf("%+v", h)
		}
		// The change before it comes, and waits beside it.
		p.problems(p.send("a", offline("x", 1, update(row, 1, vals{"size": "2"}))), "row_deleted:households")
		h := p.waits("deleted", "deleted")
		_, err := p.RestoreRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, row, "")
		p.must(err)
		p.apply(h[0], "")
		p.apply(h[1], "")
		p.is(row, 5, false, vals{"size": "3"})
	})
}

func TestListDeletedWhileChangesWait(t *testing.T) {
	each(t, func(p *place) {
		sub, held := id.New(), id.New()
		p.sendAll(sub, "a", update(id.Random(), 1, vals{"size": "3"}))
		p.sendRev(Source{Submission: held, Rev: 1, Device: "a", Waits: true}, create(id.Random(), "Rina", nil))
		p.settled(sub, false)
		p.must(p.DeleteList(ctx, p.may(p.manager, authz.ListManage), p.list.ID, ""))
		p.settled(sub, true)
		p.settled(held, true)
		p.write(func(t *store.Tx) error {
			problems, err := p.Accept(t, held, []int64{1})
			p.problems(problems, "list_unknown:households")
			return err
		})
	})
}

func TestRecordPurgedWhileChangesWait(t *testing.T) {
	each(t, func(p *place) {
		row := p.add("Rina", vals{"size": "1"}, "").ID
		sub := id.New()
		p.sendRev(Source{Submission: sub, Rev: 1, Device: "a", Waits: true}, offline("x", 1, update(row, 1, vals{"size": "2"})))
		p.send("a", offline("x", 1, update(row, 2, vals{"phone": "5"})))
		p.waits("earlier")
		p.write(func(t *store.Tx) error { return p.Purge(t, sub) })
		p.waits()
		p.is(row, 2, false, vals{"size": "1", "phone": "5"})
		p.read(func(t *store.Tx) error {
			var left int64
			err := t.Row(`SELECT COUNT(*) FROM entity_changes WHERE submission_id = ? AND CAST(data AS TEXT) <> '{}'`, []any{sub}, &left)
			if left != 0 {
				p.Error("answers of the record are still here")
			}
			return err
		})
	})
}

// A row waits for the approval of its record as long as that takes. Once the record is rejected, those
// that build on the row are as old as they are.
func TestWaitingForRejectedRecord(t *testing.T) {
	each(t, func(p *place) {
		p.set(store.ListSettings{Approval: true})
		row, sub, next := id.Random(), id.New(), id.New()
		form := p.form("f", "project", "[]")
		p.record(sub, form)
		p.sendAll(sub, "a", create(row, "Rina", nil))
		p.sendAll(next, "a", offline("x", 0, update(row, 1, vals{"size": "2"})))
		p.clock.Add(HoldFor + time.Minute)
		due := func(want int64) {
			t.Helper()
			p.read(func(t *store.Tx) error {
				n, err := t.ListCounts([]string{p.list.ID}, p.clock.Now().UnixMilli())
				if n[p.list.ID].Due != want {
					p.Errorf("%d changes for a person, want %d", n[p.list.ID].Due, want)
				}
				return err
			})
		}
		if h := p.waits("approval", "create"); h[1].ExpiresAt != 0 {
			t.Errorf("%+v", h[1])
		}
		due(0)
		p.settled(sub, false)
		p.write(func(t *store.Tx) error {
			return t.MustChange(`UPDATE submissions SET review = 'rejected' WHERE id = ?`, sub)
		})
		due(1)
		if h := p.waits("create"); h[0].ExpiresAt == 0 || h[0].ExpiresAt > p.clock.Now().UnixMilli() {
			t.Errorf("%+v", h[0])
		}
		p.settled(sub, true)
		p.settled(next, false)
	})
}

// A phone hears of a record again at the moment when nothing in it waits any more, and not before.
func TestDeviceHearsWhenAllIsDealtWith(t *testing.T) {
	each(t, func(p *place) {
		one, two, other := id.Random(), id.Random(), id.Random()
		sub := id.New()
		p.record(sub, p.form("f", "project", "[]"))
		p.sendAll(sub, "a", update(one, 1, vals{"size": "2"}), update(two, 1, vals{"size": "2"}), update(other, 1, vals{"size": "2"}))
		heard := func(want int64) {
			t.Helper()
			p.write(func(t *store.Tx) error {
				var n int64
				if err := t.Row(`SELECT COUNT(*) FROM changes WHERE kind = 'submission' AND object_id = ?`, []any{sub}, &n); err != nil {
					return err
				}
				if n != want {
					p.Errorf("told %d times, want %d", n, want)
				}
				_, err := t.Exec(`DELETE FROM changes WHERE kind = 'submission'`)
				return err
			})
		}
		p.send("b", create(one, "Rina", nil))
		heard(0)
		h := p.waits("create", "create")
		p.drop(h[0])
		heard(0)
		p.apply(h[1], "Salma")
		p.settled(sub, true)
		heard(1)
	})
}

// Phones that make and change rows for weeks without internet, records that come in any order, and people
// who carry out or drop what they find waiting. In the end everything is dealt with, and every property has
// the value that its phone gave it last, also when that was none, or one that it had had before.
func TestAnyOrderWithPeopleDeciding(t *testing.T) {
	each(t, func(p *place) {
		r := rand.New(rand.NewPCG(3, 4))
		for range 25 {
			row, want := id.Random(), vals{}
			some := func(properties ...string) vals {
				values := vals{}
				for _, name := range properties {
					if r.IntN(3) > 0 {
						values[name] = []string{"", "1", "2"}[r.IntN(3)]
					}
				}
				maps.Copy(want, values)
				return values
			}
			post := []xform.EntityChange{create(row, "Rina", some("size", "phone"))}
			for i := range 5 {
				post = append(post, offline("x"+row, 0, update(row, int64(i+1), some("size", "phone"))))
			}
			for i := range 3 { // another phone that has got the row, and may send before the first one does
				post = append(post, offline("y"+row, 1, update(row, int64(i+1), some("village"))))
			}
			maps.DeleteFunc(want, func(_, value string) bool { return value == "" })
			asked := fmt.Sprintf("%+v", post)
			r.Shuffle(len(post), func(i, j int) { post[i], post[j] = post[j], post[i] })
			var subs []string
			var order []string
			for _, c := range post {
				sub := id.New()
				subs = append(subs, sub)
				p.sendAll(sub, c.Branch, c)
				order = append(order, c.Branch[:min(1, len(c.Branch))]+strconv.FormatInt(c.Base, 10))
				if h := p.held(); len(h) > 0 && r.IntN(3) == 0 {
					p.apply(h[r.IntN(len(h))], "Rina")
					order = append(order, "!")
				}
			}
			e := p.get(row)
			if !maps.Equal(e.Data, want) || e.Label != "Rina" || e.Conflict {
				t.Errorf("%+v, want %v after %s", e, want, asked)
			}
			p.waits()
			for _, sub := range subs {
				p.settled(sub, true)
			}
			if t.Failed() {
				t.Fatal(order)
			}
		}
	})
}
