// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/install"
	"github.com/obhijatra/obhijatra/server/internal/running"
	"github.com/obhijatra/obhijatra/server/internal/service"
	"github.com/obhijatra/obhijatra/server/internal/settings"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// What somebody tells "install" once is what "serve" hears each time that the computer starts.
func TestWhatIsToldOnceIsKept(t *testing.T) {
	folder := t.TempDir()
	for _, line := range []string{
		"--office 192.168.1.10,survey.lan --office-page :8080 --listen :8443",
		"--office 192.168.1.10 --office-page off",
		"--behind-proxy --proxy-address 10.0.0.0/8,192.0.2.7 --listen 0.0.0.0:8080 --url https://survey.example.org",
		"--domain survey.example.org --max-connections 200 --live-people 150 --keep-free 700",
		"--tls-cert /etc/a.crt --tls-key /etc/a.key --listen :443 --log " + filepath.Join(folder, "log"),
		"--insecure-http --listen :8080 --update-without-backup --database postgres://ob@db/survey --database-connections 9",
	} {
		typed, c, told := serveFlags("install")
		if err := typed.Parse(append(strings.Fields(line), "--data", folder, "--keys", filepath.Join(folder, "k.json"), "--backups", folder)); err != nil {
			t.Fatal(line, err)
		}
		options, err := given(typed)
		if err != nil {
			t.Fatal(line, err)
		}
		text, err := settings.Text(options)
		if err != nil {
			t.Fatal(line, err)
		}
		file := filepath.Join(folder, "settings.env")
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		func() {
			was := kept
			defer func() { kept = was }()
			if kept, err = settings.Read(file); err != nil {
				t.Fatal(line, err)
			}
			_, c2, heard := serveFlags("serve")
			for _, err := range []error{told.check(c), heard.check(c2)} {
				if err != nil {
					t.Fatal(line, err)
				}
			}
			c.BeforeUpdate, c2.BeforeUpdate = nil, nil
			if !reflect.DeepEqual(told, heard) || !reflect.DeepEqual(c, c2) {
				t.Errorf("%s\nwas told: %+v %+v\nhears:    %+v %+v", line, told, c, heard, c2)
			}
		}()
	}
	// Without a value an option goes back to what it is without anybody saying anything.
	f, _, o := serveFlags("install")
	if err := f.Parse([]string{"--office=", "--proxy-address="}); err != nil || o.office != nil || o.proxies != nil {
		t.Error(err, o)
	}
	var names []string
	f.VisitAll(func(x *flag.Flag) {
		if reflect.TypeOf(x.Value).String() == "flag.funcValue" {
			names = append(names, x.Name)
		}
	})
	if names != nil {
		t.Errorf("nobody can ask these options for their value, so install would lose it: %s", names)
	}
}

// Every option can be taken back in the same way, also a switch and a number.
func TestTakingOptionsBack(t *testing.T) {
	f, _, _ := serveFlags("install")
	f.Bool("yes", false, "")
	args, back := withoutValue(f, []string{"--behind-proxy=", "-keep-free=", "--url=", "--domain=survey.example.org", "--yes"})
	if err := f.Parse(args); err != nil {
		t.Fatal(err)
	}
	o, err := given(f, back...)
	want := install.Options{"OBHIJATRA_BEHIND_PROXY": "", "OBHIJATRA_KEEP_FREE": "", "OBHIJATRA_URL": "", "OBHIJATRA_DOMAIN": "survey.example.org"}
	if err != nil || !reflect.DeepEqual(o, want) {
		t.Error(o, err)
	}
	for _, unknown := range []string{"--nothing=", "--yes="} {
		if _, back := withoutValue(f, []string{unknown}); back != nil {
			t.Error("took", unknown)
		}
	}
}

// An option after "start" would be lost without a word, and the server would run with other data than somebody thinks.
func TestStartAndStopStandAlone(t *testing.T) {
	for _, args := range [][]string{{"start", "--database", "postgres://x/new"}, {"stop", "now"}} {
		if err := run(t.Context(), io.Discard, args); err == nil || errors.Is(err, service.ErrAdmin) || strings.Contains(err.Error(), "no server is installed") {
			t.Error(args, err)
		}
	}
}

// What restore says at its end has to lead to the data that it has put back.
func TestGoingOnAfterARestore(t *testing.T) {
	dir := t.TempDir()
	at := site.Config{Data: filepath.Join(dir, "data"), KeyFile: filepath.Join(dir, "keys.json")}
	was := site.Version
	site.Version = "1.1.0"
	defer func() { site.Version = was }()
	self := filepath.Join(dir, "download")
	own := install.Command(self) + " install"
	for _, x := range []struct {
		was, now, says, version string
		fits                    bool
	}{
		{"", "", "\n  " + service.Sudo + "obhijatra start\n", "1.1.0", true},
		{"", "", "\n  " + service.Sudo + "obhijatra start\n", "1.0.5", true}, // with the same tables
		{"postgres://x/first", "postgres://x/first", "\n  " + service.Sudo + "obhijatra start\n", "1.1.0", true},
		{"", "postgres://u:secret@x/new", "\n  " + service.Sudo + "obhijatra install --database <", "1.1.0", true},
		{"postgres://x/first", "postgres://u:secret@x/new", "\n  " + service.Sudo + "obhijatra install --database <", "1.1.0", true},
		{"postgres://x/first", "", "\n  " + service.Sudo + "obhijatra install --database=\n", "1.1.0", true},
		// The installed one does not run, or has other tables.
		{"", "", "older version 1.1.0:\n\n  " + own + "\n", "1.2.0", true},
		{"", "postgres://u:secret@x/new", "older version 1.1.0:\n\n  " + own + " --database <", "1.2.0", true},
		{"", "", "starts it:\n\n  " + own + "\n", "1.0.0", false},
		{"", "", "put back:\n\n  " + own + "\n", "", false},
		{"postgres://x/first", "", "put back:\n\n  " + own + " --database=\n", "", false},
	} {
		kept := map[string]string{"OBHIJATRA_DATA": at.Data, "OBHIJATRA_KEYS": at.KeyFile, "OBHIJATRA_DATABASE": x.was}
		c := at
		c.DatabaseURL = x.now
		text := goOnWith(c, kept, self, x.version, x.fits)
		if !strings.Contains(text, x.says) || strings.Contains(text, "secret") {
			t.Errorf("from %q to %q: %s", x.was, x.now, text)
		}
		if !x.fits && strings.Contains(text, "obhijatra start") {
			t.Errorf("starts %q: %s", x.version, text)
		}
		c.Data = filepath.Join(dir, "elsewhere")
		if text := goOnWith(c, kept, self, x.version, x.fits); text != "" {
			t.Error("the installed server has nothing to do with it:", text)
		}
	}
}

// A server is only well if it answers and nothing needs anybody.
func TestStatus(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	answer := http.StatusOK
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(answer) }))
	defer web.Close()
	says := func(want string, args ...string) {
		t.Helper()
		out, err := command(t.Context(), dir, "status", args...)
		if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("want %q: %s %v", want, out, err)
		}
	}
	says("is not running")
	n := running.Begin(data, "1.0.0")
	says("is starting")
	n.Ready(running.State{Listens: web.URL})
	says("")
	n.Worries([]string{"the disk is full", "no backup"})
	says("something needs you:\n- the disk is full\n- no backup")
	says("", "--answering")
	n.Worries(nil)
	says("")
	answer = http.StatusServiceUnavailable
	says("does not answer: 503")
	says("does not answer: 503", "--answering")
	web.Close()
	says("does not answer", "--answering")
	n.End(errors.New("the port is taken"))
	says("It ended with this: the port is taken", "--answering")
}

// What the server finds wrong with itself is what status says.
func TestWorries(t *testing.T) {
	quiet(t)
	s, err := site.Open(t.Context(), site.Config{Data: filepath.Join(t.TempDir(), "data"), KeyFile: filepath.Join(t.TempDir(), "keys.json")})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if all := worries(t.Context(), s); all != nil {
		t.Error("a new server:", all)
	}
	s.Config.KeepFree = 1 << 62
	if all := worries(t.Context(), s); len(all) != 1 || !strings.Contains(all[0], "nearly full") {
		t.Error(all)
	}
}

// Another version of the program asks this one about the data.
func TestInspect(t *testing.T) {
	quiet(t)
	for name, database := range map[string]func(testing.TB) string{"SQLite": func(testing.TB) string { return "" }, "PostgreSQL": testkit.Postgres} {
		t.Run(name, func(t *testing.T) {
			dir, at := t.TempDir(), database(t)
			ask := func() (is site.Found) {
				t.Helper()
				out, err := command(t.Context(), dir, "inspect", "--database", at, "--since", "1")
				if err := errors.Join(err, json.Unmarshal([]byte(out), &is)); err != nil {
					t.Fatal(out, err)
				}
				return is
			}
			change := func(do func(*store.Tx) error) {
				t.Helper()
				s, err := site.Open(t.Context(), site.Config{Data: filepath.Join(dir, "data"), KeyFile: filepath.Join(dir, "keys.json"), DatabaseURL: at})
				if err != nil {
					t.Fatal(err)
				}
				if err := errors.Join(s.DB.Write(t.Context(), do), s.Close()); err != nil {
					t.Fatal(err)
				}
			}
			if name == "PostgreSQL" {
				// Whoever moves the data to another database has their keys already.
				keys, err := crypto.NewKeys()
				if err := errors.Join(err, keys.Save(filepath.Join(dir, "keys.json"))); err != nil {
					t.Fatal(err)
				}
			}
			if is := ask(); !is.Fits || !is.Empty {
				t.Errorf("a place that nobody has used: %+v", is)
			}
			if _, err := os.Stat(filepath.Join(dir, "data")); err == nil {
				t.Error("it made something")
			}
			change(func(*store.Tx) error { return nil })
			if is := ask(); !is.Fits || is.Empty || is.Records != 0 {
				t.Errorf("%+v", is)
			}
			project := id.New()
			change(func(tx *store.Tx) error {
				l := store.LiveSession{ID: id.New(), Project: project, State: "ended", Names: "off", Links: []byte("[]"), Blocked: []byte("[]"), CreatedAt: 1, EndedAt: 2, Joined: 30}
				return errors.Join(tx.CreateProject(store.Project{ID: project, Name: "Water", Colour: "teal", CreatedAt: 1}), tx.CreateLiveSession(l), tx.PutLiveSession(l))
			})
			if is := ask(); is.Records != 0 || is.Sessions != 1 {
				t.Errorf("somebody has taken part in a session: %+v", is)
			}
			change(func(tx *store.Tx) error {
				_, err := tx.Exec(`INSERT INTO schema_migrations (n, name) VALUES (9999, 'later')`)
				return err
			})
			if is := ask(); is.Fits || is.Empty {
				t.Errorf("tables of a newer version: %+v", is)
			}
		})
	}
}
