// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package backup_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/backup"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// another is a server with a key file of its own, and a backup of a different one that will be put in its place.
type another struct {
	t   *testing.T
	c   site.Config
	dir string // holds the data and the key file
	b   string // the backup
	at  string // the code
}

func aServerAndABackup(t *testing.T) another {
	t.Helper()
	s, _ := testkit.Open(t, "")
	fill(t, s)
	code := lock(t, s)
	_, name := makeOne(t, s)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	c := elsewhere(t, "")
	old, err := site.Open(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	testkit.Project(t, old, "What was here before")
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	return another{t, c, filepath.Dir(c.Data), name, code}
}

func (a another) restore() error {
	a.t.Helper()
	b, err := backup.Open(a.b)
	if err != nil {
		a.t.Fatal(err)
	}
	defer b.Close()
	if err := b.UnlockWithCode(a.at); err != nil {
		a.t.Fatal(err)
	}
	_, err = b.Restore(a.t.Context(), a.c, true)
	return err
}

func (a another) undo() {
	a.t.Helper()
	if done, err := backup.Undo(a.c); !done || err != nil {
		a.t.Fatal(done, err)
	}
}

// holds opens the server and looks which of the two it is.
func (a another) holds(project string) {
	a.t.Helper()
	s, err := site.Open(a.t.Context(), a.c)
	if err != nil {
		a.t.Fatal(err)
	}
	defer s.Close()
	rows := testkit.Rows(a.t, s.DB)["projects"]
	if len(rows) != 1 || !strings.Contains(strings.Join(rows, " "), project) {
		a.t.Errorf("not the server with %q: %q", project, rows)
	}
}

// besides opens a server, changes something and returns what SQLite then keeps beside the database. Whoever puts it
// back there has the state after a power cut.
func (a another) besides(c site.Config, project string) (put func()) {
	a.t.Helper()
	s, err := site.Open(a.t.Context(), c)
	if err != nil {
		a.t.Fatal(err)
	}
	testkit.Project(a.t, s, project)
	database := filepath.Join(c.Data, site.DatabaseFile)
	was := map[string][]byte{}
	for _, name := range []string{database, database + "-wal"} {
		b, err := os.ReadFile(name)
		if err != nil {
			a.t.Fatal(err)
		}
		was[name] = b
	}
	if err := s.Close(); err != nil {
		a.t.Fatal(err)
	}
	if len(was[database+"-wal"]) == 0 {
		a.t.Fatal("nothing is beside the database, so this test shows nothing")
	}
	return func() {
		for name, b := range was {
			if err := os.WriteFile(name, b, 0o600); err != nil {
				a.t.Fatal(err)
			}
		}
	}
}

// The power goes during the last step, when the new database is open. What SQLite keeps beside it must not come
// together with the old one.
func TestGoingBackAfterTheNewDataWasOpened(t *testing.T) {
	for how, back := range map[string]func(a another){
		"undo":  func(a another) { a.undo() },
		"again": func(a another) { must(a.t, a.restore()); a.undo() },
	} {
		for _, both := range []bool{false, true} {
			t.Run(fmt.Sprint(how, both), func(t *testing.T) {
				a := aServerAndABackup(t)
				if both { // the old one had not ended properly either
					a.besides(a.c, "Written last")()
				}
				must(t, a.restore())
				during := a.c
				during.AfterRestore = true
				a.besides(during, "Never seen")()
				back(a)
				if both {
					s, err := site.Open(t.Context(), a.c)
					if err != nil {
						t.Fatal(err)
					}
					defer s.Close()
					if rows := strings.Join(testkit.Rows(t, s.DB)["projects"], " "); !strings.Contains(rows, "before") || !strings.Contains(rows, "Written last") || strings.Contains(rows, "Never seen") {
						t.Error(rows)
					}
				} else {
					a.holds("What was here before")
				}
			})
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// The folder of the key file cannot be written, or the disk fails while the note is written.
func TestPuttingBackCannotBegin(t *testing.T) {
	off := errors.New("made to fail")
	a := aServerAndABackup(t)
	was := tree(t, a.dir)
	same := func(what string, err error) {
		t.Helper()
		if !errors.Is(err, off) || errors.Is(err, backup.ErrHalfWay) {
			t.Fatalf("%s: %v", what, err)
		}
		if changed := differ(was, tree(t, a.dir)); len(changed) != 0 {
			t.Fatalf("%s, and this is not as it was: %q", what, changed)
		}
		if done, err := backup.Undo(a.c); done || err != nil {
			t.Fatalf("%s, and something was left to undo: %v %v", what, done, err)
		}
		a.holds("What was here before")
	}
	t.Run("keys", func(t *testing.T) {
		backup.SavingKeys(t, func(*crypto.Keys, string) error { return off })
		same("the key file cannot be written", a.restore())
	})
	// The note is there or not, and the first or the second one fails.
	for _, there := range []bool{false, true} {
		for fails := range 2 {
			t.Run("note", func(t *testing.T) {
				n := 0
				backup.Notes(t, func(c site.Config, j any) error {
					n++
					if n-1 != fails {
						return c.NoteRestore(j)
					}
					if there {
						return errors.Join(c.NoteRestore(j), off)
					}
					return off
				})
				same("the note fails", a.restore())
			})
		}
	}
}

// copyTree copies all but the locks, which nobody can read on Windows while they are held.
func copyTree(t *testing.T, to, from string) {
	t.Helper()
	must(t, filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.Name() == "lock" || d.Name() == "backup.lock" {
			return err
		}
		name := filepath.Join(to, strings.TrimPrefix(p, from))
		if d.IsDir() {
			return os.MkdirAll(name, 0o700)
		}
		b, err := os.ReadFile(p)
		return errors.Join(err, os.WriteFile(name, b, 0o600))
	}))
}

// The power goes after the note was written, and before anything was moved, or in the middle of that.
func TestThePowerGoes(t *testing.T) {
	a := aServerAndABackup(t)
	was := tree(t, a.dir)
	for at := 1; ; at++ {
		picture := filepath.Join(t.TempDir(), "then")
		n := 0
		backup.Renames(t, func(from, to string) error {
			if n++; n == at {
				copyTree(t, picture, a.dir)
			}
			return os.Rename(from, to)
		})
		must(t, a.restore())
		if n < at {
			break
		}
		backup.Renames(t, os.Rename)
		must(t, os.RemoveAll(a.c.Data))
		must(t, os.RemoveAll(filepath.Dir(a.c.KeyFile)))
		copyTree(t, a.dir, picture)
		if err := a.c.InUse(); err == nil || !strings.Contains(err.Error(), "restore --undo") {
			t.Fatalf("move %d: %v", at, err)
		}
		a.undo()
		if changed := differ(was, tree(t, a.dir)); len(changed) != 0 {
			t.Fatalf("off at move %d: %q", at, changed)
		}
	}
	must(t, backup.Restored(a.c))
	a.holds("Water")
}
