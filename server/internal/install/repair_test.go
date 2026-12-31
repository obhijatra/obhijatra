// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package install

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/site"
)

// updated is a computer on which 1.1.0 runs and 1.0.0 is the version before. 1.1.0 has changed the tables.
func updated(t *testing.T, o Options) *computer {
	t.Helper()
	c := newComputer(t)
	c.changes["1.1.0"] = true
	for _, v := range []string{"1.0.0", "1.1.0"} {
		if _, err := c.install(v, o); err != nil {
			t.Fatal(err)
		}
	}
	c.log, c.setUp = nil, true
	return c
}

// once lets one step go wrong, the first time only.
func (c *computer) once(step string, after bool) {
	done := false
	c.wrong = func(_ int, now bool) error {
		if done || now != after || c.log[len(c.log)-1] != step {
			return nil
		}
		done = true
		return errWrong
	}
}

// A virus scanner takes the program away, or somebody deletes it to begin afresh.
func TestTheProgramIsGone(t *testing.T) {
	c := updated(t, nil)
	c.runs = ""
	if err := os.Remove(c.Places().Program); err != nil {
		t.Fatal(err)
	}
	i, _ := c.installer("1.1.0", "yes\n")
	for _, err := range []error{i.GoBack(t.Context(), ""), i.Update(t.Context(), "https://localhost:1/latest", "test-1")} {
		if err == nil || !strings.Contains(err.Error(), "Download it again") {
			t.Error("does not say what to do:", err)
		}
	}
	if out, err := c.install("1.1.0", nil); err != nil || c.sound() != "" || c.read(c.Places().Previous) != "1.0.0" {
		t.Error(c.sound(), out, err)
	}

	// It went in the middle of an update, when the version from before had been put aside.
	c = newComputer(t)
	if _, err := c.install("1.0.0", nil); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(c.Places().Program, c.Places().Waiting()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.install("1.1.0", nil); err != nil || c.runs != "1.1.0" || c.read(c.Places().Previous) != "1.0.0" {
		t.Error(err, c.runs, "and the version before is", c.read(c.Places().Previous))
	}
}

// What was put aside does not work, but the version before does.
func TestAUselessLeftover(t *testing.T) {
	c := updated(t, nil)
	c.write(c.Places().Waiting(), "")
	i, out := c.installer("1.1.0", "yes\n")
	if err := i.GoBack(t.Context(), ""); err != nil || c.runs != "1.0.0" || !strings.Contains(out.String(), "cannot be used") {
		t.Error(out, err, c.runs)
	}
	c = updated(t, nil)
	c.write(c.Places().Waiting(), "")
	if out, err := c.install("1.2.0", nil); err != nil || c.runs != "1.2.0" || c.read(c.Places().Previous) != "1.1.0" || !strings.Contains(out, "cannot be used") {
		t.Error(out, err, c.runs)
	}

	// A program that works is not taken for a useless one because of a single failure.
	c = updated(t, nil)
	c.once("1.1.0 version", false)
	if _, err := c.install("1.2.0", nil); err != nil || c.read(c.Places().Previous) != "1.1.0" {
		t.Error(err, "the version before is", c.read(c.Places().Previous))
	}
	// If it cannot be moved, it is not overwritten either.
	c = updated(t, nil)
	c.write(c.Places().Waiting(), "1.0.5")
	c.once("move previous", false)
	if _, err := c.install("1.2.0", nil); !errors.Is(err, errWrong) || c.runs != "1.1.0" || c.read(c.Places().Waiting()) != "1.0.5" {
		t.Error(err, c.runs, c.read(c.Places().Waiting()))
	}

	// What was put aside is the version that is installed again now. The one before stays the one to go back to.
	c = updated(t, nil)
	c.write(c.Places().Waiting(), "1.1.0")
	c.write(c.Places().Program, "")
	if _, err := c.install("1.1.0", nil); err != nil || c.read(c.Places().Previous) != "1.0.0" {
		t.Error(err, "the version before is", c.read(c.Places().Previous))
	}

	// The program was damaged, and the new one does not start. Then nothing that cannot be used stays in the way.
	c = updated(t, nil)
	c.write(c.Places().Program, "")
	c.broken["1.1.0"] = true
	if _, err := c.install("1.1.0", nil); err == nil || there(c.Places().Waiting()) {
		t.Error("the damaged program is still there:", err)
	}
}

// Nothing is wrong with the version, so another one would not help. It would cost what came in since the update.
func TestOptionsThatFailAreNoReasonToGoBack(t *testing.T) {
	c := updated(t, nil)
	c.broken["1.1.0"] = true // another program has taken its port
	_, err := c.install("1.1.0", Options{"OBHIJATRA_URL": "https://b.example"})
	if err == nil || !strings.Contains(err.Error(), "this puts it right: sudo obhijatra install") || strings.Contains(err.Error(), "brings it back") {
		t.Fatal(err)
	}
	c.broken["1.1.0"] = false
	if _, err := c.install("1.1.0", nil); err != nil || c.sound() != "" || c.runs != "1.1.0" {
		t.Error("that did not help:", err)
	}
	// The same after an update that was taken back.
	c.broken["1.1.0"], c.broken["1.2.0"], c.changes["1.2.0"] = true, true, true
	if _, err := c.install("1.2.0", nil); err == nil || !strings.Contains(err.Error(), "this puts it right: sudo obhijatra install") || strings.Contains(err.Error(), "brings it back") || c.read(c.Places().Program) != "1.1.0" {
		t.Error(err, c.read(c.Places().Program))
	}
}

// When the version before does not start, people have to know what became of their data.
func TestAWayBackThatFailsSaysWhereTheDataIs(t *testing.T) {
	for name, try := range map[string]struct {
		o           Options
		database    string
		noCopy, off bool
		says        string
	}{
		"built-in":                     {says: "is in the newest backup in "},
		"built-in, and both are off":   {says: "is in the newest backup in ", off: true},
		"built-in, without a new copy": {says: "is in the newest folder before-restore-", noCopy: true},
		"PostgreSQL":                   {says: "nothing in it is missing", o: Options{optDatabase: "postgres://x/first"}, database: "postgres://x/second"},
	} {
		t.Run(name, func(t *testing.T) {
			c := updated(t, try.o)
			c.broken["1.0.0"], c.broken["1.1.0"] = true, try.off
			if try.noCopy {
				c.once("1.1.0 backup", false)
			}
			i, out := c.installer("1.1.0", "yes\nyes\n")
			err := i.GoBack(t.Context(), try.database)
			if err == nil || !strings.Contains(err.Error(), try.says) || try.off == (c.runs == "1.1.0") {
				t.Errorf("%v\n%s runs\n%s", err, c.runs, out)
			}
		})
	}
	// Nothing was put back, so nothing is said about it.
	c := updated(t, nil)
	c.once("1.0.0 restore", false)
	i, _ := c.installer("1.1.0", "yes\n")
	if err := i.GoBack(t.Context(), ""); err == nil || c.runs != "1.1.0" || strings.Contains(err.Error(), "its data is") {
		t.Error(err, c.runs)
	}
}

// The power went in the last step of putting the database back, and going back is typed once more.
func TestGoingBackAfterARestoreThatBrokeOff(t *testing.T) {
	c := updated(t, nil)
	half := func() {
		t.Helper()
		if err := (site.Config{Data: c.path("data")}).NoteRestore(map[string]string{"step": site.RestoreAfter}); err != nil {
			t.Fatal(err)
		}
		c.runs = ""
	}
	half()
	i, out := c.installer("1.1.0", "no\n")
	if err := i.GoBack(t.Context(), ""); err == nil || c.runs != "1.1.0" {
		t.Error("somebody said no, and the server does not run:", err, out)
	}
	half()
	c.once("1.1.0 restore", false)
	i, _ = c.installer("1.1.0", "yes\n")
	if err := i.GoBack(t.Context(), ""); err == nil || !strings.Contains(err.Error(), "cannot be undone") {
		t.Error(err)
	}
	i, out = c.installer("1.1.0", "yes\n")
	if err := i.GoBack(t.Context(), ""); err != nil || c.sound() != "" || c.runs != "1.0.0" {
		t.Error(out, err, c.runs)
	}
}

func TestStart(t *testing.T) {
	c := newComputer(t)
	i, out := c.installer("1.0.0", "")
	if err := i.Start(t.Context()); err == nil || !strings.Contains(err.Error(), "no server is installed") {
		t.Error(err)
	}
	if _, err := c.install("1.0.0", nil); err != nil {
		t.Fatal(err)
	}
	c.log = nil
	if err := i.Start(t.Context()); err != nil || len(c.log) != 0 || !strings.Contains(out.String(), "running already") {
		t.Error(out, err, c.log)
	}
	if err := c.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := i.Start(t.Context()); err != nil || c.runs != "1.0.0" || !strings.Contains(out.String(), "The server is running.") {
		t.Error(out, err)
	}
	c.broken["1.0.0"] = true
	if err := errors.Join(c.Stop(), i.Start(t.Context())); err == nil || !strings.Contains(err.Error(), "broken on purpose") {
		t.Error("nobody is told that it does not start:", err)
	}
}

// Whoever wants no copy before one update has not said anything about the next.
func TestWithoutACopyOnlyOnce(t *testing.T) {
	c := newComputer(t)
	c.changes["1.1.0"], c.changes["1.2.0"] = true, true
	if _, err := c.install("1.0.0", nil); err != nil {
		t.Fatal(err)
	}
	c.wrong = func(_ int, after bool) error {
		if after && c.log[len(c.log)-1] == "start 1.1.0" {
			panic(powerCut{})
		}
		return nil
	}
	func() {
		defer func() { _ = recover() }()
		_, _ = c.install("1.1.0", Options{OptNoBackup: "1"})
	}()
	c.wrong, c.runs = nil, ""
	c.serve()
	if c.runs != "1.1.0" || c.kept != 0 || c.options()[OptNoBackup] == "" {
		t.Fatal("the power went at another moment:", c.runs, c.kept, c.options())
	}
	c.broken["1.2.0"] = true
	if out, err := c.install("1.2.0", nil); err == nil || c.kept != 1 || c.runs != "1.1.0" || strings.Contains(out, "You chose that") {
		t.Error(out, err, c.kept, c.runs)
	}
}

// The power went when the version before was in its place, but its new database was not in the options yet.
func TestTheLastStepsOfGoingBack(t *testing.T) {
	setup := func() *computer {
		c := updated(t, Options{optDatabase: "postgres://x/first"})
		c.wrong = func(_ int, after bool) error {
			if after && c.log[len(c.log)-1] == "replace obhijatra" {
				panic(powerCut{})
			}
			return nil
		}
		func() {
			defer func() { _ = recover() }()
			i, _ := c.installer("1.1.0", "yes\n")
			_ = i.GoBack(t.Context(), "postgres://x/second")
		}()
		c.wrong, c.runs = nil, ""
		c.serve()
		if c.runs != "" || c.read(c.Places().Program) != "1.0.0" {
			t.Fatal("the power went at another moment:", c.runs)
		}
		c.log = nil
		return c
	}
	back := func(c *computer, ctx context.Context, database string) error {
		i, _ := c.installer("1.0.0", "")
		return i.GoBack(ctx, database)
	}
	c := setup()
	if err := back(c, t.Context(), "postgres://x/empty"); err == nil || !strings.Contains(err.Error(), "is not in that database") || slices.Contains(c.log, "stop") {
		t.Error("took an empty database:", err)
	}
	ended, end := context.WithCancel(t.Context())
	end()
	if err := back(c, ended, "postgres://x/second"); err == nil || slices.Contains(c.log, "stop") || c.options()[optDatabase] != "postgres://x/first" {
		t.Error("somebody had broken it off:", err, c.log)
	}
	if err := back(c, t.Context(), "postgres://x/second"); err != nil || c.sound() != "" || c.runs != "1.0.0" {
		t.Error(err, c.sound())
	}

	// A step fails, and doing it again helps. Once the server runs, there is nothing left to do.
	for _, step := range []string{"stop", "register", "start 1.0.0"} {
		for _, after := range []bool{false, true} {
			c := setup()
			c.once(step, after)
			if err := back(c, t.Context(), "postgres://x/second"); err == nil {
				t.Error(step, after, "went wrong, and nobody was told")
			}
			if err := back(c, t.Context(), "postgres://x/second"); c.sound() != "" || err != nil && !strings.Contains(err.Error(), "no older one is here") {
				t.Error(step, after, err, c.sound())
			}
		}
	}
	// Breaking it off before the first change changes nothing, and after that it does not stop half-way.
	for step, wants := range map[string]bool{"1.0.0 inspect": false, "register": true} {
		c := setup()
		ctx, stop := context.WithCancel(t.Context())
		c.wrong = func(_ int, after bool) error {
			if n := len(c.log); after && c.log[n-1] == step && (step == "register" || c.log[n-2] == step) {
				stop()
			}
			return nil
		}
		i, _ := c.installer("1.0.0", "")
		i.Machine = &late{computer: c}
		err := i.GoBack(ctx, "postgres://x/second")
		i.Machine.(*late).Wait()
		if done := err == nil && c.sound() == ""; done != wants || !wants && slices.Contains(c.log, "stop") {
			t.Error(step, err, c.sound(), c.log)
		}
	}
}

// late is a computer on which the server takes a moment before it says anything.
type late struct {
	*computer
	sync.WaitGroup
}

func (l *late) Start() error {
	l.Go(func() {
		time.Sleep(50 * time.Millisecond)
		l.serve()
	})
	return nil
}
