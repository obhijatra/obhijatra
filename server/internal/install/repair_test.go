// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package install

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/running"
	"github.com/obhijatra/obhijatra/server/internal/service"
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
	right := "this puts it right: " + service.Sudo + "obhijatra install"
	if err == nil || !strings.Contains(err.Error(), right) || strings.Contains(err.Error(), "brings it back") {
		t.Fatal(err)
	}
	c.broken["1.1.0"] = false
	if _, err := c.install("1.1.0", nil); err != nil || c.sound() != "" || c.runs != "1.1.0" {
		t.Error("that did not help:", err)
	}
	// The same after an update that was taken back.
	c.broken["1.1.0"], c.broken["1.2.0"], c.changes["1.2.0"] = true, true, true
	if _, err := c.install("1.2.0", nil); err == nil || !strings.Contains(err.Error(), right) || strings.Contains(err.Error(), "brings it back") || c.read(c.Places().Program) != "1.1.0" {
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
		"built-in":                     {says: "is in a backup"},
		"built-in, and both are off":   {says: "is in a backup", off: true},
		"built-in, without a new copy": {says: "is in the newest folder before-restore-", noCopy: true},
		"PostgreSQL":                   {says: "nothing in it is missing", o: Options{optDatabase: "postgres://x/first"}, database: "postgres://x/second"},
	} {
		t.Run(name, func(t *testing.T) {
			c := updated(t, try.o)
			c.broken["1.0.0"], c.broken["1.1.0"] = true, try.off
			if try.noCopy {
				c.once("1.1.0 backup", false)
			}
			// Another server has its copies in the same folder, and its clock is wrong.
			writeBackup(t, filepath.Join(c.service.Backups, "obhijatra-2031-01-01-0900.zip"), "0.9.0", 9e12)
			i, out := c.installer("1.1.0", "yes\nyes\n")
			err := i.GoBack(t.Context(), try.database)
			if err == nil || !strings.Contains(err.Error(), try.says) || try.off == (c.runs == "1.1.0") {
				t.Errorf("%v\n%s runs\n%s", err, c.runs, out)
			}
			// 1.1.0 has made one more copy when it found the old data. That is the newest, and the wrong one.
			if try.says == "is in a backup" {
				if v := versionIn(t, named(t, err)); v != "1.1.0" {
					t.Errorf("the backup that is named holds the data of %s: %v", v, err)
				}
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
		if err := (site.Config{Data: c.path("data")}).NoteRestore(map[string]any{"step": site.RestoreAfter, "by_installer": true}); err != nil {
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

// Somebody was putting a backup back, and that has not ended. To take that away again would take away their data.
func TestARestoreThatAPersonBegan(t *testing.T) {
	for step, says := range map[string]string{site.RestoreAfter: "obhijatra after-restore\n", site.RestoreMoving: "with the same command"} {
		c := updated(t, nil)
		at := site.Config{Data: c.path("data")}
		if err := at.NoteRestore(map[string]string{"step": step}); err != nil {
			t.Fatal(err)
		}
		c.runs = ""
		try := func(what string, err error) {
			t.Helper()
			for _, says := range []string{says, "obhijatra restore --undo\n"} {
				if err == nil || !strings.Contains(err.Error(), says) {
					t.Errorf("%s, %s: does not say %q: %v", step, what, says, err)
				}
			}
			for _, done := range c.log {
				if done != "1.1.0 version" && done != "1.0.0 version" {
					t.Errorf("%s, %s: did %q", step, what, done)
				}
			}
			c.log = nil
		}
		_, err := c.install("1.1.0", nil)
		try("install", err)
		_, err = c.install("1.2.0", nil)
		try("update", err)
		i, _ := c.installer("1.1.0", "yes\n")
		try("go back", i.GoBack(t.Context(), ""))

		// Without a program there is no command of that name.
		if err := os.Remove(c.Places().Program); err != nil {
			t.Fatal(err)
		}
		if _, err := c.install("1.1.0", nil); err == nil || !strings.Contains(err.Error(), Command(c.path("download-1.1.0"))+" restore --undo") {
			t.Error("names a command that is not there:", err)
		}
	}

	// The commands work on the place to which the backup went, also if the installed server uses another one.
	const first, second = "postgres://x/first", "postgres://x/second"
	for _, x := range []struct {
		was, into, folder string
		typed             Options
		says              []string
	}{
		{first, first, "", nil, []string{"after-restore\n\nThen run this again", "restore --undo\n\nThen run this again"}},
		// Without the name of the other database the server would go on with the one from before.
		{first, second, "", nil, []string{"after-restore --database <address of the database " + second + ">\n\nThen run this again, this time with --database <address of the database " + second + ">\n", "restore --undo\n", "it stays half done"}},
		{"", second, "", nil, []string{"after-restore --database <address of the database " + second + ">\n\nThen run this again, this time with --database <address of the database " + second + ">\n", "it stays half done"}},
		{first, "", "", nil, []string{"after-restore --database=\n\nThen run this again, this time with --database=\n", "restore --undo\n"}},
		// It is named already, and what else was typed must not get lost.
		{first, second, "", Options{optDatabase: second}, []string{"after-restore --database <address of the database " + second + ">\n\nThen run this again\n"}},
		{first, "", "", Options{optDatabase: ""}, []string{"after-restore --database=\n\nThen run this again\n"}},
		{"", "", "other", nil, []string{"after-restore --data ", "Then run this again", "restore --undo --data "}},
	} {
		c := updated(t, Options{optDatabase: x.was})
		o := maps.Clone(x.typed)
		data := c.path("data")
		if x.folder != "" {
			data = c.path(x.folder)
			o = Options{optData: data}
			if err := os.MkdirAll(data, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		if err := (site.Config{Data: data}).NoteRestore(map[string]string{"step": site.RestoreAfter, "database": x.into}); err != nil {
			t.Fatal(err)
		}
		c.runs = ""
		_, err := c.install("1.1.0", o)
		for _, says := range x.says {
			if err == nil || !strings.Contains(err.Error(), says) {
				t.Errorf("from %q to %q %s: does not say %q: %v", x.was, x.into, x.folder, says, err)
			}
		}
	}

	// The rows are in that database already when the folders are moved, so the same command would not work.
	c := updated(t, nil)
	c.runs = ""
	note := func(all map[string]string) {
		t.Helper()
		if err := (site.Config{Data: c.path("data")}).NoteRestore(all); err != nil {
			t.Fatal(err)
		}
	}
	note(map[string]string{"step": site.RestoreMoving, "database": second})
	if _, err := c.install("1.1.0", nil); err == nil || !strings.Contains(err.Error(), "into one more new, empty database. Then run this again, this time with --database <address of that new database>.") {
		t.Error(err)
	}
	// "go-back" takes no such option.
	i, _ := c.installer("1.1.0", "yes\n")
	if err := i.GoBack(t.Context(), ""); err == nil || !strings.Contains(err.Error(), "At its end it says how to go on.") {
		t.Error(err)
	}
	note(map[string]string{"step": site.RestoreAfter, "database": second})
	if err := i.GoBack(t.Context(), ""); err == nil || !strings.Contains(err.Error(), "obhijatra install --database <address of the database "+second+">\n") {
		t.Error(err)
	}
	// "update" takes no such option either, and the program that it fetches is gone afterwards.
	i.Hand = func(_ context.Context, program string, args ...string) error {
		t.Error("handed over to", program, args)
		return nil
	}
	newest := shelf(t, "1.3.0", []byte("1.3.0"), nil)
	if err := i.Update(t.Context(), newest, "test-1", "--yes"); err == nil || !strings.Contains(err.Error(), "obhijatra install --database <address of the database "+second+">\n") {
		t.Error(err)
	}
	// The one that is installed is older than the backup, so it cannot do the rest.
	note(map[string]string{"step": site.RestoreAfter, "version": "1.2.0"})
	if _, err := c.install("1.2.0", nil); err == nil || !strings.Contains(err.Error(), Command(c.path("download-1.2.0"))+" after-restore\n") {
		t.Error(err)
	}
	for what, err := range map[string]error{"go back": i.GoBack(t.Context(), ""), "update": i.Update(t.Context(), newest, "test-1", "--yes")} {
		if err == nil || strings.Contains(err.Error(), "after-restore") || !strings.Contains(err.Error(), "Download version 1.2.0 or a newer one") || !strings.Contains(err.Error(), service.Sudo+"obhijatra restore --undo\n") {
			t.Errorf("%s: %v", what, err)
		}
	}
	// Here only the one that is installed can do it, and not this older one.
	note(map[string]string{"step": site.RestoreAfter, "version": "1.1.0"})
	if _, err := c.install("1.0.5", nil); err == nil || !strings.Contains(err.Error(), service.Sudo+"obhijatra after-restore\n") {
		t.Error(err)
	}

	// One that a step of ours began is undone, and the new version finds the data in order.
	c = updated(t, nil)
	c.runs = ""
	if err := (site.Config{Data: c.path("data")}).NoteRestore(map[string]any{"step": site.RestoreAfter, "by_installer": true}); err != nil {
		t.Fatal(err)
	}
	if out, err := c.install("1.2.0", nil); err != nil || c.runs != "1.2.0" || c.sound() != "" {
		t.Error(out, err)
	}
}

// named returns the backup that a message says to put back.
func named(t *testing.T, err error) string {
	t.Helper()
	_, file, ok := strings.Cut(err.Error(), "restore --replace ")
	if !ok {
		t.Fatal("names no backup:", err)
	}
	file, _, _ = strings.Cut(file, "\n")
	return strings.Trim(file, `"`)
}

// The newest version does not run here, and somebody has only an older one.
func TestAnOlderVersion(t *testing.T) {
	setup := func(changes bool, before ...string) *computer {
		c := newComputer(t)
		c.setUp = true
		for _, v := range append(before, "1.1.0") {
			if _, err := c.install(v, nil); err != nil {
				t.Fatal(err)
			}
		}
		if err := errors.Join(c.Stop(), os.Remove(c.Places().Program)); err != nil {
			t.Fatal(err)
		}
		c.broken["1.2.0"], c.changes["1.2.0"] = true, changes
		_, err := c.install("1.2.0", nil)
		if err == nil || (len(before) == 0) != strings.Contains(err.Error(), "download the version that worked here before") {
			t.Fatal(err)
		}
		c.log = nil
		return c
	}
	for _, before := range [][]string{nil, {"1.0.0"}} {
		c := setup(false, before...)
		if out, err := c.install("1.1.0", nil); err != nil || c.runs != "1.1.0" || c.sound() != "" || there(c.Places().Waiting()) || strings.Contains(out, "go-back") {
			t.Error(before, out, err, c.runs)
		}
		if there(c.Places().Previous) != (before != nil) {
			t.Error("the newer version counts as the one before")
		}
	}

	// It has changed the database already.
	c := setup(true)
	_, err := c.install("1.1.0", nil)
	if err == nil || !strings.Contains(err.Error(), "Download the newest version") || slices.Contains(c.log, "stop") || c.read(c.Places().Program) != "1.2.0" {
		t.Fatal(err, c.log)
	}
	// The program that is installed has changed the database, or is gone. Only this one can do what is named here.
	for _, command := range []string{" stop\n", " restore --replace "} {
		if !strings.Contains(err.Error(), "\n  "+Command(c.path("download-1.1.0"))+command) {
			t.Errorf("does not name %q of this program: %v", command, err)
		}
	}
	if v := versionIn(t, named(t, err)); v != "1.1.0" {
		t.Error("the backup that is named holds the data of", v)
	}
	if _, err := c.run(t.Context(), &strings.Builder{}, c.path("download-1.1.0"), "restore", "--replace", named(t, err)); err != nil {
		t.Fatal(err)
	}
	if out, err := c.install("1.1.0", nil); err != nil || c.runs != "1.1.0" || c.sound() != "" {
		t.Error("what it said does not help:", out, err)
	}

	// As long as the newer one runs, nothing happens by mistake.
	c = updated(t, nil)
	if _, err := c.install("1.0.5", nil); err == nil || !strings.Contains(err.Error(), "first stop the server") || c.runs != "1.1.0" {
		t.Error(err, c.runs)
	}
	if _, err := c.install("1.0.0", nil); err == nil || !strings.Contains(err.Error(), "obhijatra go-back") || c.runs != "1.1.0" {
		t.Error(err, c.runs)
	}
	// One that is starting does not answer yet.
	c.runs, c.used = "", true
	n := running.Begin(c.path("data"), "1.1.0")
	if _, err := c.install("1.0.5", nil); err == nil || !strings.Contains(err.Error(), "first stop the server") || slices.Contains(c.log, "stop") {
		t.Error(err, c.log)
	}
	// It was killed, and its note says for a while longer that it is starting.
	c.used = false
	if _, err := c.install("1.0.5", nil); err == nil || strings.Contains(err.Error(), "stop the server") {
		t.Error("somebody has stopped it:", err)
	}
	n.End(nil)
	// And one that is off is only replaced by a person who wants that.
	c = setup(false)
	i, out := c.installer("1.1.0", "no\n")
	if err := i.Install(t.Context(), nil); err == nil || !strings.Contains(out.String(), "the newer one") || c.read(c.Places().Program) != "1.2.0" {
		t.Error(out, err)
	}
}

func TestCommand(t *testing.T) {
	for _, x := range []struct {
		program string
		windows bool
		want    string
	}{
		{`/home/a/obhijatra-1.0.0`, false, service.Sudo + `/home/a/obhijatra-1.0.0`},
		{`/home/a b/obhijatra-1.0.0`, false, service.Sudo + `"/home/a b/obhijatra-1.0.0"`},
		{`C:\Users\Ann\obhijatra-1.0.0.exe`, true, service.Sudo + `C:\Users\Ann\obhijatra-1.0.0.exe`},
		// Without the sign PowerShell only repeats a text in quotation marks.
		{`C:\Users\Ann B\obhijatra-1.0.0.exe`, true, `& "C:\Users\Ann B\obhijatra-1.0.0.exe"`},
	} {
		if got := typed(x.program, x.windows); got != x.want {
			t.Errorf("%s: %s", x.program, got)
		}
	}
}

// Nobody knows which version was here when its program is gone, but the data show whether another one can use them.
func TestAnOlderVersionWithoutTheProgram(t *testing.T) {
	for name, o := range map[string]Options{"built-in": nil, "PostgreSQL": {optDatabase: "postgres://x/first"}} {
		c := updated(t, o)
		c.changes["1.2.0"] = true
		if _, err := c.install("1.2.0", nil); err != nil { // so the newest copy is one of 1.1.0
			t.Fatal(err)
		}
		if err := errors.Join(c.Stop(), os.Remove(c.Places().Program)); err != nil {
			t.Fatal(err)
		}
		c.log = nil
		_, err := c.install("1.0.0", nil)
		if err == nil || !strings.Contains(err.Error(), "Download the newest version") || strings.Contains(err.Error(), "--database") != (o != nil) || slices.Contains(c.log, "stop") || there(c.Places().Program) {
			t.Error(name, err, c.log)
		}
		if o == nil && versionIn(t, named(t, err)) != "1.0.0" {
			t.Error("the backup that is named holds the data of", versionIn(t, named(t, err)))
		}
	}
	// Somebody has put the program itself there.
	c := updated(t, nil)
	c.runs = ""
	c.write(c.Places().Program, "1.0.0")
	i, _ := c.installer("1.0.0", "yes\n")
	if err := i.GoBack(t.Context(), ""); err == nil || !strings.Contains(err.Error(), "Download the newest version") || strings.Contains(err.Error(), "PostgreSQL") {
		t.Error(err)
	}
}

// restless is a computer on which 1.1.0 is ended from outside whenever it starts, and the system starts it again.
type restless struct {
	*computer
	stop chan struct{}
	done sync.WaitGroup
}

func (r *restless) Start() error {
	if r.read(r.Places().Program) != "1.1.0" {
		return r.computer.Start()
	}
	r.stop = make(chan struct{})
	r.done.Go(func() {
		for {
			n := running.Begin(r.service.Data, "1.1.0")
			select {
			case <-time.After(150 * time.Millisecond):
			case <-r.stop:
				n.End(nil)
				return
			}
		}
	})
	return r.step("start 1.1.0", func() error { return nil })
}

func (r *restless) Stop() error {
	if r.stop != nil {
		close(r.stop)
		r.done.Wait()
		r.stop = nil
	}
	return r.computer.Stop()
}

// Memory is short, for example. The note about the start is always fresh, and the server never gets any further.
func TestAVersionThatIsEndedAgainAndAgain(t *testing.T) {
	c := newComputer(t)
	if _, err := c.install("1.0.0", nil); err != nil {
		t.Fatal(err)
	}
	ctx, end := context.WithTimeout(t.Context(), time.Minute)
	defer end()
	i, _ := c.installer("1.1.0", "")
	i.Machine = &restless{computer: c}
	if err := i.Install(ctx, nil); err == nil || !strings.Contains(err.Error(), "ended without a word") || !strings.Contains(err.Error(), "runs as before") || c.runs != "1.0.0" {
		t.Error(err, c.runs)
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

	// A server that runs writes nothing for hours, and one that was killed leaves its note behind.
	out.Reset()
	c.log = nil
	hoursAgo := time.Now().Add(-5 * time.Hour)
	if err := os.Chtimes(filepath.Join(c.path("data"), running.File), hoursAgo, hoursAgo); err != nil {
		t.Fatal(err)
	}
	if err := i.Start(t.Context()); err != nil || len(c.log) != 0 || !strings.Contains(out.String(), "running already") {
		t.Error("cut everybody off:", out, err, c.log)
	}
	c.runs = ""
	if err := i.Start(t.Context()); err != nil || c.runs != "1.0.0" {
		t.Error("took a note for a server:", err)
	}

	// One that starts already is left alone. It may be copying the database.
	if err := c.Stop(); err != nil {
		t.Fatal(err)
	}
	c.log, c.used = nil, true
	starting := running.Begin(c.path("data"), "1.0.0")
	ctx, stop := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer stop()
	if err := i.Start(ctx); err == nil || !strings.Contains(err.Error(), "goes on starting") || len(c.log) != 0 {
		t.Error("somebody typed Ctrl-C:", err, c.log)
	}
	soon := func(f func()) { time.AfterFunc(200*time.Millisecond, f) }
	soon(func() { starting.Ready(running.State{}) })
	if err := i.Start(t.Context()); err != nil || len(c.log) != 0 {
		t.Error(err, c.log)
	}
	// It ends, and then this starts it.
	failing := running.Begin(c.path("data"), "1.0.0")
	soon(func() { failing.End(errors.New("the port is taken")) })
	if err := i.Start(t.Context()); err != nil || !slices.Contains(c.log, "start 1.0.0") {
		t.Error(err, c.log)
	}
	// Somebody stops it. It has said that it was there, so there is nothing to wait for, and it is no secret why it is gone.
	stopped := running.Begin(c.path("data"), "1.0.0")
	soon(func() { stopped.End(nil) })
	i.Patience = time.Hour
	if _, err := i.wait(t.Context(), c.path("data"), "1.0.0", 0); err == nil || !strings.Contains(err.Error(), "stopped while it was starting") {
		t.Error(err)
	}
	i.Patience = 300 * time.Millisecond
	// It was killed while it was starting, which is no reason to wait for it.
	c.used, c.log, c.runs = false, nil, ""
	killed := running.Begin(c.path("data"), "1.0.0")
	defer killed.End(nil)
	out.Reset()
	if err := i.Start(t.Context()); err != nil || strings.Contains(out.String(), "starting already") || !slices.Contains(c.log, "start 1.0.0") {
		t.Error(out, err, c.log)
	}

	// With a full disk nothing can be written down.
	was := free
	defer func() { free = was }()
	free = func(string) (int64, error) { return 0, nil }
	if err := c.Stop(); err != nil {
		t.Fatal(err)
	}
	i.Machine = nothing{c}
	if err := i.Start(t.Context()); err == nil || !strings.Contains(err.Error(), "is full") {
		t.Error("does not say that the disk is full:", err)
	}
	i.Machine, free = c, was

	c.broken["1.0.0"] = true
	if err := errors.Join(c.Stop(), i.Start(t.Context())); err == nil || !strings.Contains(err.Error(), "broken on purpose") {
		t.Error("nobody is told that it does not start:", err)
	}
}

// nothing is a computer that starts a server of which nobody hears anything.
type nothing struct{ *computer }

func (nothing) Start() error { return nil }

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
		// The note of this start would count for the next one if that came in the same millisecond, as on no real computer.
		time.Sleep(2 * time.Millisecond)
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
