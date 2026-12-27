// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package backup

import (
	"errors"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestSettingsCheck(t *testing.T) {
	good := DefaultSettings()
	if f, why := good.Check(); f != "" {
		t.Fatal(f, why)
	}
	for field, change := range map[string]func(*Settings){
		"every":   func(s *Settings) { s.Every = "hour" },
		"at":      func(s *Settings) { s.At = "2:00" },
		"weekday": func(s *Settings) { s.Weekday = 7 },
		"keep":    func(s *Settings) { s.Keep = 1 },
	} {
		s := good
		change(&s)
		if f, _ := s.Check(); f != field {
			t.Errorf("%s: %q", field, f)
		}
	}
}

func TestSlots(t *testing.T) {
	dhaka := time.FixedZone("+06", 6*3600)
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Skip("no time zones on this computer")
	}
	const form = "2006-01-02 15:04"
	for _, c := range []struct {
		every, at       string
		weekday         int
		zone            *time.Location
		now, slot, next string
	}{
		{"day", "02:00", 0, dhaka, "2026-12-27 14:00", "2026-12-27 02:00", "2026-12-28 02:00"},
		{"day", "02:00", 0, dhaka, "2026-12-27 01:59", "2026-12-26 02:00", "2026-12-27 02:00"},
		{"day", "02:00", 0, dhaka, "2026-12-27 02:00", "2026-12-27 02:00", "2026-12-28 02:00"},
		{"day", "23:59", 0, dhaka, "2027-01-01 00:00", "2026-12-31 23:59", "2027-01-01 23:59"},
		{"week", "13:30", 5, dhaka, "2026-12-27 14:00", "2026-12-25 13:30", "2027-01-01 13:30"},
		{"week", "13:30", 0, dhaka, "2026-12-27 13:00", "2026-12-20 13:30", "2026-12-27 13:30"},
		{"week", "13:30", 0, dhaka, "2026-12-27 13:30", "2026-12-27 13:30", "2027-01-03 13:30"},
		// Clocks go forward from 02:00 to 03:00: there is no 02:30 that night, but there is a backup.
		{"day", "02:30", 0, paris, "2026-03-29 12:00", "2026-03-29 03:30", "2026-03-30 02:30"},
	} {
		now, err := time.ParseInLocation(form, c.now, c.zone)
		if err != nil {
			t.Fatal(err)
		}
		s := Settings{Every: c.every, At: c.at, Weekday: c.weekday, Keep: 7}
		if got := s.slot(now).Format(form); got != c.slot {
			t.Errorf("%+v: slot %s", c, got)
		}
		if got := s.Next(now).Format(form); got != c.next {
			t.Errorf("%+v: next %s", c, got)
		}
	}
}

func TestWhenABackupIsDue(t *testing.T) {
	s, c := testkit.Open(t, "") // 26 December 2026, 06:00
	r := New(s)
	asked := Asked{By: authz.System}
	due := func(want bool) {
		t.Helper()
		if got, err := r.due(t.Context()); err != nil || got != want {
			t.Errorf("at %s: %v, %v", c.Now(), got, err)
		}
	}
	concern := func(want string) {
		t.Helper()
		err := s.DB.Read(t.Context(), func(tx *store.Tx) error {
			p, err := ReadPlan(tx)
			if got := p.Concern(c.Now()); got != want {
				t.Errorf("at %s: %q, want %q", c.Now(), got, want)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	save := func(fn func(tx *store.Tx) error) {
		t.Helper()
		if err := s.DB.Write(t.Context(), fn); err != nil {
			t.Fatal(err)
		}
	}
	make := func() {
		t.Helper()
		if _, err := r.Make(t.Context(), Scheduled, asked); err != nil {
			t.Fatal(err)
		}
	}
	due(false) // nobody has chosen a code
	concern("none")
	l, _, err := NewLock(s.Clock.Ms())
	if err != nil {
		t.Fatal(err)
	}
	save(func(tx *store.Tx) error { return SaveLock(tx, l, 1, asked, s.ID) })
	due(true) // the first one at once
	concern("")
	make()
	due(false)
	if _, err := r.Make(t.Context(), Manual, asked); err != nil {
		t.Fatal(err)
	}
	c.Add(20*time.Hour - time.Minute)
	due(false)
	c.Add(time.Minute) // 02:00
	due(true)

	s.Free = func(string) (int64, error) { return 0, nil }
	if _, err := r.Make(t.Context(), Scheduled, asked); !errors.Is(err, ErrRoom) {
		t.Fatal(err)
	}
	due(false) // it has just failed
	concern("failed")
	c.Add(59 * time.Minute)
	due(false)
	c.Add(time.Minute)
	due(true)
	s.Free = func(string) (int64, error) { return 1 << 50, nil }
	make()
	due(false)
	concern("")

	// Switched off for some days: one is made soon after the start, and not one for each day.
	c.Add(5 * 24 * time.Hour)
	due(true)
	concern("old")
	make()
	due(false)
	concern("")

	// The clock was a year ahead, and somebody has put it right.
	c.Add(365 * 24 * time.Hour)
	make()
	c.Add(-365 * 24 * time.Hour)
	due(true)

	save(func(tx *store.Tx) error { return SaveSettings(tx, Settings{Every: "off", At: "02:00", Keep: 7}, 1) })
	due(false)
}
