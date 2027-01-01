// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package store_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func addSurveyApp(t *testing.T, s *site.Site, project, account, username string) store.SurveyApp {
	t.Helper()
	a := store.SurveyApp{ID: id.New(), Project: project, Account: account, Name: "Tablet", Username: username, Secret: []byte{0, 1, 0xff}, CreatedAt: 5, ExpiresAt: 100}
	write(t, s, func(tx *store.Tx) error { return tx.CreateSurveyApp(a) })
	return a
}

func TestSurveyApps(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		project, elsewhere := testkit.Project(t, s, "Here"), testkit.Project(t, s, "Elsewhere")
		boss, manager := testkit.Person(t, s, "Boss", "project-manager", project)
		rina, _ := testkit.Person(t, s, "Rina", "collector", project)
		first := addSurveyApp(t, s, project, rina.ID, "rina-22aa")
		second := addSurveyApp(t, s, project, boss.ID, "boss-33bb")
		addSurveyApp(t, s, elsewhere, rina.ID, "rina-44cc")

		one := func(username string) (a store.SurveyApp, err error) {
			err = s.DB.Read(context.Background(), func(tx *store.Tx) error {
				a, err = tx.SurveyAppByUser(username)
				return err
			})
			return a, err
		}
		got, err := one("rina-22aa")
		if err != nil || got.ID != first.ID || !bytes.Equal(got.Secret, first.Secret) || got.AccountName != "Rina" || got.ExpiresAt != 100 || got.LastUsedAt != 0 {
			t.Fatalf("%+v, %v", got, err)
		}
		if _, err := one("nobody"); !errors.Is(err, store.ErrNotFound) {
			t.Error(err)
		}
		again := first
		again.ID = id.New()
		if err := s.DB.Write(context.Background(), func(tx *store.Tx) error { return tx.CreateSurveyApp(again) }); !errors.Is(err, store.ErrConflict) {
			t.Error("a user name that is taken:", err)
		}

		list := func(who authz.Principal, before string, limit int) (names string) {
			t.Helper()
			sc, err := authz.Decide(who, authz.TeamRead, project)
			if err != nil {
				t.Fatal(err)
			}
			err = s.DB.Read(context.Background(), func(tx *store.Tx) error {
				all, err := tx.SurveyApps(sc, before, limit)
				for _, a := range all {
					names += a.Username + " "
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			return names
		}
		if got := list(manager, "", 10); got != "boss-33bb rina-22aa " {
			t.Error(got)
		}
		if got := list(manager, "", 1); got != "boss-33bb " {
			t.Error(got)
		}
		if got := list(manager, second.ID, 10); got != "rina-22aa " {
			t.Error(got)
		}
		limited := authz.Principal{Kind: "account", Account: rina.ID, Grants: []authz.Grant{{Project: project, Caps: []authz.Cap{authz.TeamRead}, Rows: authz.Rows{Kind: "own"}}}}
		if got := list(limited, "", 10); got != "rina-22aa " {
			t.Error("somebody who sees only themselves sees", got)
		}
		err = s.DB.Read(context.Background(), func(tx *store.Tx) error {
			_, err := tx.SurveyApps(authz.Scope{}, "", 10)
			return err
		})
		if !errors.Is(err, authz.ErrDenied) {
			t.Error("without a check:", err)
		}

		write(t, s, func(tx *store.Tx) error { return tx.SurveyAppUsed(first.ID, "App/1", "phone:1", 50) })
		write(t, s, func(tx *store.Tx) error { return tx.SurveyAppUsed(first.ID, "", "", 60) })
		if got, _ = one("rina-22aa"); got.App != "App/1" || got.Phone != "phone:1" || got.LastUsedAt != 60 || got.Ended(99) || !got.Ended(100) {
			t.Errorf("%+v", got)
		}
		write(t, s, func(tx *store.Tx) error { return tx.EndSurveyApp(first.ID, 70) })
		if got, _ = one("rina-22aa"); got.RevokedAt != 70 || !got.Ended(71) {
			t.Errorf("%+v", got)
		}
		if err := s.DB.Write(context.Background(), func(tx *store.Tx) error { return tx.EndSurveyApp(first.ID, 80) }); !errors.Is(err, store.ErrNotFound) {
			t.Error("ended twice:", err)
		}
	})
}

func TestPublishedVersion(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		project, elsewhere := testkit.Project(t, s, "Here"), testkit.Project(t, s, "Elsewhere")
		f := addForm(t, s, project, "visit")
		v := addDraft(t, s, f.ID, "1", hash(1), "")
		find := func(project, form, version string) (id string) {
			t.Helper()
			err := s.DB.Read(context.Background(), func(tx *store.Tx) (err error) {
				id, err = tx.PublishedVersion(project, form, version)
				return err
			})
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				t.Fatal(err)
			}
			return id
		}
		if got := find(project, "visit", "1"); got != "" {
			t.Error("a draft is found", got)
		}
		publish(t, s, f, v.ID)
		if got := find(project, "visit", "1"); got != v.ID {
			t.Error(got)
		}
		for _, q := range [][3]string{{elsewhere, "visit", "1"}, {project, "Visit", "1"}, {project, "visit", "2"}, {project, "visit", ""}} {
			if got := find(q[0], q[1], q[2]); got != "" {
				t.Error(q, "gives", got)
			}
		}
		c.Add(time.Second)
		write(t, s, func(tx *store.Tx) error { return tx.DeleteForm(f.ID, c.Now().UnixMilli()) })
		if got := find(project, "visit", "1"); got != "" {
			t.Error("a deleted form is found", got)
		}
	})
}
