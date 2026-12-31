// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package site

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWhereNeverShowsAPassword(t *testing.T) {
	for address, want := range map[string]string{
		"postgres://ob:hush@db.example.org:5432/survey?sslmode=disable": "postgres://db.example.org:5432/survey",
		"postgres://db.example.org/survey?user=ob&password=hush":        "postgres://db.example.org/survey",
		"host=db.example.org user=ob password=hush":                     "postgres://db.example.org:5432/ob",
		"host=::1 port=5433 dbname=survey user=ob password=hush":        "postgres://[::1]:5433/survey",
		"postgres://ob:hush@/survey?host=/var/run/postgresql":           "postgres:///survey?host=/var/run/postgresql&port=5432",
		"postgres://ob:hush@db.example.org/?dbname=survey":              "postgres://db.example.org:5432/survey",
		"postgres://ob:hush%zz@db.example.org/survey":                   "the database named by --database",
	} {
		if got := (Config{DatabaseURL: address}).Where(); got != want || strings.Contains(got, "hush") {
			t.Errorf("%s: got %s, want %s", address, got, want)
		}
	}
	if got := (Config{Data: "obhijatra-data"}).Where(); !filepath.IsAbs(got) || filepath.Base(got) != "obhijatra-data" {
		t.Errorf("not a full path: %s", got)
	}
}

func TestUsed(t *testing.T) {
	c := Config{Data: filepath.Join(t.TempDir(), "data")}
	if c.Used() {
		t.Error("a folder that is not there is in use")
	}
	if _, err := os.Stat(c.Data); err == nil {
		t.Error("and now it is there")
	}
	l, err := c.Lock()
	if err != nil {
		t.Fatal(err)
	}
	if !c.Used() || !c.Used() {
		t.Error("nobody sees the server")
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if c.Used() {
		t.Error("the server has ended")
	}
	if l, err = c.Lock(); err != nil {
		t.Fatal("whoever looks must not stay:", err)
	}
	_ = l.Close()
}

// While a backup is being put back, every command says so, and nothing about wrong options.
func TestWhatARestoreLeavesOpen(t *testing.T) {
	c := Config{Data: t.TempDir(), KeyFile: filepath.Join(t.TempDir(), "keys.json"), DatabaseURL: "postgres://ob:hush@db.example.org/new"}
	old := c
	old.DatabaseURL = "postgres://ob:hush@db.example.org/old"
	builtIn := c
	builtIn.DatabaseURL = ""
	socket, oldSocket := c, c
	socket.DatabaseURL = "postgres://ob:hush@/new?host=/run/db"
	oldSocket.DatabaseURL = "postgres://ob:hush@/old?host=/run/db"
	in := func(step string, c Config) map[string]string {
		into := ""
		if c.DatabaseURL != "" {
			into = c.Where()
		}
		return map[string]string{"step": step, "database": into}
	}
	for _, x := range []struct {
		note map[string]string
		with Config
		says string
	}{
		{in(RestoreMoving, c), c, "restore --undo"},
		{in(RestoreMoving, c), old, "restore --undo"},
		{in(RestoreAfter, c), c, "obhijatra after-restore"},
		{in(RestoreAfter, c), old, "in the database postgres://db.example.org/new. Name that one"},
		{in(RestoreAfter, c), builtIn, "in the database postgres://db.example.org/new. Name that one"},
		{in(RestoreAfter, socket), socket, "obhijatra after-restore"},
		{in(RestoreAfter, socket), oldSocket, "in the database postgres:///new?host=/run/db&port=5432. Name that one"},
		{in(RestoreAfter, builtIn), c, "Leave out --database"},
		{in(RestoreAfter, builtIn), builtIn, "obhijatra after-restore"},
	} {
		if err := c.NoteRestore(x.note); err != nil {
			t.Fatal(err)
		}
		for _, after := range []bool{false, true} {
			with := x.with
			with.AfterRestore = after
			err := with.InUse()
			if after && x.says == "obhijatra after-restore" {
				// This is what it is there for. The data itself is missing in this test.
				if err == nil || !strings.Contains(err.Error(), "there is no ") {
					t.Errorf("%v: %v", x.note, err)
				}
				continue
			}
			if err == nil || !strings.Contains(err.Error(), x.says) || strings.Contains(err.Error(), "hush") {
				t.Errorf("%v: %v", x.note, err)
			}
			if _, err2 := Open(t.Context(), with); err2 == nil || err2.Error() != err.Error() {
				t.Errorf("Open: %v", errors.Join(err2))
			}
		}
	}
}
