// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site_test

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestRoomOnTheDisk(t *testing.T) {
	s, _ := testkit.Open(t, "")
	var log bytes.Buffer
	s.Log = slog.New(slog.NewTextHandler(&log, nil))
	free, fault := int64(0), error(nil)
	s.Free = func(dir string) (int64, error) {
		if dir != s.Config.Data {
			t.Error("asked about", dir)
		}
		return free, fault
	}
	check := func(want error) {
		t.Helper()
		if err := s.Room(); !errors.Is(err, want) {
			t.Fatal(err)
		}
	}
	check(nil) // nothing was set
	s.Config.KeepFree = 1000
	if check(site.ErrFull); !errors.Is(s.Room(), store.ErrBusy) {
		t.Fatal("whoever does not know this error takes it for a fault")
	}
	free = 999
	check(site.ErrFull)
	free = 1000
	check(nil)
	check(nil)
	// Said once each time, however many devices ask.
	if n := strings.Count(log.String(), "nearly full"); n != 1 || strings.Count(log.String(), "room on the disk again") != 1 {
		t.Fatal(log.String())
	}
	// What the server cannot find out does not stop anyone.
	free, fault = 0, errors.New("no such thing")
	check(nil)
	check(nil)
	if n := strings.Count(log.String(), "cannot find out"); n != 1 {
		t.Fatal(log.String())
	}
}

func TestDiskOfTheDataIsMeasured(t *testing.T) {
	s, _ := testkit.Open(t, "")
	s.Config.KeepFree = 1
	if free, known := s.FreeSpace(); !known || free <= 0 {
		t.Fatal(free, known)
	}
	s.Config.KeepFree = 1 << 62
	if _, _, err := s.StoreFile(t.Context(), strings.NewReader("a picture"), 100); !errors.Is(err, site.ErrFull) {
		t.Fatal(err)
	}
}
