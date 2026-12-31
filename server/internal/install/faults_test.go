// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package install

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/service"
)

// scenes are what people do with an installed server. Each begins with version 1.0.0, which has data.
var scenes = map[string]struct {
	before, broken bool // 1.1.0 is there already; it does not start
	changes        bool // it changes the tables
	postgres       bool
	do             func(c *computer) (string, error)
}{
	"other options":                  {do: other},
	"an update":                      {do: upgrade},
	"an update that changes tables":  {do: upgrade, changes: true},
	"an update that fails":           {do: upgrade, broken: true},
	"one that fails after changing":  {do: upgrade, broken: true, changes: true},
	"going back":                     {do: goBack, before: true},
	"going back to the older tables": {do: goBack, before: true, changes: true},
	"PostgreSQL: an update":          {do: upgradeAndBack, changes: true, postgres: true},
	"PostgreSQL: going back":         {do: goBackWithPostgres, before: true, changes: true, postgres: true},
	"PostgreSQL: one that fails":     {do: upgradeAndBack, broken: true, changes: true, postgres: true},
	"PostgreSQL: the same tables":    {do: goBack, before: true, postgres: true},
	"copies on a stick":              {do: upgradeWithStick, broken: true, changes: true},
	"PostgreSQL: copies on a stick":  {do: upgradeWithStick, broken: true, changes: true, postgres: true},
}

func other(c *computer) (string, error) {
	return c.install("1.0.0", Options{"OBHIJATRA_URL": "https://b.example"})
}

func upgrade(c *computer) (string, error) {
	return c.install("1.1.0", Options{"OBHIJATRA_URL": "https://b.example"})
}

// upgradeWithStick puts the copy before the update into another folder.
func upgradeWithStick(c *computer) (string, error) {
	return putRight(c, func(c *computer) (string, error) {
		return c.install("1.1.0", Options{"OBHIJATRA_URL": "https://b.example", optBackups: c.path("stick")})
	})
}

func goBack(c *computer) (string, error) {
	i, out := c.installer("1.1.0", "yes\nyes\n")
	err := i.GoBack(c.t.Context(), "")
	return out.String(), err
}

// goBackWithPostgres names a new database, and another one if that was used by a try that broke off.
func goBackWithPostgres(c *computer) (said string, err error) {
	for _, database := range []string{"postgres://x/second", "postgres://x/third"} {
		i, out := c.installer("1.1.0", "yes\nyes\n")
		err = i.GoBack(c.t.Context(), database)
		if said += out.String(); err == nil || !strings.Contains(err.Error(), "is not empty") {
			break
		}
	}
	return said, err
}

func upgradeAndBack(c *computer) (string, error) { return putRight(c, upgrade) }

// putRight does what the message of an update that failed says.
func putRight(c *computer, update func(*computer) (string, error)) (string, error) {
	said, err := update(c)
	var back func(*computer) (string, error)
	last := err
	for tries := 0; last != nil && tries < 6; tries++ {
		switch says := last.Error(); {
		case strings.Contains(says, "go-back --database"):
			back = goBackWithPostgres
		case strings.Contains(says, "obhijatra go-back"):
			back = goBack
		case back == nil:
			return said, err
		} // otherwise the same once more
		var more string
		more, last = back(c)
		said += more
		err = errors.Join(err, last)
	}
	return said, err
}

// sound says what is wrong with a server that should run.
func (c *computer) sound() string {
	program, o := c.read(c.Places().Program), c.options()
	switch {
	case c.runs == "":
		return "no server runs"
	case c.runs != program:
		return fmt.Sprintf("%s runs, and %s is installed", c.runs, program)
	case c.read(c.db(o)) > c.runs:
		return fmt.Sprintf("%s runs with the data of %s", c.runs, c.read(c.db(o)))
	}
	return ""
}

var errWrong = errors.New("something is wrong with this computer")

type powerCut struct{}

// TestEveryStepGoesWrong breaks every single step of installing, updating and going back: just before it was done, and
// when it was done but somebody was told that it was not. A server has to run afterwards, with data that it can use,
// and nobody may be told that all is well if they do not have what they wanted.
func TestEveryStepGoesWrong(t *testing.T) {
	everyStep(t, func(t *testing.T, c *computer, do func(*computer) (string, error), wanted string) {
		out, err := do(c)
		if why := c.sound(); why != "" {
			t.Errorf("%s: %s\n%s\n%v\n%s", why, strings.Join(c.log, ", "), out, err, c.log[c.steps-1])
		}
		if err == nil && c.runs+c.options()["OBHIJATRA_URL"] != wanted {
			t.Errorf("all is well, it says, but %s runs with %s: %s", c.runs, c.options(), strings.Join(c.log, ", "))
		}
	}, errWrong)
}

// TestThePowerGoes cuts the power at every single step. When it is back, the system starts what is installed. If that
// does not work, doing the same again has to help.
func TestThePowerGoes(t *testing.T) {
	everyStep(t, func(t *testing.T, c *computer, do func(*computer) (string, error), wanted string) {
		func() {
			defer func() {
				if r := recover(); r != nil && r != any(powerCut{}) {
					panic(r)
				}
			}()
			_, _ = do(c)
		}()
		c.wrong = nil
		cut := strings.Join(c.log, ", ")
		if c.runs = ""; c.read(c.Places().Program) != "" {
			c.serve()
		}
		runs, why := c.runs, c.sound()
		if why == "" && c.runs+c.options()["OBHIJATRA_URL"] == wanted {
			return
		}
		out, err := do(c)
		if c.runs == "" && err != nil && strings.Contains(err.Error(), service.Sudo+"obhijatra go-back") {
			// The options that somebody chose for the newer version stay, because nobody knows whose fault it was.
			if _, err := goBack(c); err != nil || c.sound() != "" || c.runs != "1.0.0" {
				t.Errorf("cut after %s: what it says does not help: %v, %q runs", cut, err, c.runs)
			}
			return
		}
		if again := c.sound(); again != "" || err == nil && c.runs+c.options()["OBHIJATRA_URL"] != wanted {
			t.Errorf("cut after %s\nthen %q runs (%s)\nand after doing it again: %q %s\n%s\n%v", cut, runs, why, c.runs, again, out, err)
		}
	}, nil)
}

func everyStep(t *testing.T, try func(t *testing.T, c *computer, do func(*computer) (string, error), wanted string), goes error) {
	for name, s := range scenes {
		start := func(t *testing.T) *computer {
			c := newComputer(t)
			c.changes["1.1.0"] = s.changes
			o := Options{"OBHIJATRA_URL": "https://a.example"}
			if s.postgres {
				o[optDatabase] = "postgres://x/first"
			}
			if _, err := c.install("1.0.0", o); err != nil {
				t.Fatal(err)
			}
			if s.before {
				if _, err := c.install("1.1.0", nil); err != nil {
					t.Fatal(err)
				}
			}
			c.broken["1.1.0"] = s.broken
			c.log, c.steps, c.setUp = nil, 0, true
			return c
		}
		c := start(t)
		if _, err := s.do(c); (err != nil) != s.broken {
			t.Fatal(name, err)
		}
		wanted, steps := c.runs+c.options()["OBHIJATRA_URL"], c.steps
		if steps < 5 {
			t.Error(name, "has only", steps)
		}
		for n := 1; n <= steps; n++ {
			for _, after := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%d %s %v", name, n, strings.ReplaceAll(c.log[min(n, len(c.log))-1], "/", " "), after), func(t *testing.T) {
					c := start(t)
					c.wrong = func(at int, done bool) error {
						if at != n || done != after {
							return nil
						}
						if goes == nil {
							panic(powerCut{})
						}
						return goes
					}
					try(t, c, s.do, wanted)
				})
			}
		}
	}
}
