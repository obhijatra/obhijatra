// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build !race

package entities

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// Everybody else waits while the server takes in a record, and gives up after 30 seconds. On a computer that has
// nothing else to do, a record with 5,000 changes takes a second or two, and a few seconds if others have waited
// for it. The limits here are wider, since many tests run beside each other.
const forLarge = 30 * time.Second

func (p *place) within(longest time.Duration, what string, fn func() []string) (problems []string) {
	p.Helper()
	began := time.Now()
	problems = fn()
	if took := time.Since(began); took > longest {
		p.Errorf("%s: everybody else has waited for %.1f s, and not more than %.1f s are right", what, took.Seconds(), longest.Seconds())
	}
	return problems
}

// notMuchLongerThan says how long a record may take that asks for as many changes as an ordinary one, however much
// was sent before.
func (p *place) notMuchLongerThan(ordinary func() []string) time.Duration {
	began := time.Now()
	ordinary()
	return max(8*time.Second, 5*time.Since(began))
}

func newRows(n int) []string {
	rows := make([]string, n)
	for i := range rows {
		rows[i] = id.Random()
	}
	return rows
}

// eachRow asks for the same number of changes to each row.
func eachRow(rows []string, times int, change func(row string, i int) xform.EntityChange) (all []xform.EntityChange) {
	for _, r := range rows {
		for i := range times {
			all = append(all, change(r, i))
		}
	}
	return all
}

func named(label string) func(string, int) xform.EntityChange {
	return func(row string, i int) xform.EntityChange {
		return create(row, label+" "+strconv.Itoa(i), vals{"village": "Char", "size": strconv.Itoa(i)})
	}
}

func (p *place) count(query string, args ...any) (n int64) {
	p.Helper()
	p.read(func(t *store.Tx) error { return t.Row(query, args, &n) })
	return n
}

// A record of less than 1 MB names 50 rows 100 times each, and is corrected over and over.
func TestCorrectionsOfARecordThatNamesRowsManyTimes(t *testing.T) {
	for _, approval := range []bool{false, true} {
		t.Run(fmt.Sprint("approval ", approval), func(t *testing.T) {
			each(t, func(p *place) {
				p.set(store.ListSettings{Approval: approval})
				rows, sub := newRows(50), id.New()
				send := func(rev int64) []string {
					return p.sendRev(Source{Submission: sub, Rev: rev, Device: "a"}, eachRow(rows, 100, named(fmt.Sprint("Rina ", rev)))...)
				}
				longest := p.notMuchLongerThan(func() []string { return send(1) })
				for rev := int64(2); rev <= 8; rev++ {
					p.within(longest, fmt.Sprint("revision ", rev), func() []string { return send(rev) })
				}
				want := int64(50)
				if approval {
					want = 0
				}
				if n := p.count(`SELECT COUNT(*) FROM entities WHERE list_id = ?`, p.list.ID); n != want {
					p.Errorf("%d rows, want %d", n, want)
				}
			})
		})
	}
}

// Many records make the same rows, and then one makes and changes them at once. Such a change has to be compared
// with what the phone had made.
func TestRecordsThatMakeAndChangeTheSameRowsManyTimes(t *testing.T) {
	each(t, func(p *place) {
		rows := newRows(50)
		makes := func() []string { return p.sendAll(id.New(), "a", eachRow(rows, 100, named("Rina"))...) }
		longest := p.notMuchLongerThan(makes)
		for range 7 {
			p.within(longest, "rows made again", makes)
		}
		p.within(longest, "made and changed", func() []string {
			return p.sendAll(id.New(), "a", eachRow(rows, 100, func(row string, i int) xform.EntityChange {
				c := offline("x", 0, update(row, 0, vals{"size": strconv.Itoa(i)}))
				c.Create, c.Label = true, "Rina"
				return c
			})...)
		})
	})
}

// A phone's changes to a row are looked at again for each new one. When that gets too much, the rest of the
// record stays out of the list, and whoever reviews it hears of that.
func TestLongRunOfChangesToManyRows(t *testing.T) {
	each(t, func(p *place) {
		rows := newRows(50)
		p.problems(p.sendAll(id.New(), "a", eachRow(rows, 1, named("Rina"))...))
		var problems []string
		for n := range 4 {
			sub := id.New()
			problems = p.within(forLarge, fmt.Sprint("record ", n+1), func() []string {
				return p.sendAll(sub, "a", eachRow(rows, 100, func(row string, i int) xform.EntityChange {
					return offline("x", 0, update(row, int64(n*100+i+1), vals{"size": strconv.Itoa(i)}))
				})...)
			})
			kept := p.count(`SELECT COUNT(*) FROM entity_changes WHERE submission_id = ?`, sub)
			if whole := len(problems) == 0; whole != (kept == 5000) || kept < 1000 {
				p.Errorf("record %d: %d changes are kept, %v", n+1, kept, problems)
			}
		}
		p.problems(problems, "too_many_rows:households")
	})
}

// Changes of other records that waited for the rows of one take what that record leaves, so that it goes into the
// list whole. The rest goes on waiting for the next change to its row.
func TestRecordComesAfterVeryManyChangesToItsRows(t *testing.T) {
	each(t, func(p *place) {
		rows := newRows(100)
		for n := range 2 {
			p.problems(p.sendAll(id.New(), "a", eachRow(rows, 50, func(row string, i int) xform.EntityChange {
				return offline("x", 0, update(row, int64(n*50+i+1), vals{"size": strconv.Itoa(i)}))
			})...))
		}
		p.problems(p.within(forLarge, "the rows", func() []string { return p.sendAll(id.New(), "a", eachRow(rows, 1, named("Rina"))...) }))
		if n := p.count(`SELECT COUNT(*) FROM entities WHERE list_id = ?`, p.list.ID); n != 100 {
			p.Errorf("%d rows", n)
		}
		p.is(rows[0], 101, false, vals{"village": "Char", "size": "49"})
		p.is(rows[99], 1, false, vals{"village": "Char", "size": "0"})
		p.problems(p.send("b", offline("y", 1, update(rows[99], 1, vals{"phone": "7"}))))
		p.is(rows[99], 102, false, vals{"village": "Char", "size": "49", "phone": "7"})
	})
}

// A census of a district comes in one record, and is corrected and approved. All of it goes into the list.
func TestLargeRecordGoesThroughWhole(t *testing.T) {
	for _, approval := range []bool{false, true} {
		t.Run(fmt.Sprint("approval ", approval), func(t *testing.T) {
			each(t, func(p *place) {
				p.set(store.ListSettings{Approval: approval})
				rows, sub := newRows(MaxChanges), id.New()
				census := func(rev int64, label string) []string {
					return p.within(forLarge, label, func() []string {
						return p.sendRev(Source{Submission: sub, Rev: rev, Device: "a"}, eachRow(rows, 1, named(label))...)
					})
				}
				p.problems(census(1, "Rina"))
				if !approval {
					p.problems(census(2, "Salma"), "row_kept:households")
				} else {
					p.problems(census(2, "Salma"))
					p.problems(p.within(forLarge, "approval", func() (problems []string) {
						p.write(func(t *store.Tx) (err error) {
							problems, err = p.Reviewed(t, sub, "approved", p.manager)
							return err
						})
						return problems
					}))
				}
				want := map[bool]string{false: "Rina 0", true: "Salma 0"}[approval]
				if n := p.count(`SELECT COUNT(*) FROM entities WHERE list_id = ? AND label = ?`, p.list.ID, want); n != MaxChanges {
					p.Errorf("%d rows are %q", n, want)
				}
				p.problems(p.within(forLarge, "visits", func() []string {
					return p.sendAll(id.New(), "a", eachRow(rows, 1, func(row string, _ int) xform.EntityChange {
						return offline("x", 0, update(row, 1, vals{"size": "9"}))
					})...)
				}))
				if n := p.count(`SELECT COUNT(*) FROM entities WHERE list_id = ? AND version = 2`, p.list.ID); n != MaxChanges {
					p.Errorf("%d rows were changed", n)
				}
			})
		})
	}
}

// So does a record that changes 100 rows on which the phone has worked for a long time.
func TestRecordChangesManyRowsWithALongHistory(t *testing.T) {
	each(t, func(p *place) {
		rows := newRows(100)
		p.problems(p.sendAll(id.New(), "a", eachRow(rows, 1, named("Rina"))...))
		visits := func(first, times int) []string {
			return p.within(forLarge, "visits", func() []string {
				return p.sendAll(id.New(), "a", eachRow(rows, times, func(row string, i int) xform.EntityChange {
					return offline("x", 0, update(row, int64(first+i), vals{"size": strconv.Itoa(first + i)}))
				})...)
			})
		}
		for n := range 10 {
			p.problems(visits(1+n*10, 10))
		}
		p.problems(visits(101, 1))
		if n := p.count(`SELECT COUNT(*) FROM entities WHERE list_id = ? AND version = 102`, p.list.ID); n != 100 {
			p.Errorf("%d rows were changed", n)
		}
	})
}

// Corrections that leave the rows as they are do not add up to a record that does not get in any more.
func TestLargeRecordCorrectedManyTimes(t *testing.T) {
	each(t, func(p *place) {
		p.set(store.ListSettings{Approval: true})
		rows, sub := newRows(MaxChanges), id.New()
		census := func(rev int64) []string {
			return p.within(forLarge, fmt.Sprint("revision ", rev), func() []string {
				return p.sendRev(Source{Submission: sub, Rev: rev, Device: "a"}, eachRow(rows, 1, named("Rina"))...)
			})
		}
		p.problems(census(1))
		// As if ten corrections had come since then.
		p.write(func(t *store.Tx) error {
			for rev := 2; rev <= 11; rev++ {
				if _, err := t.Exec(`INSERT INTO entity_changes (id, list_id, entity_id, submission_id, rev, again, state, reason, may_create, may_update, base_version, trunk_version, label, data, account_id, device_id, made_at, held_at, touched)
					SELECT id || '-' || ?, list_id, entity_id, submission_id, ?, 1, 'dropped', 'replaced', may_create, may_update, base_version, trunk_version, label, data, account_id, device_id, made_at, held_at, touched
					FROM entity_changes WHERE submission_id = ? AND rev = 1`, strconv.Itoa(rev), rev, sub); err != nil {
					return err
				}
			}
			return nil
		})
		p.problems(census(12))
		if n := p.count(`SELECT COUNT(*) FROM entity_changes WHERE list_id = ? AND state = 'waiting' AND rev = 12`, p.list.ID); n != MaxChanges {
			p.Errorf("%d rows wait for the approval", n)
		}
	})
}
