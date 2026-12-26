// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The race detector makes this many times slower, and there is nothing in it for the detector.

//go:build !race

package entities

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// A small record must not be able to fill the disk by changing a large row over and over, and pages
// with large rows must not fill the memory.
func TestLargeRows(t *testing.T) {
	each(t, func(p *place) {
		row := id.Random()
		large := strings.Repeat("a", MaxRow-1000)
		p.problems(p.send("a", create(row, "Rina", vals{"village": large})))
		many := make([]xform.EntityChange, 200)
		for i := range many {
			many[i] = update(row, int64(i+1), vals{"size": strconv.Itoa(i)})
		}
		p.problems(p.sendAll(id.New(), "a", many...), "too_many_rows:households")
		if v := p.get(row).Version; v < 50 || v > 70 {
			t.Errorf("%d versions", v)
		}
		steps := p.history(row)
		if len(steps) < 2 || len(steps) > 6 {
			t.Errorf("%d versions of 1 MiB in one page", len(steps))
		}

		for i := range 7 {
			p.add("Large "+strconv.Itoa(i), vals{"village": large}, "")
		}
		seen := 0
		for after := ""; ; {
			p.read(func(t *store.Tx) error {
				rows, next, err := p.Rows(t, p.may(p.manager, authz.ListRead), p.list.ID, Query{After: after})
				if len(rows) > 6 {
					p.Errorf("%d rows of 1 MiB in one page", len(rows))
				}
				seen, after = seen+len(rows), next
				return err
			})
			if after == "" {
				break
			}
		}
		if seen != 8 {
			t.Errorf("%d rows", seen)
		}
	})
}

// Reading counts like writing: a small record must not keep everybody else waiting by naming large rows whose
// history has to be looked at.
func TestLargeRowsThatARecordMayNotChange(t *testing.T) {
	each(t, func(p *place) {
		kamal := p.person("Kamal", "collector", authz.Rows{Kind: "own"}, vals{"area": "Hat"})
		p.set(byArea)
		// far makes a row outside the person's area that only records of theirs have changed, 100 times.
		far := func(size int) string {
			row, r := id.Random(), rand.New(rand.NewPCG(1, 2))
			text := make([]byte, size) // PostgreSQL would make little of one letter
			for i := range text {
				text[i] = byte('a' + r.IntN(26))
			}
			p.problems(p.from(kamal, "phone", create(row, "Far", vals{"village": "Char", "phone": string(text)})))
			p.write(func(t *store.Tx) error {
				for version := 2; version <= 100; version++ {
					_, err := t.Exec(`INSERT INTO entity_versions (entity, version, action, label, data, changed, source, account_id, at)
						SELECT v.entity, ?, 'update', v.label, v.data, v.changed, v.source, v.account_id, v.at FROM entity_versions v JOIN entities e ON e.id = v.entity WHERE e.entity_id = ? AND v.version = 1`, version, row)
					if err != nil {
						return err
					}
				}
				return t.MustChange(`UPDATE entities SET version = 100 WHERE entity_id = ?`, row)
			})
			return row
		}
		sends := func(changes func(i int) xform.EntityChange) (problems []string, kept int64) {
			sub := id.New()
			var many []xform.EntityChange
			for i := range 100 {
				many = append(many, changes(i))
			}
			problems = p.sendRev(Source{Submission: sub, Rev: 1, Account: kamal.Account, Device: "phone"}, many...)
			p.read(func(t *store.Tx) error {
				return t.Row(`SELECT COUNT(*) FROM entity_changes WHERE submission_id = ?`, []any{sub}, &kept)
			})
			return problems, kept
		}

		// Whether they may change the row is found out once, however many changes there are.
		row := far(200_000)
		problems, kept := sends(func(i int) xform.EntityChange { return update(row, 100, vals{"size": strconv.Itoa(i)}) })
		p.problems(problems, "row_outside:households")
		if kept != 100 {
			t.Errorf("%d changes are kept", kept)
		}
		// And not for many rows of 1 MB.
		large := far(MaxRow - 1000)
		rows := []string{large, row}
		problems, kept = sends(func(i int) xform.EntityChange { return update(rows[i%2], 100, vals{"size": strconv.Itoa(i)}) })
		p.problems(problems, "row_outside:households", "too_many_rows:households")
		if kept != 1 {
			t.Errorf("%d changes are kept", kept)
		}

		// The versions that the changes were made on count too, although the row itself has become small.
		_, err := p.ChangeRow(ctx, p.may(p.manager, authz.ListEdit), p.list.ID, large, RowChange{Version: 100, Data: vals{"phone": "", "village": "Hat"}}, "")
		p.must(err)
		problems, kept = sends(func(i int) xform.EntityChange { return update(large, int64(i+1), vals{"size": strconv.Itoa(i)}) })
		p.problems(problems, "too_many_rows:households")
		if kept < 50 || kept > 70 {
			t.Errorf("%d changes are kept", kept)
		}
		// Those made on one version have it read once.
		problems, _ = sends(func(i int) xform.EntityChange {
			return offline("x", 1, update(large, int64(i+1), vals{"size": strconv.Itoa(i)}))
		})
		p.problems(problems)
	})
}
