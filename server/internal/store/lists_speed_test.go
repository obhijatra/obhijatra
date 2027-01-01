// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The race detector makes this many times slower, and there is nothing in it for the detector.

//go:build !race

package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// TestRowsOfOnePersonInALongList has a list with 100,000 rows, of which everybody gets 200 to 800, and one person
// with 10,000 more.
func TestRowsOfOnePersonInALongList(t *testing.T) {
	if testing.Short() {
		t.Skip("fills lists with 100,000 rows")
	}
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		const rows, more, people, page = 100_000, 10_000, 500, 500 // 31 and 500 have no common factor
		project := testkit.Project(t, s, "Test")
		who := make([]string, people+1)
		for i := range who {
			a, _ := testkit.Person(t, s, fmt.Sprint("Collector ", i), "", "")
			who[i] = a.ID
		}
		area := func(i int) string { return fmt.Sprintf("area-%03d", i%people) }
		village := func(i int) string { return "Char " + area(i) } // all of them begin with the same word
		fill := func(name string, set store.ListSettings, value func(i int) string) store.List {
			l := store.List{ID: id.New(), Project: project, Name: name, Title: name, Properties: []string{"area", "head"}, Settings: json.RawMessage(store.JSON(set)), CreatedAt: 1}
			start := time.Now()
			err := s.DB.Write(context.Background(), func(tx *store.Tx) error {
				if err := errors.Join(tx.LockLists(), tx.CreateList(l)); err != nil {
					return err
				}
				writes := make([]store.EntityWrite, 0, 1000)
				for i := range rows + more {
					var owner, area string
					if i%11 == 10 {
						owner, area = who[people], "large"
					} else {
						i -= i / 11 // so that the others have 0 to 99,999
						owner, area = who[i*31%people], value(i)
					}
					writes = append(writes, newRow(l, fmt.Sprintf("Household %d", i*7919%rows), owner, map[string]string{"area": area, "head": fmt.Sprintf("Head of household %d", i)}))
					if len(writes) == cap(writes) {
						if err := tx.SaveEntities(l, writes); err != nil {
							return err
						}
						writes = writes[:0]
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%-28s filled in %v", name, time.Since(start).Round(time.Millisecond))
			return l
		}
		// measure reads what a phone gets, page by page, and the first page of the website, for some people. It
		// returns how long one page for a phone took.
		measure := func(name string, l store.List, may func(i int) store.RowAccess, asked, want int) time.Duration {
			t.Helper()
			var pull, look time.Duration
			pages, n := 0, 0
			err := s.DB.Read(context.Background(), func(tx *store.Tx) error {
				for i := range asked {
					start := time.Now()
					for after := ""; ; pages++ {
						keys, err := tx.EntityKeys(l, may(i*17), after, page)
						if err != nil {
							return err
						}
						n += len(keys)
						if len(keys) < page {
							pages++
							break
						}
						after = keys[len(keys)-1]
					}
					pull += time.Since(start)
					start = time.Now()
					if err := tx.EachEntity(l, may(i*17), store.EntityQuery{Limit: 50}, func(store.Entity, store.EntityCursor) error { return nil }); err != nil {
						return err
					}
					look += time.Since(start)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if n != asked*want {
				t.Errorf("%s: %d rows for %d people, want %d", name, n, asked, asked*want)
			}
			t.Logf("%-28s a page for a phone %8v, a page of the website %8v", name, (pull / time.Duration(pages)).Round(10*time.Microsecond), (look / time.Duration(asked)).Round(10*time.Microsecond))
			// On an idle machine these are some thousandths of a second; the rest is room for a busy one.
			if pull/time.Duration(pages) > time.Second || look/time.Duration(asked) > time.Second {
				t.Errorf("%s: %v for a phone and %v for the website", name, pull/time.Duration(pages), look/time.Duration(asked))
			}
			return pull / time.Duration(pages)
		}

		one := fill("one", store.ListSettings{Access: "match", Property: "area", PersonProperty: "area"}, area)
		own := func(i int) store.RowAccess { return store.OwnRows(who[i]) }
		match := func(i int) store.RowAccess { return store.MatchingRows("area", area(i+1)) }
		both := func(i int) store.RowAccess { return own(i).Or(match(i)) }
		measure("their own", one, own, 20, rows/people)
		measure("one value", one, match, 20, rows/people)
		measure("their own, or one value", one, both, 20, 2*rows/people)
		measure("their own, and many", one, func(int) store.RowAccess { return store.OwnRows(who[people]) }, 1, more)
		measure("one value of many rows", one, func(int) store.RowAccess { return store.MatchingRows("area", "large") }, 1, more)
		several := fill("several", store.ListSettings{Access: "both", Property: "area", PersonProperty: "area", Several: true}, func(i int) string {
			return area(i) + " " + area(i+2+i%7) + " " + village(i+250)
		})
		measure("one of several, of many rows", several, func(int) store.RowAccess { return store.MatchingRows("area", "large") }, 1, more)
		single := measure("one of several values", several, match, 20, 3*rows/people)
		measure("their own, or one of several", several, both, 20, 4*rows/people)
		words := func(i int) store.RowAccess { return store.MatchingRows("area", village(i+1)) }
		// Opening every row that has the word "Char" would take about a hundred times as long.
		if double := measure("one of several, of two words", several, words, 20, rows/people); double > 10*single+20*time.Millisecond {
			t.Errorf("a page takes %v for a value of two words and %v for one of a single word", double, single)
		}
		measure("their own, or of two words", several, func(i int) store.RowAccess { return own(i).Or(words(i)) }, 20, 2*rows/people)
	})
}
