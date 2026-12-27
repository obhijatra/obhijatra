// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/audit"
	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestChangesReachTheRightPeople(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		write(t, s, func(tx *store.Tx) error {
			before, err := tx.ChangeHead()
			if err != nil {
				return err
			}
			for _, c := range [][3]string{{"all", "", ""}, {"p1", "p1", ""}, {"p2", "p2", ""}, {"mine", "p2", "me"}, {"theirs", "p1", "you"}} {
				if err := tx.Changed("x", c[0], c[1], c[2]); err != nil {
					return err
				}
			}
			// A second change moves an object to the end; it is listed once.
			if err := tx.Removed("x", "all", "", ""); err != nil {
				return err
			}
			for want, r := range map[string]store.Reach{
				"[p1 mine all]":    {Account: "me", Projects: []string{"p1"}},
				"[mine all]":       {Account: "me"},
				"[p1 p2 mine all]": {Account: "me", Projects: []string{"p1", "p2"}},
			} {
				cs, err := tx.Changes(r, before, 10)
				if err != nil {
					return err
				}
				got := []string{}
				for _, c := range cs {
					got = append(got, c.Object)
				}
				if fmt.Sprint(got) != want {
					t.Errorf("%+v hears of %v, want %s", r, got, want)
				}
			}
			cs, err := tx.Changes(store.Reach{Account: "me"}, before, 1)
			if err != nil || len(cs) != 1 {
				t.Errorf("%v %v", cs, err)
			}
			yes, err1 := tx.ChangedSince(before, "x", "y")
			no, err2 := tx.ChangedSince(before, "y")
			head, err3 := tx.ChangeHead()
			late, err4 := tx.ChangedSince(head, "x")
			if !yes || no || late || head != before+6 {
				t.Error(yes, no, late, head-before)
			}
			return errors.Join(err1, err2, err3, err4)
		})
	})
}

func TestForgetRemoved(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		write(t, s, func(tx *store.Tx) error {
			if floor, err := tx.ForgetRemoved(1000); err != nil || floor != 0 {
				t.Errorf("%d %v", floor, err)
			}
			steps := []error{tx.Removed("x", "a", "", ""), tx.Changed("x", "b", "", ""), tx.MarkChanges(100), tx.Removed("x", "c", "", ""), tx.MarkChanges(200)}
			if err := errors.Join(steps...); err != nil {
				return err
			}
			head, err := tx.ChangeHead()
			if err != nil {
				return err
			}
			floor, err := tx.ForgetRemoved(150)
			if err != nil || floor != head-1 {
				t.Errorf("%d of %d, %v", floor, head, err)
			}
			cs, err := tx.Changes(store.Reach{}, floor-2, 10)
			if len(cs) != 2 || cs[0].Object != "b" || cs[1].Object != "c" {
				t.Errorf("%+v", cs)
			}
			return err
		})
	})
}

func TestHadRole(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		p, other := testkit.Project(t, s, "Water"), testkit.Project(t, s, "Schools")
		taken := func(tx *store.Tx, account, project, role string) error {
			return audit.Append(tx, 1, authz.System, audit.Event{Action: "role.taken", ObjectKind: "account", ObjectID: account, Project: project, Details: map[string]any{"role": role}})
		}
		write(t, s, func(tx *store.Tx) error {
			return errors.Join(taken(tx, "a", p, "collector"), taken(tx, "b", p, "live-host"), taken(tx, "c", p, "deleted-role"),
				taken(tx, "d", "", "administrator"), taken(tx, "e", "", "people-manager"))
		})
		write(t, s, func(tx *store.Tx) error {
			for _, x := range []struct {
				account, project string
				want             bool
			}{{"a", p, true}, {"a", other, false}, {"b", p, true}, {"c", p, true}, {"d", other, true}, {"e", p, false}, {"nobody", p, false}} {
				if got, err := tx.HadRole(x.account, x.project); err != nil || got != x.want {
					t.Errorf("%+v: %v %v", x, got, err)
				}
			}
			return nil
		})
	})
}
