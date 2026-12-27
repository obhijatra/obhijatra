// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package messages

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

var ctx = context.Background()

func TestMessages(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		m := Service{Site: s}
		project, other := testkit.Project(t, s, "Mine"), testkit.Project(t, s, "Other")
		_, mita := testkit.Person(t, s, "Mita Roy", "supervisor", project)
		kamal, _ := testkit.Person(t, s, "Kamal", "collector", project)
		nila, _ := testkit.Person(t, s, "Nila", "collector", project)
		away, asAway := testkit.Person(t, s, "Away", "supervisor", other)
		may, err := authz.Decide(mita, authz.MessageSend, project)
		if err != nil {
			t.Fatal(err)
		}
		all, people := To{Audience: "everyone"}, func(ids ...string) To { return To{Audience: "people", People: ids} }
		for _, c := range []struct {
			to          To
			title, body string
			want        error
		}{
			{all, strings.Repeat("a", MaxTitle+1), "x", ErrTitle},
			{all, "a\x07", "x", ErrTitle},
			{all, "", "  \n ", ErrBody},
			{all, "", strings.Repeat("ক", MaxBody+1), ErrBody},
			{all, "", "a\x00", ErrBody},
			{all, "", "a\xff", ErrBody},
			{To{}, "", "x", ErrAudience},
			{people(), "", "x", ErrNobody},
			{people("x"), "", "x", ErrPerson},
			{people(kamal.ID, id.New()), "", "x", ErrPerson},
			{people(away.ID), "", "x", ErrPerson},
			{people(make([]string, 2)...), "", "x", ErrPerson},
			{To{Audience: "role", Role: "x"}, "", "x", ErrRole},
			{To{Audience: "role", Role: id.New()}, "", "x", ErrRole},
			{To{Audience: "role", Role: "analyst"}, "", "x", ErrRole},
		} {
			if _, err := m.Send(ctx, may, c.to, c.title, c.body, ""); !errors.Is(err, c.want) {
				t.Errorf("%v %.20q %.20q: %v, want %v", c.to, c.title, c.body, err, c.want)
			}
		}
		send := func(to To, title, body string) store.Message {
			t.Helper()
			time.Sleep(2 * time.Millisecond) // the order follows the time in the ID
			out, err := m.Send(ctx, may, to, title, body, "")
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		everyone := send(all, " Meeting  today ", " At ten.\r\nBring your phone. ")
		if everyone.Title != "Meeting today" || everyone.Body != "At ten.\nBring your phone." || everyone.SenderName != "Mita Roy" || everyone.People != 3 || everyone.Received != 0 {
			t.Errorf("%+v", everyone)
		}
		one := send(people(kamal.ID, kamal.ID), "", strings.Repeat("ক", MaxBody))
		if !slices.Equal(one.Names, []string{"Kamal"}) || one.People != 1 || one.Audience != "people" {
			t.Errorf("%+v", one)
		}
		collectors := send(To{Audience: "role", Role: "collector"}, "", "x")
		if collectors.People != 2 || collectors.Role != "collector" || collectors.Names != nil {
			t.Errorf("%+v", collectors)
		}

		get := func(message string) (m2 store.Message, to []store.Receiver) {
			t.Helper()
			if err := s.DB.Read(ctx, func(t2 *store.Tx) (err error) {
				m2, to, err = m.Get(t2, may, message)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			return m2, to
		}
		names := func(to []store.Receiver) string {
			var out []string
			for _, r := range to {
				out = append(out, r.Name)
			}
			return strings.Join(out, ", ")
		}
		for _, c := range []struct{ message, want string }{{everyone.ID, "Kamal, Mita Roy, Nila"}, {one.ID, "Kamal"}, {collectors.ID, "Kamal, Nila"}} {
			if _, to := get(c.message); names(to) != c.want {
				t.Errorf("for %s, want %s", names(to), c.want)
			}
		}
		// Somebody who has it stays in the count after leaving the project, and only once.
		if err := s.DB.Write(ctx, func(t2 *store.Tx) error {
			for range 2 {
				if err := errors.Join(t2.MessageReceived(everyone.ID, nila.ID, 7), t2.MessageReceived(everyone.ID, kamal.ID, 8), t2.MessageReceived(id.New(), kamal.ID, 8)); err != nil {
					return err
				}
			}
			_, err := t2.Exec(`DELETE FROM grants WHERE account_id = ?`, nila.ID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if got, to := get(everyone.ID); got.People != 3 || got.Received != 2 || names(to) != "Kamal, Mita Roy, Nila" || to[2].ReceivedAt != 7 || to[1].ReceivedAt != 0 {
			t.Errorf("%+v %+v", got, to)
		}

		elsewhere, err := authz.Decide(asAway, authz.MessageSend, other)
		if err != nil {
			t.Fatal(err)
		}
		for _, scope := range []authz.Scope{elsewhere, {}} {
			if err := m.Delete(ctx, scope, one.ID, ""); !errors.Is(err, store.ErrNotFound) {
				t.Errorf("deleted from another project: %v", err)
			}
			if err := s.DB.Read(ctx, func(t2 *store.Tx) error {
				_, _, err := m.Get(t2, scope, one.ID)
				return err
			}); !errors.Is(err, store.ErrNotFound) {
				t.Errorf("read from another project: %v", err)
			}
		}
		if err := m.Delete(ctx, may, one.ID, ""); err != nil {
			t.Fatal(err)
		}
		if err := m.Delete(ctx, may, one.ID, ""); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("deleted twice: %v", err)
		}
		var op string
		if err := s.DB.Read(ctx, func(t2 *store.Tx) error {
			return t2.Row(`SELECT c.op FROM changes c WHERE c.kind = 'message' AND c.object_id = ?`, []any{one.ID}, &op)
		}); err != nil || op != "delete" {
			t.Errorf("devices hear %q, %v", op, err)
		}

		for range PageSize - 1 {
			send(all, "", "x")
		}
		if err := s.DB.Read(ctx, func(t2 *store.Tx) error {
			page, more, err := m.List(t2, may, "")
			if err != nil || len(page) != PageSize || !more {
				t.Errorf("%d messages, more %v, %v", len(page), more, err)
			}
			page, more, err = m.List(t2, may, page[len(page)-1].ID)
			if err != nil || len(page) != 1 || more || page[0].ID != everyone.ID || page[0].Received != 2 {
				t.Errorf("%d messages on the last page, more %v, %v", len(page), more, err)
			}
			_, _, err = m.List(t2, authz.Scope{}, "")
			if !errors.Is(err, authz.ErrDenied) {
				t.Error(err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}
