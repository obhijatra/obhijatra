// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The race detector makes this many times slower, and there is nothing in it for the detector.

//go:build !race

package osp_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/entities"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/osp/osptest"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// TestLongListOnManyPhones has a list with 100,000 rows and 50 phones, all at work at the same time.
func TestLongListOnManyPhones(t *testing.T) {
	if testing.Short() {
		t.Skip("fills a list with 100,000 rows")
	}
	eachOffice(t, func(t *testing.T, o *office) {
		const rows, phones, pages = 100_000, 50, 4
		took := func(what string, n int, start time.Time) time.Duration {
			all := time.Since(start)
			t.Logf("%-44s %6d in %8v, one in %v", what, n, all.Round(time.Millisecond), (all / time.Duration(n)).Round(time.Microsecond))
			return all / time.Duration(n)
		}
		var file strings.Builder
		file.WriteString("label,wells,phone\n")
		for i := range rows - 1 {
			fmt.Fprintf(&file, "গ্রাম %d,%d,017%08d\n", i*7919%rows, i%9, i*31)
		}
		start := time.Now()
		res, err := o.lists.Import(ctx, o.may(authz.ListEdit), o.list.ID, strings.NewReader(file.String()), entities.ImportOptions{Format: "csv"}, "")
		o.must(err)
		took("rows imported", res.Created, start)

		cs := make([]*osptest.Client, phones)
		copies := make([]osptest.Copy, phones)
		for i := range cs {
			person, _ := testkit.Person(t, o.s, fmt.Sprint("Collector ", i), "collector", o.project)
			cs[i] = o.phone(person)
		}
		// atOnce lets every phone do something at the same time.
		atOnce := func(what string, n int, do func(i int) error) time.Duration {
			t.Helper()
			errs := make([]error, phones)
			start := time.Now()
			var wg sync.WaitGroup
			for i := range cs {
				wg.Go(func() { errs[i] = do(i) })
			}
			wg.Wait()
			for _, err := range errs {
				o.must(err)
			}
			return took(what, phones*n, start)
		}

		start = time.Now()
		o.sync(cs[0], &copies[0])
		page := took("pages, the whole list for one phone", copies[0].Pages, start)
		if n := len(copies[0].Objects); n < rows {
			t.Fatalf("the phone has %d objects", n)
		}
		atOnce("pages, all phones at once", pages, func(i int) error {
			if i == 0 {
				return nil
			}
			cursor := ""
			for range pages {
				p, err := cs[i].Pull(ctx, cursor, 0)
				if err != nil {
					return err
				}
				cursor = p.Cursor
			}
			return nil
		})

		// Everybody changes a row of their own twice without internet, and all of them the same one.
		var own []store.Entity
		o.read(func(t *store.Tx) error {
			keys, err := t.EntityKeys(o.list, store.EveryRow(), o.village.Key, phones)
			if err != nil {
				return err
			}
			found, err := t.EntitiesByKey(keys)
			for _, k := range keys {
				own = append(own, found[k])
			}
			return err
		})
		var records [phones][]osptest.Package
		for i, c := range cs {
			branch := id.Random()
			for _, v := range []answers{
				{Name: "2", Row: own[i].ID, Base: own[i].Version + 1, Wells: "12", Branch: branch, Trunk: own[i].Version},
				{Name: "1", Row: own[i].ID, Base: own[i].Version, Wells: "11", Branch: branch, Trunk: own[i].Version},
				{Name: "3", Row: o.village.ID, Base: 1, Wells: fmt.Sprint(20 + i), Phone: ""},
			} {
				records[i] = append(records[i], o.pack(c, v))
			}
		}
		record := atOnce("records with a change to a list", 3, func(i int) error {
			for _, p := range records[i] {
				r, err := cs[i].Push(ctx, p, 1<<20)
				if err == nil && r.Status != "accepted" {
					err = fmt.Errorf("record was %s: %s", r.Status, r.Reason)
				}
				if err != nil {
					return err
				}
			}
			return nil
		})
		o.read(func(t *store.Tx) error {
			found, err := t.EntitiesByID(o.list.ID, []string{own[7].ID, o.village.ID})
			if e := found[own[7].ID]; e.Version != 3 || e.Data["wells"] != "12" || e.Conflict {
				o.t.Errorf("own row: %+v", e)
			}
			if e := found[o.village.ID]; e.Version != 1+phones || !e.Conflict {
				o.t.Errorf("the row that everybody changed: %+v", e)
			}
			return err
		})
		start = time.Now()
		before := copies[0].Pages
		o.sync(cs[0], &copies[0])
		took("pages with what changed", copies[0].Pages-before, start)
		if got := string(copies[0].Objects["entity/"+own[7].Key]); !strings.Contains(got, `"version":3`) {
			t.Errorf("the phone has %s", got)
		}
		// On an idle machine both take some hundredths of a second; the rest is room for a busy one.
		if page > time.Second || record > time.Second {
			t.Errorf("a page took %v and a record %v", page, record)
		}
	})
}
