// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestFold(t *testing.T) {
	for in, want := range map[string]string{
		"  Rina   DAS ":       "rina das",
		"১২৩":                 "123",
		"ক\u200dষ":            "কষ",
		"\u09df \u09af\u09bc": "\u09af\u09bc \u09af\u09bc", // one letter, written in two ways
		"\u09c7\u09be \u09cb": "\u09cb \u09cb",
		"ｆｕｌｌ\u00a0width":     "full width",
	} {
		if got := store.Fold(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func newRow(l store.List, label, owner string, data map[string]string) store.EntityWrite {
	return store.EntityWrite{Row: store.Entity{ID: id.New(), List: l.ID, Label: label, Version: 1, Data: data, Owner: owner, CreatedAt: 1, UpdatedAt: 1},
		Step: store.EntityVersion{Action: "create", Source: "person", At: 1}}
}

// What a query lets through and what the check of a single row lets through must be the same.
func TestRowAccessAgrees(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		project := testkit.Project(t, s, "Test")
		me, _ := testkit.Person(t, s, "Rina", "", "")
		other, _ := testkit.Person(t, s, "Kamal", "", "")
		long := strings.Repeat("ক", 250)
		values := []string{"", "Hat", "hat", "Hat ", "%", `\`, "H_t", long, long + "x", strings.Repeat("\u09df ", 1000), "ম\u09dfমনসিংহ", "ম\u09af\u09bcমনসিংহ", strings.Repeat("\u09af\u09bc ", 1000)}
		values = append(values, "Hat Char", "Char  Hat ", "Cox's Bazar", "Char Cox's Bazar Hat", "Hats", " ", "  ", "ময়মনসিংহ Hat",
			long+" Hat", strings.Repeat("Char ", 199)+"Hat", strings.Repeat("Char ", 199)+"Hats", strings.Repeat("Char ", 200)+"Hat", `Char % _ \`)
		settings := []store.ListSettings{{Access: "all"}, {Access: "match", Property: "village", PersonProperty: "area"},
			{Access: "both", Property: "village", PersonProperty: "area", Several: true}}
		for _, set := range settings {
			l := store.List{ID: id.New(), Project: project, Name: "x" + set.Access, Title: "X", Properties: []string{"village", "area"}, Settings: json.RawMessage(store.JSON(set)), CreatedAt: 1}
			var writes []store.EntityWrite
			for i, v := range values {
				for _, owner := range []string{"", me.ID, other.ID} {
					data := map[string]string{"gone": "Hat"}
					if v != "" {
						data["village"], data["area"] = v, values[len(values)-1-i]
					}
					writes = append(writes, newRow(l, "Row", owner, data))
				}
			}
			err := s.DB.Write(context.Background(), func(tx *store.Tx) error {
				if err := tx.LockLists(); err != nil {
					return err
				}
				return errors.Join(tx.CreateList(l), tx.SaveEntities(l, writes))
			})
			if err != nil {
				t.Fatal(err)
			}
			key := map[string]string{}
			err = s.DB.Read(context.Background(), func(tx *store.Tx) error {
				return tx.EachEntity(l, store.EveryRow(), store.EntityQuery{}, func(e store.Entity, _ store.EntityCursor) error {
					key[e.ID] = e.Key
					return nil
				})
			})
			if err != nil {
				t.Fatal(err)
			}
			check := func(name string, may store.RowAccess) {
				t.Helper()
				var want, wantKeys, got, keys []string
				for _, w := range writes {
					if may.Allows(l, w.Row) {
						want = append(want, w.Row.ID)
						wantKeys = append(wantKeys, key[w.Row.ID])
					}
				}
				err := s.DB.Read(context.Background(), func(tx *store.Tx) (err error) {
					if keys, err = tx.EntityKeys(l, may, "", 1000); err != nil {
						return err
					}
					return tx.EachEntity(l, may, store.EntityQuery{}, func(e store.Entity, _ store.EntityCursor) error {
						got = append(got, e.ID)
						return nil
					})
				})
				if err != nil {
					t.Fatal(err)
				}
				slices.Sort(want)
				slices.Sort(got)
				slices.Sort(wantKeys)
				if !slices.Equal(got, want) || !slices.Equal(keys, wantKeys) {
					t.Errorf("%s: %d and %d rows, want %d", name, len(got), len(keys), len(want))
				}
				// In the history of the rows it is the same, except that a property counts after it was removed.
				var ever map[string]bool
				err = s.DB.Read(context.Background(), func(tx *store.Tx) (err error) {
					ever, err = tx.EverAllowed(l, may, slices.Sorted(maps.Values(key)))
					return err
				})
				if had := slices.Sorted(maps.Keys(ever)); err != nil || name != "a removed property" && !slices.Equal(had, wantKeys) {
					t.Errorf("%s: %d rows were allowed, want %d (%v)", name, len(had), len(want), err)
				}
			}
			for _, v := range values {
				check("match "+v, store.MatchingRows("village", v))
				check("own, or match "+v, store.OwnRows(me.ID).Or(store.MatchingRows("village", v)))
				grants := []authz.Grant{
					{Project: project, Caps: []authz.Cap{authz.ListRead}, Rows: authz.Rows{Kind: "own"}},
					{Project: project, Caps: []authz.Cap{authz.ListRead}, Rows: authz.Rows{Kind: "match", Field: "area", Property: "area"}},
				}
				scope, err := authz.Decide(authz.Principal{Account: me.ID, Properties: map[string]string{"area": v}, Grants: grants}, authz.ListRead, project)
				if err != nil {
					t.Fatal(err)
				}
				check("own or match "+v, store.ScopeRows(scope))
			}
			check("all", store.EveryRow())
			check("own", store.OwnRows(me.ID))
			check("nobody's", store.OwnRows(""))
			check("a removed property", store.MatchingRows("gone", "Hat"))
			check("none", store.RowAccess{})
			check("no scope", store.ScopeRows(authz.Scope{}))
		}
	})
}

// A property can hold several values, of which each counts for itself and none for a part of it.
func TestSeveralValuesInAProperty(t *testing.T) {
	long := strings.Repeat("x", 995)
	l := store.List{Properties: []string{"team"}}
	for _, c := range []struct {
		row, person string
		one, any    bool
	}{
		{"North", "North", true, true},
		{"North South", "North", false, true},
		{"North South", "South", false, true},
		{"North South", "North South", true, true},
		{"North  South ", "South", false, true},
		{"North South", "Nor", false, false},
		{"North South", "th So", false, false},
		{"North-South", "North", false, false},
		{"East North A", "North A", false, true},
		// What a person has is one value, and not one for each of its words.
		{"North", "North South", false, false},
		{"South North", "North South", false, false},
		{"North", "North ", false, true},
		{"", "", false, false},
		{" ", " ", true, false},
		{"ম\u09dfমনসিংহ Hat", "ম\u09af\u09bcমনসিংহ", false, true},
		{long + " ab", "ab", false, true},
		{long + "y ab", "ab", false, false}, // stands where nothing counts any more
		{long + " abc", "ab", false, false}, // is cut off, but not for that another value
	} {
		for _, several := range []bool{false, true} {
			l.Settings = json.RawMessage(store.JSON(store.ListSettings{Access: "match", Property: "team", PersonProperty: "team", Several: several}))
			want := c.one
			if several {
				want = c.any
			}
			if got := store.MatchingRows("team", c.person).Allows(l, store.Entity{Data: map[string]string{"team": c.row}}); got != want {
				t.Errorf("%.20q for %q, several %v: %v", c.row, c.person, several, got)
			}
		}
	}
}

func TestSaveEntitiesInTheWrongOrder(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		l := store.List{ID: id.New(), Project: testkit.Project(t, s, "Test"), Name: "x", Title: "X", Properties: []string{}, Settings: json.RawMessage(`{}`), CreatedAt: 1}
		row := newRow(l, "Row", "", nil)
		key := ""
		save := func(w store.EntityWrite) error {
			w.Row.Key = key
			return s.DB.Write(context.Background(), func(tx *store.Tx) error { return tx.SaveEntities(l, []store.EntityWrite{w}) })
		}
		if err := s.DB.Write(context.Background(), func(tx *store.Tx) error {
			return errors.Join(tx.CreateList(l), tx.SaveEntities(l, []store.EntityWrite{row}))
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.DB.Read(context.Background(), func(tx *store.Tx) error {
			e, err := tx.EntityByID(l.ID, row.Row.ID)
			key = e.Key
			return err
		}); err != nil {
			t.Fatal(err)
		}
		row.Row.Version, row.Was = 3, 2
		if err := save(row); !errors.Is(err, store.ErrConflict) {
			t.Errorf("a version was left out: %v", err)
		}
		key, row.Row.Version, row.Was = "", 1, 0
		if err := save(row); !errors.Is(err, store.ErrConflict) {
			t.Errorf("a row was made twice: %v", err)
		}
	})
}
