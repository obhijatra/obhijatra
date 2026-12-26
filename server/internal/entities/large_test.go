// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The race detector makes this many times slower, and there is nothing in it for the detector.

//go:build !race

package entities

import (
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
