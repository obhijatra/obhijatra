// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/backup"
	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/running"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// TestMain lets a test start this program as a program of its own.
func TestMain(m *testing.M) {
	if os.Getenv("OBHIJATRA_TEST_MAIN") == "1" {
		main()
		os.Exit(0)
	}
	if part := os.Getenv("TEST_PART"); part != "" {
		if err := parts[part](); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	_ = os.Setenv("OBHIJATRA_SETTINGS", "") // not those of a server on this computer
	os.Exit(m.Run())
}

// parts are what this program does when a test starts it with TEST_PART.
var parts = map[string]func() error{}

// types puts what a person types in the place of the keyboard.
func types(t *testing.T, text string) {
	t.Helper()
	old := stdin
	stdin = strings.NewReader(text)
	t.Cleanup(func() { stdin = old })
}

var codeLine = regexp.MustCompile(`(?m)^    ([0-9A-Z]{4}(?:-[0-9A-Z]{4}){5})$`)

// The installer may undo a restore of its own that broke off, but not one that a person began. The note says which it is.
func TestTheNoteSaysWhoPutsABackupBack(t *testing.T) {
	quiet(t)
	dir := t.TempDir()
	_ = open(t, dir).Close()
	if out, err := command(t.Context(), dir, "backup"); err != nil {
		t.Fatal(out, err)
	}
	made, err := filepath.Glob(filepath.Join(dir, "obhijatra-backups", "*.zip"))
	if err != nil || len(made) != 1 {
		t.Fatal(made, err)
	}
	for _, installer := range []bool{true, false} {
		t.Setenv(byInstaller, map[bool]string{true: "1"}[installer])
		ctx, stop := context.WithCancel(t.Context())
		// It breaks off when the data is in its place, and only the last step is missing.
		err := run(ctx, when{"Put back", stop}, []string{"restore", "--replace", "--data", filepath.Join(dir, "data"), "--keys", filepath.Join(dir, "keys.json"), "--database", "", made[0]})
		stop()
		var note struct {
			ByInstaller bool   `json:"by_installer"`
			Version     string `json:"version"`
		}
		step, err2 := (site.Config{Data: filepath.Join(dir, "data")}).Restore(&note)
		if err == nil || err2 != nil || step != site.RestoreAfter || note.ByInstaller != installer || note.Version != site.Version {
			t.Errorf("by the installer: %v; %v %v %q %+v", installer, err, err2, step, note)
		}
	}
}

// when does something as soon as a text is written.
type when struct {
	says string
	do   func()
}

func (w when) Write(b []byte) (int, error) {
	if strings.Contains(string(b), w.says) {
		w.do()
	}
	return len(b), nil
}

func TestBackupAndRestore(t *testing.T) {
	quiet(t)
	dir := t.TempDir()
	if out, err := command(t.Context(), dir, "backup"); err == nil || !strings.Contains(err.Error(), "no Obhijatra data") {
		t.Fatal(out, err)
	}
	s := open(t, dir)
	testkit.Settings(t, s, func(n *site.Settings) { n.Name = "Meghna Trust" })
	testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
	testkit.Project(t, s, "Water")
	_ = s.Close()

	out, err := command(t.Context(), dir, "backup")
	if err != nil || !strings.Contains(out, "1 person, 1 project, 0 records, 0 files (0 bytes)") || !strings.Contains(out, "--new-code") {
		t.Fatal(out, err)
	}
	out, err = command(t.Context(), dir, "backup", "--new-code")
	code := codeLine.FindStringSubmatch(out)
	if err != nil || code == nil || strings.Contains(out, "Nobody has chosen") {
		t.Fatal(out, err)
	}
	made, err := filepath.Glob(filepath.Join(dir, "obhijatra-backups", "*.zip"))
	if err != nil || len(made) != 2 {
		t.Fatal(made, err)
	}
	file := made[0]                                                                  // …-2.zip comes before ….zip
	if !strings.HasSuffix(file, "-2.zip") && !strings.HasSuffix(made[1], "-2.zip") { // the minute changed between them
		file = made[1]
	}

	// On another computer, with two wrong codes before the right one.
	away := t.TempDir()
	types(t, "nothing\n"+strings.Repeat("ABCD-", 6)+"\n"+strings.ToLower(code[1])+"\n")
	out, err = command(t.Context(), away, "restore", "--try", file)
	if err != nil || strings.Count(out, "does not open this backup") != 2 || !strings.Contains(out, "is complete") || !strings.Contains(out, "Meghna Trust: 1 person, 1 project") {
		t.Fatal(out, err)
	}
	if left, err := os.ReadDir(away); err != nil || len(left) != 0 {
		t.Error("a test left something:", left, err)
	}
	// Beside the server its key file opens everything, so this says when nobody has typed the code. The name alone is
	// enough there.
	if out, err := command(t.Context(), dir, "restore", "--try", filepath.Base(file)); err != nil || !strings.Contains(out, "add --with-code") {
		t.Error(out, err)
	}
	types(t, code[1])
	if out, err := command(t.Context(), dir, "restore", "--try", "--with-code", file); err != nil || strings.Contains(out, "--with-code") || strings.Contains(out, "key file") {
		t.Error(out, err)
	}
	types(t, "wrong\nwrong\nwrong\n"+code[1]+"\n")
	if out, err := command(t.Context(), away, "restore", file); err == nil {
		t.Error("more than three codes:", out)
	}
	types(t, "")
	if out, err := command(t.Context(), away, "restore", file); err == nil || strings.Count(out, "Type the") != 1 {
		t.Error("nobody types:", out, err)
	}
	types(t, code[1]) // no line end, as from another program
	out, err = command(t.Context(), away, "restore", file)
	if err != nil || !strings.Contains(out, "Put back Meghna Trust: 1 person, 1 project") || !strings.Contains(out, "was put back too") || !strings.Contains(out, ", the same as this one") || !strings.Contains(out, "--tls-cert") || !strings.Contains(out, "is ready for use again") {
		t.Fatal(out, err)
	}
	s = open(t, away)
	if n := len(testkit.Rows(t, s.DB)["projects"]); n != 1 || s.Settings().Name != "Meghna Trust" {
		t.Error(n, s.Settings().Name)
	}
	// It is a server like any other now: a second run finds its data and needs no code.
	if out, err := command(t.Context(), away, "restore", file); err == nil || !strings.Contains(err.Error(), "--replace") || !strings.Contains(err.Error(), filepath.Join(away, "data")) || !strings.Contains(out, "opens with the key file") {
		t.Error(out, err)
	}
	l, err := s.Config.Lock()
	if err != nil {
		t.Fatal(err)
	}
	if out, err := command(t.Context(), away, "restore", "--replace", file); err == nil || !strings.Contains(err.Error(), "stop it first") {
		t.Error("put back under a running server:", out, err)
	}
	_, _ = l.Close(), s.Close()
	if out, err := command(t.Context(), away, "restore", "--replace", file); err != nil || !strings.Contains(out, "What was there before is in "+filepath.Join(away, "data", "before-restore-")) {
		t.Error(out, err)
	}

	for _, args := range [][]string{{}, {file, file}, {filepath.Join(dir, "keys.json")}, {filepath.Join(dir, "missing.zip")}} {
		if out, err := command(t.Context(), away, "restore", args...); err == nil {
			t.Errorf("%q: %s", args, out)
		}
	}
	for _, args := range [][]string{{"x"}, {"--new-code", "--lock-to", "x"}, {"--lock-to", "x"}} {
		if out, err := command(t.Context(), dir, "backup", args...); err == nil {
			t.Errorf("%q: %s", args, out)
		}
	}
}

func TestBackupForAnOwnKey(t *testing.T) {
	quiet(t)
	dir, away := t.TempDir(), t.TempDir()
	open(t, dir).Close()
	own, err := crypto.NewSealer()
	if err != nil {
		t.Fatal(err)
	}
	out, err := command(t.Context(), dir, "backup", "--lock-to", own.Recipient())
	if err != nil || !strings.Contains(out, crypto.Fingerprint(own.Recipient())) || codeLine.MatchString(out) {
		t.Fatal(out, err)
	}
	made, err := filepath.Glob(filepath.Join(dir, "obhijatra-backups", "*.zip"))
	if err != nil || len(made) != 1 {
		t.Fatal(made, err)
	}
	if _, err := command(t.Context(), away, "restore", made[0]); err == nil || !strings.Contains(err.Error(), crypto.Fingerprint(own.Recipient())) || !strings.Contains(err.Error(), "--secret-key") {
		t.Error(err)
	}
	key := filepath.Join(away, "key.txt")
	if err := os.WriteFile(key, []byte("# made up\n"+own.Secret()+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := command(t.Context(), away, "restore", "--secret-key", key, made[0]); err != nil {
		t.Fatal(out, err)
	}
	if out, err := command(t.Context(), away, "restore", "--secret-key", made[0], made[0]); err == nil || !strings.Contains(err.Error(), "no secret key") {
		t.Error(out, err)
	}
}

// The last step is missing, or the whole restore is wrong after all.
func TestRestoreThatDidNotEnd(t *testing.T) {
	quiet(t)
	dir := t.TempDir()
	s := open(t, dir)
	testkit.Person(t, s, "Rina Das", authz.RoleOwner, "")
	_ = s.Close()
	if out, err := command(t.Context(), dir, "backup"); err != nil {
		t.Fatal(out, err)
	}
	made, err := filepath.Glob(filepath.Join(dir, "obhijatra-backups", "*.zip"))
	if err != nil || len(made) != 1 {
		t.Fatal(made, err)
	}
	s = open(t, dir)
	testkit.Project(t, s, "Made after the backup")
	c := s.Config
	_ = s.Close()
	projects := func(want int) {
		t.Helper()
		s := open(t, dir)
		defer s.Close()
		if n := len(testkit.Rows(t, s.DB)["projects"]); n != want {
			t.Errorf("%d projects, want %d", n, want)
		}
	}
	half := func() {
		t.Helper()
		b, err := backup.Open(made[0])
		if err != nil {
			t.Fatal(err)
		}
		defer b.Close()
		keys, err := crypto.LoadKeys(c.KeyFile)
		if err == nil {
			err = b.UnlockWithKeyFile(keys)
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := b.Restore(t.Context(), c, true); err != nil {
			t.Fatal(err)
		}
		if out, err := command(t.Context(), dir, "backup"); err == nil || !strings.Contains(err.Error(), "obhijatra after-restore") {
			t.Fatal(out, err)
		}
	}
	if out, err := command(t.Context(), dir, "restore", "--undo"); err == nil || !strings.Contains(err.Error(), "nothing to undo") {
		t.Fatal(out, err)
	}
	half()
	if out, err := command(t.Context(), dir, "restore", "--undo"); err != nil || !strings.Contains(out, "is in its place again") {
		t.Fatal(out, err)
	}
	projects(1)
	half()
	if out, err := command(t.Context(), dir, "after-restore"); err != nil || !strings.Contains(out, "is ready for use again") {
		t.Fatal(out, err)
	}
	projects(0)
	if out, err := command(t.Context(), dir, "restore", "--undo"); err == nil {
		t.Fatal("undone after it had ended:", out)
	}
	if out, err := command(t.Context(), dir, "restore", "--undo", made[0]); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatal(out, err)
	}
}

// Two servers on one folder would each think that the other's files are left-overs.
func TestTwoServersWithTheSameData(t *testing.T) {
	log := quiet(t)
	dir := t.TempDir()
	if err := startOnce(t, log, dir, "-listen", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	c := site.Config{Data: filepath.Join(dir, "data")}
	l, err := c.Lock()
	if err != nil {
		t.Fatal("not free after the server has stopped:", err)
	}
	if err := startOnce(t, log, dir, "-listen", "127.0.0.1:0"); err == nil || !strings.Contains(err.Error(), "a server is running with this data") {
		t.Error(err)
	}
	// Commands that only look or make a small change work beside a server.
	if out, err := command(t.Context(), dir, "setup-code"); err != nil {
		t.Error(out, err)
	}
	if out, err := command(t.Context(), dir, "backup"); err != nil {
		t.Error(out, err)
	}
	_ = l.Close()
}

// Whoever stops a server that is still starting must not read later that it failed. The next start would take that for
// its own.
func TestStoppedWhileStarting(t *testing.T) {
	log := quiet(t)
	dir := t.TempDir()
	if err := startOnce(t, log, dir, "-listen", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if out, err := command(ctx, dir, "serve", "--listen", "127.0.0.1:0"); err != nil {
		t.Error(out, err)
	}
	if s, _, err := running.Read(filepath.Join(dir, "data")); err != nil || s.State != "" {
		t.Errorf("%+v %v", s, err)
	}
}

// The server that somebody updates copies its database before it changes it.
func TestServeMakesABackupBeforeAnUpdate(t *testing.T) {
	log := quiet(t)
	dir := t.TempDir()
	was := site.Version
	defer func() { site.Version = was }()
	start := func(args ...string) error {
		return startOnce(t, log, dir, append([]string{"-listen", "127.0.0.1:0"}, args...)...)
	}
	made := func() int {
		list, err := filepath.Glob(filepath.Join(dir, "obhijatra-backups", "*-before-update*.zip"))
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	if err := start(); err != nil || made() != 0 {
		t.Fatal(made(), err)
	}
	site.Version = "9.0"
	if err := start(); err != nil || made() != 1 || !strings.Contains(log.String(), "the database was copied first") {
		t.Fatal(made(), err, log)
	}
	if err := start(); err != nil || made() != 1 {
		t.Fatal(made(), err)
	}
	site.Version = "9.1"
	if err := start("-update-without-backup"); err != nil || made() != 1 {
		t.Fatal(made(), err)
	}
}
