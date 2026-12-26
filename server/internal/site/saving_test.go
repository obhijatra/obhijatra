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

// soonInUse waits until everyone needs a second step, and checks that the database says so too.
func soonInUse(t *testing.T, s *site.Site) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); s.Settings().SecondStep != "everyone"; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("still in use: %+v", s.Settings())
		}
	}
	inUse(t, s)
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
			BEGIN PERFORM pg_sleep(10); RETURN NULL; EXCEPTION WHEN query_canceled THEN RETURN NULL; END $$`)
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
		time.AfterFunc(time.Second, leave)
		n.SecondStep = "everyone"
		return n, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("the test did not stop the change while it was being saved: %v", err)
	}
	soonInUse(t, s)
}

// everyone asks everyone for a second step.
func everyone(_ *store.Tx, n site.Settings) (site.Settings, error) {
	n.SecondStep = "everyone"
	return n, nil
}

// A long change waits behind the save. The settings are in use before it, not after it.
func TestSettingsAreInUseBeforeTheNextChange(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		testkit.Settings(t, s, func(*site.Settings) {})
		done, over := make(chan struct{}), make(chan error, 1)
		saved := make(chan error, 1)
		go func() {
			saved <- s.SaveSettings(context.Background(), func(tx *store.Tx, n site.Settings) (site.Settings, error) {
				go func() {
					over <- s.DB.Write(context.Background(), func(*store.Tx) error { <-done; return nil })
				}()
				time.Sleep(300 * time.Millisecond) // until that one waits in the queue
				return everyone(tx, n)
			})
		}()
		select {
		case err := <-saved:
			if err != nil {
				t.Error(err)
			}
			if n := inUse(t, s); n.SecondStep != "everyone" {
				t.Errorf("not saved: %+v", n)
			}
		case <-time.After(5 * time.Second):
			t.Error("saving waits for the change behind it")
		}
		close(done)
		if err := <-over; err != nil {
			t.Error(err)
		}
	})
}

// The change is saved, but the settings cannot be read back at that moment. That is no error for the
// administrator, and they are in use as soon as the database can be read again.
func TestSettingsSavedWhileNothingCanBeRead(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, _ *testkit.Clock) {
		testkit.Settings(t, s, func(*site.Settings) {})
		done := make(chan struct{})
		var readers sync.WaitGroup
		for range 20 { // more than there are connections for reading
			readers.Go(func() {
				err := s.DB.Read(context.Background(), func(*store.Tx) error { <-done; return nil })
				if err != nil {
					t.Error(err)
				}
			})
		}
		for free := true; free; { // until they hold all of them
			ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
			free = s.DB.Read(ctx, func(*store.Tx) error { return nil }) == nil
			cancel()
		}
		if err := s.SaveSettings(t.Context(), everyone); err != nil {
			t.Error("saved, and answered with an error:", err)
		}
		if s.Settings().SecondStep == "everyone" {
			t.Error("something could be read, so nothing was tested")
		}
		close(done)
		readers.Wait()
		soonInUse(t, s)
	})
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
