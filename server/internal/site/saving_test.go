// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// inUse checks that the settings in use are those in the database, and returns them.
func inUse(t *testing.T, s *site.Site) site.Settings {
	t.Helper()
	var saved site.Settings
	err := s.DB.Read(context.Background(), func(tx *store.Tx) error { return tx.Setting("site.settings", &saved) })
	if err != nil {
		t.Fatal(err)
	}
	if store.JSON(s.Settings()) != store.JSON(saved) {
		t.Errorf("in use: %+v\nsaved:  %+v", s.Settings(), saved)
	}
	return saved
}

// The administrator's browser leaves while PostgreSQL saves the change. It is saved, and the server
// hears only that it was stopped.
func TestSettingsSavedForSomeoneWhoLeft(t *testing.T) {
	url := testkit.Postgres(t)
	if url == "" {
		t.Skip("no PostgreSQL to test with")
	}
	s, _ := testkit.Open(t, url)
	testkit.Settings(t, s, func(*site.Settings) {})
	err := s.DB.Write(t.Context(), func(tx *store.Tx) error {
		_, err := tx.Exec(`CREATE FUNCTION slowly() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN PERFORM pg_sleep(1); RETURN NULL; EXCEPTION WHEN query_canceled THEN RETURN NULL; END $$`)
		if err == nil {
			_, err = tx.Exec(`CREATE CONSTRAINT TRIGGER slow_commit AFTER UPDATE ON settings DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION slowly()`)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, leave := context.WithCancel(t.Context())
	defer leave()
	err = s.SaveSettings(ctx, func(_ *store.Tx, n site.Settings) (site.Settings, error) {
		time.AfterFunc(300*time.Millisecond, leave)
		n.SecondStep = "everyone"
		return n, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("the test did not stop the change while it was being saved: %v", err)
	}
	// The next change gets its turn only when this one has ended.
	if err := s.DB.Write(t.Context(), func(*store.Tx) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if n := inUse(t, s); n.SecondStep != "everyone" {
		t.Fatalf("the change was not saved, so nothing was tested: %+v", n)
	}
}

func TestManySaveSettingsAtOnce(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		testkit.Settings(t, s, func(*site.Settings) {})
		for range 5 {
			var wg sync.WaitGroup
			for i := range 12 {
				wg.Go(func() {
					err := s.SaveSettings(t.Context(), func(_ *store.Tx, n site.Settings) (site.Settings, error) {
						n.SessionHours = 1 + i
						return n, nil
					})
					if err != nil {
						t.Error(err)
					}
				})
			}
			wg.Wait()
			inUse(t, s)
		}
		failed := errors.New("failed")
		err := s.SaveSettings(t.Context(), func(_ *store.Tx, n site.Settings) (site.Settings, error) {
			n.SessionHours = 99
			return n, failed
		})
		if n := inUse(t, s); !errors.Is(err, failed) || n.SessionHours == 99 {
			t.Errorf("a change that failed: %v, %+v", err, n)
		}
	})
}
