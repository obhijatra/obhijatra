// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package install

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/backup"
	"github.com/obhijatra/obhijatra/server/internal/running"
	"github.com/obhijatra/obhijatra/server/internal/service"
	"github.com/obhijatra/obhijatra/server/internal/settings"
	"github.com/obhijatra/obhijatra/server/internal/site"
)

// computer is a machine on which everything is a file: a program is one that holds its version, and the database
// one that holds the version that wrote it.
type computer struct {
	t       *testing.T
	dir     string
	service *service.Plan // nil if there is none
	runs    string        // the version that runs, or ""
	used    bool          // some process has the data folder, although nothing answers
	note    *running.Note // what it says about itself
	log     []string
	// broken versions start, change the database and end.
	broken map[string]bool
	// changes says which versions change the tables.
	changes map[string]bool
	kept    int // copies of the database
	setUp   bool
	// wrong is asked before and after every step what goes wrong there.
	wrong func(step int, after bool) error
	steps int
}

func (c *computer) path(name string) string { return filepath.Join(c.dir, name) }

func (c *computer) read(name string) string {
	b, err := os.ReadFile(name)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		c.t.Fatal(err)
	}
	return string(b)
}

func (c *computer) write(name, text string) {
	c.t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o700), os.WriteFile(name, []byte(text), 0o600)); err != nil {
		c.t.Fatal(err)
	}
}

// step is anything that can go wrong on a computer.
func (c *computer) step(what string, do func() error) error {
	c.log = append(c.log, what)
	c.steps++
	n := c.steps
	if c.wrong != nil {
		if err := c.wrong(n, false); err != nil {
			return err
		}
	}
	err := do()
	if c.wrong != nil {
		err = errors.Join(err, c.wrong(n, true))
	}
	return err
}

func (c *computer) Admin(string) error { return nil }
func (c *computer) Places() service.Places {
	return service.Places{Program: c.path("bin/obhijatra"), Previous: c.path("bin/previous"), Settings: c.path("etc/settings.env"),
		Data: c.path("data"), Keys: c.path("keys/keys.json"), Backups: c.path("backups [1]"), Errors: c.path("last-error.txt")}
}
func (c *computer) Installed() bool { return c.service != nil }
func (c *computer) Register(p service.Plan) error {
	return c.step("register", func() error {
		if filepath.Base(p.Backups) == "gone" {
			return errors.New("the folder for the backups is not there")
		}
		c.service = &p
		c.write(p.Places.Settings, p.Settings)
		return os.MkdirAll(p.Backups, 0o700)
	})
}
func (c *computer) Stop() error {
	return c.step("stop", func() error {
		if c.runs != "" {
			c.note.End(nil)
		}
		c.runs = ""
		return nil
	})
}
func (c *computer) Remove() error {
	c.service, c.runs = nil, ""
	return os.Remove(c.Places().Program)
}
func (c *computer) Replace(program, with string) error {
	return c.step("replace "+filepath.Base(program), func() error {
		b, err := os.ReadFile(with)
		if err == nil {
			c.write(program, string(b))
		}
		return err
	})
}
func (c *computer) Move(program, from string) error {
	return c.step("move "+filepath.Base(program), func() error { return os.Rename(from, program) })
}

// db is where the data are with these options.
func (c *computer) db(o Options) string {
	if at := o[optDatabase]; at != "" {
		return c.path("postgres " + filepath.Base(at))
	}
	return filepath.Join(o[optData], "db")
}

// Start does what a server does when it starts.
func (c *computer) Start() error {
	return c.step("start "+c.read(c.Places().Program), func() error {
		c.serve()
		return nil
	})
}

func (c *computer) serve() {
	if c.runs != "" {
		return // as every system does
	}
	v := c.read(c.Places().Program)
	o := c.options()
	c.write(filepath.Join(c.service.Data, "x"), "")
	n := running.Begin(c.service.Data, v)
	c.note = n
	if err := c.halfWay(o); err != nil {
		n.End(err)
		return
	}
	db := c.db(o)
	from, last := c.read(db), c.read(db+" last used by")
	if from != "" && from > v {
		n.End(errors.New("the data comes from a newer version"))
		return
	}
	if from != "" && last != v && o[OptNoBackup] == "" {
		c.backup(last, "-before-update")
	}
	c.write(db+" last used by", v)
	if from == "" || c.changes[v] {
		c.write(db, v)
	}
	if c.broken[v] {
		n.End(errors.New("broken on purpose"))
		return
	}
	c.runs = v
	n.Ready(running.State{Listens: "http://localhost:8080"})
}

// halfWay returns an error if a restore broke off.
func (c *computer) halfWay(o Options) error {
	if step, err := (site.Config{Data: o[optData]}).Restore(nil); err != nil || step != "" {
		return errors.Join(err, errors.New("a backup was being put back, and that broke off"))
	}
	return nil
}

// undo is "restore --undo".
func (c *computer) undo(at site.Config) (bool, error) {
	var was struct{ Database, Holds string }
	if step, err := at.Restore(&was); step == "" || err != nil {
		return false, err
	}
	if was.Database != "" {
		c.write(was.Database, was.Holds)
		c.write(was.Database+" last used by", was.Holds)
	}
	return true, at.NoteRestore(nil)
}

// restore puts a backup back in the steps of the real one. Between them the power can go.
func (c *computer) restore(at site.Config, db, file string) error {
	if _, err := c.undo(at); err != nil {
		return err
	}
	from := c.read(db)
	if at.DatabaseURL != "" && from != "" {
		return errors.New("the database is not empty")
	}
	v := versionIn(c.t, file)
	put := func() error {
		c.write(db, v)
		c.write(db+" last used by", v)
		return nil
	}
	note := map[string]any{"step": site.RestoreMoving, "by_installer": true}
	if at.DatabaseURL != "" {
		_ = put()
	} else {
		note["database"], note["holds"] = db, from
	}
	if err := at.NoteRestore(note); err != nil {
		return err
	}
	if at.DatabaseURL == "" {
		if err := c.step("put the rows in their place", put); err != nil {
			_, err2 := c.undo(at)
			return errors.Join(err, err2)
		}
	}
	note["step"] = site.RestoreAfter
	if err := at.NoteRestore(note); err != nil {
		return err
	}
	return c.step("the last step", func() error { return at.NoteRestore(nil) })
}

func (c *computer) backup(version, kind string) {
	c.kept++
	name := fmt.Sprintf("%s/obhijatra-2027-01-05-020%d%s.zip", c.service.Backups, c.kept, kind)
	writeBackup(c.t, name, version, int64(1000*c.kept))
}

// run is what a version of the program does.
func (c *computer) run(ctx context.Context, tell io.Writer, program string, args ...string) (said string, err error) {
	v := c.read(program)
	err = c.step(v+" "+args[0], func() error {
		if v == "" {
			return errors.New("there is no program " + program)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		f := flag.NewFlagSet(args[0], flag.ContinueOnError)
		o := c.options()
		if o == nil {
			o = Options{}
		}
		data, database := f.String("data", o[optData], ""), f.String("database", o[optDatabase], "")
		_, since, _, undo := f.String("keys", "", ""), f.Int("since", 0, ""), f.Bool("replace", false, ""), f.Bool("undo", false, "")
		if err := f.Parse(args[1:]); err != nil {
			return err
		}
		db := c.db(Options{optData: *data, optDatabase: *database})
		from := c.read(db)
		if err := c.halfWay(Options{optData: *data}); err != nil && (args[0] == "inspect" || args[0] == "backup" || args[0] == "setup-code") {
			return err
		}
		switch args[0] {
		case "version":
			said = "obhijatra " + v + "\n"
		case "inspect":
			b, err := json.Marshal(site.Found{Fits: from <= v, Empty: from == "", Records: *since, Sessions: *since / 500})
			said = string(b)
			return err
		case "restore":
			at := site.Config{Data: *data, DatabaseURL: *database}
			if *undo {
				if done, err := c.undo(at); err != nil || !done {
					return errors.Join(err, errors.New("there is nothing to undo"))
				}
				return nil
			}
			c.log = append(c.log, "restored "+strings.TrimSuffix(filepath.Base(f.Arg(0))[len("obhijatra-2027-01-05-"):], ".zip"))
			if err := c.restore(at, db, f.Arg(0)); err != nil {
				return err
			}
			_, _ = fmt.Fprintln(tell, "Put back.")
		case "backup":
			if from > v {
				return errors.New("the data comes from a newer version")
			}
			c.backup(v, "")
		case "register":
		case "setup-code":
			if c.setUp {
				return errors.New("already set up")
			}
			said = "ABCDE-FGHJK\n"
		default:
			c.t.Errorf("version %s was asked for %q", v, args)
		}
		return nil
	})
	return said, err
}

func newComputer(t *testing.T) *computer {
	return &computer{t: t, dir: t.TempDir(), broken: map[string]bool{}, changes: map[string]bool{}}
}

// installer is a new program of some version, and a person who types.
func (c *computer) installer(version, types string) (*Installer, *strings.Builder) {
	self := c.path("download-" + version)
	c.write(self, version)
	out := &strings.Builder{}
	i := &Installer{Machine: c, Out: out, Self: self, Version: version, Program: c.run, Patience: 300 * time.Millisecond,
		Check: func(o Options) (string, bool, error) {
			if o["OBHIJATRA_LISTEN"] == "bad" {
				return "", false, errors.New("a bad option")
			}
			return "http://localhost:8080", o[optOffice] != "", nil
		},
		Answers: func(context.Context, running.State) error {
			if c.runs == "" {
				return errors.New("nobody answers")
			}
			return nil
		},
		Used: func(string) bool { return c.runs != "" || c.used }}
	if types != "" {
		i.In = bufio.NewReader(strings.NewReader(types))
	}
	return i, out
}

func (c *computer) install(version string, o Options) (string, error) {
	i, out := c.installer(version, "")
	err := i.Install(c.t.Context(), o)
	return out.String(), err
}

func (c *computer) options() Options {
	o, err := settings.Read(c.Places().Settings)
	if err != nil {
		c.t.Fatal(err)
	}
	return o
}

func TestInstall(t *testing.T) {
	c := newComputer(t)
	out, err := c.install("1.0.0", nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.runs != "1.0.0" || !strings.Contains(out, "ABCDE-FGHJK") || !strings.Contains(out, "http://localhost:8080") {
		t.Errorf("%q runs; %s", c.runs, out)
	}
	if o := c.options(); o[optData] != c.path("data") || len(o) != 3 {
		t.Error(o)
	}

	// The same again, with an option: the others stay, and nobody is told a code that does not work any more.
	c.setUp = true
	if out, err = c.install("1.0.0", Options{"OBHIJATRA_URL": "https://a.example"}); err != nil || strings.Contains(out, "Set-up code") {
		t.Error(out, err)
	}
	if o := c.options(); o["OBHIJATRA_URL"] != "https://a.example" || len(o) != 4 {
		t.Error(o)
	}
	if c.read(c.Places().Previous) != "" {
		t.Error("a version before, although there was none")
	}
	// An option that serve would refuse changes nothing, and neither does a folder that means something else for
	// the service than for whoever types it.
	c.log = nil
	if _, err := c.install("1.0.0", Options{"OBHIJATRA_LISTEN": "bad"}); err == nil || len(c.log) != 1 {
		t.Error(err, c.log)
	}
	if _, err := c.install("1.0.0", Options{optData: "here"}); err == nil {
		t.Error("took a folder that is not a full path")
	}
	// An option without a value is taken out.
	if _, err := c.install("1.0.0", Options{"OBHIJATRA_URL": ""}); err != nil || len(c.options()) != 3 {
		t.Error(err, c.options())
	}
}

func TestInstallAsks(t *testing.T) {
	c := newComputer(t)
	i, out := c.installer("1.0.0", "4\n2\n8.8.8.8\n192.168.1.10\nbackups\n"+c.path("stick")+"\n")
	if err := i.Install(t.Context(), nil); err != nil {
		t.Fatal(out, err)
	}
	if o := c.options(); o[optOffice] != "192.168.1.10" || o[optBackups] != c.path("stick") || !c.service.Open {
		t.Error(o)
	}
	for _, said := range []string{"please type 1, 2 or 3", "is an address on the internet", "not the full path"} {
		if !strings.Contains(out.String(), said) {
			t.Errorf("did not say %q: %s", said, out)
		}
	}

	// Nobody is asked when there are options already.
	i, out = c.installer("1.0.0", "x\n")
	if err := i.Install(t.Context(), nil); err != nil || strings.Contains(out.String(), "Who will use it") {
		t.Error(out, err)
	}

	// Whoever goes away in the middle changes nothing, also where there is a usual answer.
	for _, said := range []string{"2\n", "2\n192.168.1.10\n"} {
		c = newComputer(t)
		i, _ = c.installer("1.0.0", said)
		if err := i.Install(t.Context(), nil); err == nil || len(c.log) != 0 {
			t.Error(said, err, c.log)
		}
	}
}

func TestAServerThatDoesNotStart(t *testing.T) {
	c := newComputer(t)
	c.broken["1.0.0"] = true
	_, err := c.install("1.0.0", nil)
	if err == nil || !strings.Contains(err.Error(), "broken on purpose") {
		t.Fatal(err)
	}
	if c.log[len(c.log)-1] != "stop" {
		t.Error("it is left to try for ever:", c.log)
	}
	// With what it needs, it goes on from there.
	c.broken["1.0.0"] = false
	if _, err := c.install("1.0.0", nil); err != nil || c.runs != "1.0.0" {
		t.Error(err)
	}
}

func TestUpdate(t *testing.T) {
	c := newComputer(t)
	for _, v := range []string{"1.0.0", "1.1.0", "1.2.0"} {
		c.changes[v] = true
		if out, err := c.install(v, nil); err != nil {
			t.Fatal(out, err)
		}
	}
	if c.runs != "1.2.0" || c.read(c.Places().Previous) != "1.1.0" || c.kept != 2 {
		t.Error(c.runs, c.read(c.Places().Previous), c.kept)
	}
	if _, err := c.install("1.1.5", nil); err == nil || !strings.Contains(err.Error(), "go-back") || c.runs != "1.2.0" {
		t.Error("an older version was put in place of a newer one:", err)
	}
	i, _ := c.installer("1.3.0", "no\n")
	if err := i.Install(t.Context(), nil); err == nil || c.runs != "1.2.0" {
		t.Error("it was not asked for:", err)
	}
	// Without a copy only once.
	if _, err := c.install("1.4.0", Options{OptNoBackup: "1"}); err != nil || c.kept != 2 || c.options()[OptNoBackup] != "" {
		t.Error(err, c.kept, c.options())
	}
}

func TestAnUpdateThatFails(t *testing.T) {
	for _, change := range []bool{false, true} {
		t.Run(fmt.Sprint("changes the database: ", change), func(t *testing.T) {
			c := newComputer(t)
			if _, err := c.install("1.0.0", Options{"OBHIJATRA_URL": "https://a.example"}); err != nil {
				t.Fatal(err)
			}
			c.broken["1.1.0"], c.changes["1.1.0"] = true, change
			out, err := c.install("1.1.0", Options{"OBHIJATRA_URL": "https://b.example"})
			if err == nil || !strings.Contains(err.Error(), "broken on purpose") || !strings.Contains(err.Error(), "runs as before") {
				t.Error(err)
			}
			if c.runs != "1.0.0" || c.read(c.db(c.options())) != "1.0.0" || c.options()["OBHIJATRA_URL"] != "https://a.example" {
				t.Error(c.runs, c.read(c.db(c.options())), c.options())
			}
			if strings.Contains(out, "Put back.") != change {
				t.Error(out)
			}
			// A database that was put back has signed everyone out, so then something did change.
			if strings.Contains(err.Error(), "nothing was changed") == change || strings.Contains(err.Error(), "sign in again") != change {
				t.Error(err)
			}
		})
	}
	// The database goes back at the first try, and the program only at the second.
	for _, step := range []struct {
		name  string
		after bool // it was done, and still it ends with an error
	}{{"move obhijatra", false}, {"the last step", true}} {
		t.Run("twice, because of: "+step.name, func(t *testing.T) {
			c := newComputer(t)
			if _, err := c.install("1.0.0", nil); err != nil {
				t.Fatal(err)
			}
			c.broken["1.1.0"], c.changes["1.1.0"] = true, true
			put, done := false, false
			c.wrong = func(_ int, after bool) error {
				last := c.log[len(c.log)-1]
				put = put || last == "the last step"
				if done || !put || last != step.name || after != step.after {
					return nil
				}
				done = true
				return errWrong
			}
			_, err := c.install("1.1.0", nil)
			if !done || err == nil || !strings.Contains(err.Error(), "runs as before") || !strings.Contains(err.Error(), "sign in again") || c.runs != "1.0.0" {
				t.Error(done, err, c.runs, c.log)
			}
		})
	}
	t.Run("PostgreSQL", func(t *testing.T) {
		c := newComputer(t)
		if _, err := c.install("1.0.0", Options{optDatabase: "postgres://x/y"}); err != nil {
			t.Fatal(err)
		}
		c.broken["1.1.0"], c.changes["1.1.0"] = true, true
		if _, err := c.install("1.1.0", nil); err == nil || !strings.Contains(err.Error(), "go-back --database") || c.runs != "" {
			t.Fatal(err, c.runs)
		}
		// What it says there works.
		i, out := c.installer("1.1.0", "yes\n")
		if err := i.GoBack(t.Context(), "postgres://x/empty"); err != nil || c.runs != "1.0.0" || c.options()[optDatabase] != "postgres://x/empty" {
			t.Error(out, err, c.runs, c.options())
		}
	})
	t.Run("PostgreSQL, and the copy is in another folder", func(t *testing.T) {
		c := newComputer(t)
		if _, err := c.install("1.0.0", Options{optDatabase: "postgres://x/y"}); err != nil {
			t.Fatal(err)
		}
		c.broken["1.1.0"], c.changes["1.1.0"] = true, true
		if _, err := c.install("1.1.0", Options{optBackups: c.path("stick")}); err == nil || !strings.Contains(err.Error(), "go-back --database") {
			t.Fatal(err)
		}
		i, out := c.installer("1.1.0", "yes\n")
		if err := i.GoBack(t.Context(), "postgres://x/empty"); err != nil || c.runs != "1.0.0" {
			t.Error(out, err, c.runs)
		}
	})
	t.Run("the copy is in another folder", func(t *testing.T) {
		c := newComputer(t)
		if _, err := c.install("1.0.0", nil); err != nil {
			t.Fatal(err)
		}
		c.broken["1.1.0"], c.changes["1.1.0"] = true, true
		_, err := c.install("1.1.0", Options{optBackups: c.path("stick")})
		if err == nil || !strings.Contains(err.Error(), "runs as before") || c.runs != "1.0.0" || c.options()[optBackups] != c.Places().Backups {
			t.Error(err, c.runs, c.options())
		}
	})
	t.Run("the way back that was there stays", func(t *testing.T) {
		c := newComputer(t)
		c.broken["1.2.0"], c.changes["1.2.0"] = true, true
		for _, v := range []string{"1.0.0", "1.1.0"} {
			if _, err := c.install(v, nil); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := c.install("1.2.0", nil); err == nil || c.runs != "1.1.0" || c.read(c.Places().Previous) != "1.0.0" {
			t.Error(err, c.runs, c.read(c.Places().Previous))
		}
	})
	t.Run("no copy, because somebody chose that", func(t *testing.T) {
		c := newComputer(t)
		if _, err := c.install("1.0.0", nil); err != nil {
			t.Fatal(err)
		}
		c.broken["1.1.0"], c.changes["1.1.0"] = true, true
		out, err := c.install("1.1.0", Options{OptNoBackup: "1"})
		if err == nil || !strings.Contains(err.Error(), "no backup from before that") || !strings.Contains(out, "no way back except a backup of your own") ||
			strings.Contains(out, "is copied first") || strings.Contains(out, "copies the database first") {
			t.Error(out, err)
		}
		// The next version puts it right, and nothing of that choice is left.
		c.changes["1.1.1"] = true
		if _, err := c.install("1.1.1", nil); err != nil || c.runs != "1.1.1" || c.kept != 1 {
			t.Error(err, c.runs, c.kept)
		}
	})
	t.Run("two copies of the same version", func(t *testing.T) {
		c := newComputer(t)
		if _, err := c.install("1.0.0", nil); err != nil {
			t.Fatal(err)
		}
		c.broken["1.1.0"], c.changes["1.1.0"] = true, true
		for range 2 {
			c.log = nil
			if _, err := c.install("1.1.0", nil); err == nil || c.runs != "1.0.0" {
				t.Fatal(err, c.runs)
			}
			if want := fmt.Sprintf("restored 020%d-before-update", c.kept); !slices.Contains(c.log, want) {
				t.Error("not the copy of this update:", want, c.log)
			}
		}
		// Those copies are too old for one that makes none: records can have arrived since.
		if _, err := c.install("1.1.0", Options{OptNoBackup: "1"}); err == nil || !strings.Contains(err.Error(), "no backup from before that") || c.kept != 2 {
			t.Error(err, c.kept)
		}
	})
	t.Run("somebody breaks it off", func(t *testing.T) {
		c := newComputer(t)
		if _, err := c.install("1.0.0", nil); err != nil {
			t.Fatal(err)
		}
		c.changes["1.1.0"] = true
		ctx, stop := context.WithCancel(t.Context())
		c.wrong = func(int, bool) error {
			if c.log[len(c.log)-1] == "start 1.1.0" {
				stop()
			}
			return nil
		}
		i, _ := c.installer("1.1.0", "")
		i.Machine = silent{c}
		if err := i.Install(ctx, nil); err == nil || !strings.Contains(err.Error(), "somebody broke it off") || c.sound() != "" || c.runs != "1.0.0" {
			t.Error(err, c.runs)
		}
	})
	t.Run("a service that says why before it has a log", func(t *testing.T) {
		c := newComputer(t)
		i, _ := c.installer("1.0.0", "")
		i.Machine, i.Patience = mute{c}, time.Hour
		if err := i.Install(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "the port is taken") {
			t.Error(err)
		}
	})
	t.Run("a service that says nothing", func(t *testing.T) {
		c := newComputer(t)
		if _, err := c.install("1.0.0", nil); err != nil {
			t.Fatal(err)
		}
		i, _ := c.installer("1.1.0", "")
		i.Machine = silent{c}
		if err := i.Install(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "no server has said anything") || c.runs != "1.0.0" {
			t.Error(err, c.runs)
		}
	})
}

// silent is a computer that starts no program of version 1.1.0.
type silent struct{ *computer }

func (s silent) Start() error {
	if s.read(s.Places().Program) == "1.1.0" {
		return s.step("start 1.1.0", func() error { return nil })
	}
	return s.computer.Start()
}

// mute is a computer on which the server ends before it can write anything where it usually does.
type mute struct{ *computer }

func (m mute) Start() error {
	m.write(m.Places().Errors, "the port is taken\n")
	return nil
}

func TestAnotherWayToEncrypt(t *testing.T) {
	c := newComputer(t)
	if _, err := c.install("1.0.0", Options{optOffice: "192.168.1.10", "OBHIJATRA_OFFICE_PAGE": ":8080"}); err != nil {
		t.Fatal(err)
	}
	out, err := c.install("1.0.0", Options{optDomain: "survey.example.org"})
	if o := c.options(); err != nil || o[optOffice] != "" || o["OBHIJATRA_OFFICE_PAGE"] != "" || o[optDomain] == "" || !strings.Contains(out, "No longer used: OBHIJATRA_OFFICE=192.168.1.10") {
		t.Error(out, err, o)
	}
}

func TestAnotherPlace(t *testing.T) {
	c := newComputer(t)
	if _, err := c.install("1.0.0", nil); err != nil {
		t.Fatal(err)
	}
	c.log = nil
	for _, o := range []Options{{optData: c.path("other")}, {optDatabase: "postgres://x/empty"}} {
		if _, err := c.install("1.0.0", o); err == nil || !strings.Contains(err.Error(), "would start empty") || c.runs != "1.0.0" || slices.Contains(c.log, "stop") {
			t.Error(o, err, c.runs, c.log)
		}
	}
	c.write(c.path("other/db"), "1.0.0")
	c.write(c.path("other/db last used by"), "1.0.0")
	if _, err := c.install("1.0.0", Options{optData: c.path("other")}); err != nil || c.service.Data != c.path("other") {
		t.Error("the data were there:", err)
	}
	// Nothing is lost where nothing was.
	if err := os.Remove(c.path("other/db")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.install("1.0.0", Options{optDatabase: "postgres://x/empty"}); err != nil {
		t.Error(err)
	}
}

// The files of a server with PostgreSQL are in the folder for data all the same.
func TestAnotherPlaceWithoutTheFiles(t *testing.T) {
	c := newComputer(t)
	if _, err := c.install("1.0.0", Options{optDatabase: "postgres://x/y"}); err != nil {
		t.Fatal(err)
	}
	// The server makes this folder itself, and what is in it did not arrive completely.
	c.write(c.path("data/files/incoming/put-1"), "")
	c.write(c.path("empty/files/incoming/put-1"), "")
	if _, err := c.install("1.0.0", Options{optData: c.path("empty")}); err != nil {
		t.Fatal("there was no photo to miss:", err)
	}
	if _, err := c.install("1.0.0", Options{optData: c.path("data")}); err != nil {
		t.Fatal(err)
	}
	c.write(c.path("data/files/ab/cd/abcd"), "a photo")
	c.write(c.path("big/files/incoming/put-1"), "")
	if _, err := c.install("1.0.0", Options{optData: c.path("big")}); err == nil || !strings.Contains(err.Error(), "photos and other files are not in the new folder") || c.service.Data != c.path("data") {
		t.Fatal(err)
	}
	c.write(c.path("big/files/ab/cd/abcd"), "a photo")
	if _, err := c.install("1.0.0", Options{optData: c.path("big")}); err != nil || c.service.Data != c.path("big") {
		t.Error(err)
	}
}

// reader is a keyboard that does something as soon as it is asked for the n-th line.
type reader struct {
	n    int
	do   func()
	then string
}

func (r *reader) Read(b []byte) (int, error) {
	if r.n--; r.n > 0 {
		return copy(b, "yes\n"), nil
	}
	r.do()
	time.Sleep(20 * time.Millisecond) // the person presses Enter after that
	return copy(b, r.then), nil
}

// Whoever types Ctrl-C before the first change has changed nothing, whatever they type afterwards.
func TestBreakingOffBeforeTheFirstChange(t *testing.T) {
	setup := func() (*computer, context.Context, func()) {
		c := newComputer(t)
		c.changes["1.1.0"] = true
		if _, err := c.install("1.0.0", nil); err != nil {
			t.Fatal(err)
		}
		ctx, stop := context.WithCancel(t.Context())
		return c, ctx, stop
	}
	unchanged := func(c *computer, runs string, out fmt.Stringer, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "nothing was changed") || c.runs != runs || slices.Contains(c.log, "stop") || c.service == nil {
			t.Error(err, c.runs, c.log, out)
		}
	}
	c, ctx, stop := setup()
	c.log = nil
	i, out := c.installer("1.1.0", "")
	i.In = bufio.NewReader(&reader{n: 1, do: stop, then: "\n"})
	unchanged(c, "1.0.0", out, i.Install(ctx, nil))
	i.In, i.Yes = nil, true // nobody is asked
	unchanged(c, "1.0.0", out, i.Install(ctx, nil))
	c.wrong = nil
	unchanged(c, "1.0.0", out, i.Uninstall(ctx))

	for _, moment := range []string{"backup false", "backup true", "inspect false", "inspect true"} {
		c, ctx, stop = setup()
		if _, err := c.install("1.1.0", nil); err != nil {
			t.Fatal(err)
		}
		c.log = nil
		c.wrong = func(_ int, after bool) error {
			if fmt.Sprint(c.log[len(c.log)-1], " ", after) == "1.1.0 "+moment {
				stop()
			}
			return nil
		}
		i, out = c.installer("1.1.0", "")
		i.Yes = true
		unchanged(c, "1.1.0", out, i.GoBack(ctx, ""))
	}
}

func TestGoBack(t *testing.T) {
	setup := func(t *testing.T, change bool) *computer {
		c := newComputer(t)
		if _, err := c.install("1.0.0", nil); err != nil {
			t.Fatal(err)
		}
		c.changes["1.1.0"] = change
		if _, err := c.install("1.1.0", nil); err != nil {
			t.Fatal(err)
		}
		c.log = nil
		return c
	}
	t.Run("without losing anything", func(t *testing.T) {
		c := setup(t, false)
		i, out := c.installer("1.1.0", "")
		if err := i.GoBack(t.Context(), ""); err != nil || c.runs != "1.0.0" {
			t.Fatal(out, err)
		}
		if slices.Contains(c.log, "1.0.0 restore") {
			t.Error("put something back for no reason")
		}
		if err := i.GoBack(t.Context(), ""); err == nil || !strings.Contains(err.Error(), "not here any more") || c.runs != "1.0.0" {
			t.Error("went forward:", err)
		}
	})
	t.Run("with the database from before", func(t *testing.T) {
		c := setup(t, true)
		i, _ := c.installer("1.1.0", "")
		if err := i.GoBack(t.Context(), ""); err == nil || c.runs != "1.1.0" {
			t.Fatal("nobody said yes:", err)
		}
		i, _ = c.installer("1.1.0", "\n")
		if err := i.GoBack(t.Context(), ""); err == nil || c.runs != "1.1.0" {
			t.Fatal("nobody said yes:", err)
		}
		i, out := c.installer("1.1.0", "yes\n")
		if err := i.GoBack(t.Context(), ""); err != nil || c.runs != "1.0.0" || c.read(c.db(c.options())) != "1.0.0" {
			t.Fatal(out, err)
		}
		if s := out.String(); !strings.Contains(s, "records that arrived (1000)") || !strings.Contains(s, "took part in (2)") {
			t.Error(out)
		}
		if n := slices.Index(c.log, "1.1.0 backup"); n < 0 || n > slices.Index(c.log, "stop") {
			t.Error("no copy of what is given up:", c.log)
		}
	})
	t.Run("with the last copy of the right version", func(t *testing.T) {
		c := setup(t, true)
		for _, want := range []string{"restored 0201-before-update", "restored 0203-before-update"} {
			c.log = nil
			writeBackup(t, filepath.Join(c.service.Backups, "obhijatra-2027-01-06-0900-before-update.zip"), "0.9.0", 9e9)
			i, out := c.installer("1.1.0", "yes\n")
			if err := i.GoBack(t.Context(), ""); err != nil || !slices.Contains(c.log, want) {
				t.Fatal(out, err, want, c.log)
			}
			if _, err := c.install("1.1.0", nil); err != nil {
				t.Fatal(err)
			}
		}
	})
	t.Run("without that copy", func(t *testing.T) {
		for types, want := range map[string]string{"yes\n": "1.1.0", "yes\nyes\n": "1.0.0"} {
			c := setup(t, true)
			c.wrong = func(int, bool) error {
				if c.log[len(c.log)-1] == "1.1.0 backup" {
					return errors.New("the disk is full")
				}
				return nil
			}
			i, out := c.installer("1.1.0", types)
			if err := i.GoBack(t.Context(), ""); (err == nil) != (want == "1.0.0") || c.runs != want || !strings.Contains(out.String(), "the disk is full") {
				t.Error(want, c.runs, out, err)
			}
		}
	})
	t.Run("PostgreSQL", func(t *testing.T) {
		c := newComputer(t)
		c.changes["1.1.0"] = true
		for _, v := range []string{"1.0.0", "1.1.0"} {
			if _, err := c.install(v, Options{optDatabase: "postgres://x/first"}); err != nil {
				t.Fatal(err)
			}
		}
		i, _ := c.installer("1.1.0", "yes\n")
		if err := i.GoBack(t.Context(), ""); err == nil || !strings.Contains(err.Error(), "go-back --database") || c.runs != "1.1.0" {
			t.Fatal(err, c.runs)
		}
		// One that is not empty is refused, and everything is as it was.
		if err := i.GoBack(t.Context(), "postgres://x/first"); err == nil || !strings.Contains(err.Error(), "not empty") || c.runs != "1.1.0" {
			t.Fatal(err, c.runs)
		}
		i, out := c.installer("1.1.0", "yes\n")
		if err := i.GoBack(t.Context(), "postgres://x/second"); err != nil || c.runs != "1.0.0" || c.options()[optDatabase] != "postgres://x/second" {
			t.Error(out, err, c.runs, c.options())
		}
		if c.read(c.path("postgres first")) != "1.1.0" {
			t.Error("the first database was changed")
		}
	})
	t.Run("another database for nothing", func(t *testing.T) {
		c := setup(t, true)
		i, _ := c.installer("1.1.0", "yes\n")
		if err := i.GoBack(t.Context(), "postgres://x/y"); err == nil || c.runs != "1.1.0" {
			t.Error(err, c.runs)
		}
	})
	t.Run("the version before does not start", func(t *testing.T) {
		c := setup(t, true)
		c.broken["1.0.0"] = true
		i, _ := c.installer("1.1.0", "yes\n")
		if err := i.GoBack(t.Context(), ""); err == nil || c.runs != "1.1.0" {
			t.Error(err, c.runs)
		}
	})
	t.Run("without a backup from before", func(t *testing.T) {
		c := setup(t, true)
		if err := os.RemoveAll(c.service.Backups); err != nil {
			t.Fatal(err)
		}
		i, _ := c.installer("1.1.0", "yes\n")
		if err := i.GoBack(t.Context(), ""); err == nil || !strings.Contains(err.Error(), "no way back") || c.runs != "1.1.0" {
			t.Error(err, c.runs)
		}
	})
}

func TestUninstall(t *testing.T) {
	c := newComputer(t)
	if _, err := c.install("1.0.0", Options{"OBHIJATRA_URL": "https://a.example"}); err != nil {
		t.Fatal(err)
	}
	i, out := c.installer("1.0.0", "")
	if err := i.Uninstall(t.Context()); err != nil || c.service != nil {
		t.Fatal(err)
	}
	if c.read(c.db(c.options())) != "1.0.0" || !strings.Contains(out.String(), c.path("keys")) {
		t.Error(out)
	}
	if err := i.Uninstall(t.Context()); err == nil {
		t.Error("twice")
	}
	// Whoever installs it again finds everything as it was.
	if _, err := c.install("1.0.0", nil); err != nil || c.options()["OBHIJATRA_URL"] != "https://a.example" {
		t.Error(err, c.options())
	}
}

// writeBackup makes a file with only the part of a backup that anybody can read.
func writeBackup(t *testing.T, name, version string, at int64) {
	t.Helper()
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	w, err := z.CreateHeader(&zip.FileHeader{Name: "backup.json", Method: zip.Store})
	if err == nil {
		err = json.NewEncoder(w).Encode(backup.Info{Format: backup.Format, Version: version, MadeAt: at})
	}
	if err := errors.Join(err, z.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
}

func versionIn(t *testing.T, name string) string {
	t.Helper()
	b, err := backup.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	return b.Info.Version
}

// shelf is a place with a release on it.
func shelf(t *testing.T, version string, program []byte, change func(*Release)) string {
	t.Helper()
	sum := sha256.Sum256(program)
	r := Release{Version: version, Files: map[string]File{"test-1": {Name: "obhijatra-" + version, Bytes: int64(len(program)), SHA256: hex.EncodeToString(sum[:])}}}
	if change != nil {
		change(&r)
	}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.Path {
		case "/latest/release.json":
			_ = json.NewEncoder(w).Encode(r)
		case "/latest/obhijatra-1.6.6":
			http.Redirect(w, q, strings.Replace("http://"+q.Host+"/files/it", "localhost", "127.0.0.1", 1), http.StatusFound)
		case "/latest/obhijatra-" + version:
			http.Redirect(w, q, "/files/it", http.StatusFound) // as GitHub does
		case "/files/it":
			_, _ = w.Write(program)
		default:
			http.NotFound(w, q)
		}
	}))
	t.Cleanup(web.Close)
	return strings.Replace(web.URL, "127.0.0.1", "localhost", 1) + "/latest"
}

func TestUpdateFetchesTheNewestVersion(t *testing.T) {
	c := newComputer(t)
	i, _ := c.installer("1.0.0", "")
	if err := i.Update(t.Context(), "http://localhost:1/none", "test-1", "--yes"); err == nil || !strings.Contains(err.Error(), "no server is installed") {
		t.Fatal(err)
	}
	if _, err := c.install("1.0.0", nil); err != nil {
		t.Fatal(err)
	}
	var handed []string
	i, out := c.installer("1.0.0", "")
	i.Hand = func(_ context.Context, program string, args ...string) error {
		handed = append([]string{c.read(program)}, args...)
		return nil
	}
	left := func() {
		t.Helper()
		list, err := os.ReadDir(c.path("bin"))
		if err != nil || len(list) != 1 {
			t.Error("left there:", list, err)
		}
	}
	if err := i.Update(t.Context(), shelf(t, "1.0.0", []byte("1.0.0"), nil), "test-1", "--yes"); err != nil || handed != nil || !strings.Contains(out.String(), "there is no newer one") {
		t.Error(handed, err, out)
	}
	if err := i.Update(t.Context(), shelf(t, "1.1.0", []byte("1.1.0"), nil), "test-1", "--yes"); err != nil || !slices.Equal(handed, []string{"1.1.0", "install", "--yes"}) {
		t.Error(handed, err)
	}
	left()
	handed = nil
	for want, from := range map[string]string{
		"not the file that the release describes": shelf(t, "1.1.0", []byte("1.1.0"), func(r *Release) {
			f := r.Files["test-1"]
			f.SHA256 = strings.Repeat("0", 64)
			r.Files["test-1"] = f
		}),
		"is not the file that": shelf(t, "1.1.0", []byte("1.1.0 and more"), func(r *Release) {
			f := r.Files["test-1"]
			f.Bytes = 5
			r.Files["test-1"] = f
		}),
		"is not version 1.2.0":                 shelf(t, "1.2.0", []byte("1.1.0"), nil),
		"has no program for this kind of":      shelf(t, "1.1.0", []byte("1.1.0"), func(r *Release) { r.Files = map[string]File{"other-2": r.Files["test-1"]} }),
		"no program for this kind of computer": shelf(t, "1.1.0", []byte("1.1.0"), func(r *Release) { r.Files["test-1"] = File{Name: "../evil"} }),
		"names no version":                     shelf(t, "1.1.0", nil, func(r *Release) { r.Version = "latest\x1b[2J" }),
		"does not begin with https://":         "http://releases.example.org/latest",
		"leads to a place without encryption":  shelf(t, "1.6.6", []byte("1.6.6"), nil),
		"Without internet":                     "https://localhost:1/latest",
	} {
		if err := i.Update(t.Context(), from, "test-1", "--yes"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
		left()
	}
	if handed != nil {
		t.Error("went on with", handed)
	}
}
