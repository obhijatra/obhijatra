// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package service

import (
	"errors"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The server sees nothing in people's own folders, unless it has to.
func TestPeoplesOwnFolders(t *testing.T) {
	usual := System{}.Places()
	for want, p := range map[string]Plan{
		"ProtectHome=yes": {Places: usual, Reads: []string{"/etc/obhijatra-certificate/server.crt"}},
		"ProtectHome=no":  {Places: usual, Reads: []string{"/home/anna/server.crt"}},
	} {
		if text := unitText(p, "obhijatra"); !strings.Contains(text, "\n"+want+"\n") {
			t.Error(want, text)
		}
	}
	for _, change := range []func(*Places){
		func(p *Places) { p.Data = "/home/anna/data" }, func(p *Places) { p.Keys = "/root/keys.json" },
		func(p *Places) { p.Backups = "/run/user/1000/backups" }, func(p *Places) { p.Log = "/home/anna/log" },
	} {
		p := usual
		change(&p)
		if !strings.Contains(unitText(Plan{Places: p}, "obhijatra"), "ProtectHome=no") {
			t.Errorf("the server cannot reach something of its own: %+v", p)
		}
	}
}

// The name of a link says nothing about where the file is.
func TestLinksIntoPeoplesOwnFolders(t *testing.T) {
	link := filepath.Join(t.TempDir(), "site.key")
	if err := os.Symlink("/root/site.key", link); err != nil {
		t.Fatal(err)
	}
	if text := unitText(Plan{Places: System{}.Places(), Reads: []string{link}}, "obhijatra"); !strings.Contains(text, "ProtectHome=no") {
		t.Error("the server cannot see the file")
	}
}

// A folder or file that the server's user cannot use is found before the server is stopped for it, and what the
// message says helps.
func TestFoldersOfTheServer(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("only an administrator can give folders to somebody else; tools/ci/try_install.py does it on GitHub")
	}
	o := &owner{name: "nobody", uid: 65534, gid: 65534}
	top := t.TempDir()
	for d := top; d != filepath.Dir(d) && strings.HasPrefix(d, os.TempDir()+"/"); d = filepath.Dir(d) {
		if err := os.Chmod(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	deep := filepath.Join(top, "new", "too", "backups")
	if err := folders(o, deep); err != nil || !o.may("-w", deep) {
		t.Fatal("a folder in new folders:", err)
	}
	if st, err := os.Stat(filepath.Dir(deep)); err != nil || st.Mode().Perm() != 0o711 {
		t.Error("others can look around on the way:", st.Mode(), err)
	}

	closed := filepath.Join(top, "closed")
	if err := os.MkdirAll(filepath.Join(closed, "backups"), 0o700); err != nil {
		t.Fatal(err)
	}
	says := func(err error, want string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q: %v", want, err)
		}
	}
	says(folders(o, filepath.Join(closed, "backups")), "sudo chmod o+x \""+closed+"\"")
	if err := os.Chmod(closed, 0o711); err != nil {
		t.Fatal(err)
	}
	if err := folders(o, filepath.Join(closed, "backups")); err != nil {
		t.Error("what it said does not help:", err)
	}

	stick := filepath.Join(top, "stick") // just formatted for Linux
	if err := os.MkdirAll(filepath.Join(stick, "lost+found"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := folders(o, stick); err != nil || !o.may("-w", stick) || o.may("-r", filepath.Join(stick, "lost+found")) {
		t.Error("a new memory stick:", err)
	}

	used := filepath.Join(top, "used")
	if err := os.MkdirAll(filepath.Join(used, "something"), 0o755); err != nil {
		t.Fatal(err)
	}
	says(folders(o, used), "sudo chown -R nobody")
	if o.may("-w", used) {
		t.Error("it took a folder that somebody else uses")
	}

	key := filepath.Join(top, "server.key")
	says(o.readable([]string{key}), "there is no file")
	if err := os.WriteFile(key, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	says(o.readable([]string{key}), "sudo chgrp 65534")
	if err := os.Chown(key, 0, 65534); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(key, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := o.readable([]string{key}); err != nil {
		t.Error("what it said does not help:", err)
	}
	if err := os.Chmod(closed, 0o700); err != nil {
		t.Fatal(err)
	}
	hidden := filepath.Join(closed, "server.crt")
	if err := os.WriteFile(hidden, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	says(o.readable([]string{hidden}), "is closed to others")
}

// Programs that fetch certificates put links in one closed folder that lead to files in another. Whoever does what
// each message says, word for word, gets there.
func TestCertificatesBehindLinks(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("only an administrator can close a folder to the server's user")
	}
	o := &owner{name: "nobody", uid: 65534, gid: 65534}
	top := t.TempDir()
	for d := top; strings.HasPrefix(d, os.TempDir()+"/"); d = filepath.Dir(d) {
		if err := os.Chmod(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	at := func(name string) string { return filepath.Join(top, name) }
	var errs error
	for _, dir := range []string{"archive/example.org", "live/example.org", "ssl/private", "keys", "elsewhere"} {
		errs = errors.Join(errs, os.MkdirAll(at(dir), 0o755))
	}
	// A link of one's own leads to that of the program, which leads to the file. Folders can be links too.
	errs = errors.Join(errs, os.WriteFile(at("archive/example.org/privkey1.pem"), nil, 0o600),
		os.Symlink("../../archive/example.org/privkey1.pem", at("live/example.org/privkey.pem")),
		os.Symlink(at("live"), at("keys/live")),
		os.Symlink("../../keys/live/example.org/privkey.pem", at("ssl/private/site.key")),
		os.Symlink("private", at("ssl/mine")))
	for _, dir := range []string{"archive", "live", "keys", "ssl/private"} {
		errs = errors.Join(errs, os.Chmod(at(dir), 0o700)) //nolint:gosec // it is a folder
	}
	if errs != nil {
		t.Fatal(errs)
	}
	link := at("ssl/mine/site.key")
	tries := 0
	for err := o.readable([]string{link}); err != nil; err = o.readable([]string{link}) {
		_, command, _ := strings.Cut(err.Error(), "with: ")
		if tries++; tries > 5 {
			t.Fatal("it goes round in a circle:", err)
		}
		if out, err := exec.Command("sh", "-c", strings.ReplaceAll(command, "sudo ", "")).CombinedOutput(); err != nil {
			t.Fatal(command, string(out), err)
		}
	}
	if tries != 5 {
		t.Error(tries, "messages")
	}
	if err := os.Symlink("round", at("round")); err != nil {
		t.Fatal(err)
	}
	if places, err := way(at("round")); err == nil {
		t.Error("a link to itself leads to", places)
	}
}

// The system starts the server with all groups of its user, so a file that one of them may read is no problem.
func TestGroupsOfTheServersUser(t *testing.T) {
	table, err := os.ReadFile("/etc/group")
	if err != nil {
		t.Skip(err)
	}
	for line := range strings.Lines(string(table)) {
		f := strings.Split(strings.TrimSpace(line), ":")
		if len(f) < 4 || f[3] == "" {
			continue
		}
		o, err := lookup(user.Lookup(strings.Split(f[3], ",")[0]))
		if err != nil {
			continue
		}
		if gid, _ := strconv.ParseUint(f[2], 10, 32); !slices.Contains(o.groups, uint32(gid)) {
			t.Errorf("%s is in the group %s: %v", o.name, f[0], o.groups)
		}
	}
	if os.Geteuid() != 0 {
		t.Skip("only an administrator can see what somebody else may do")
	}
	name := filepath.Join(t.TempDir(), "server.key")
	if err := errors.Join(os.WriteFile(name, nil, 0o600), os.Chown(name, 0, 4711), os.Chmod(name, 0o640)); err != nil {
		t.Fatal(err)
	}
	for d := filepath.Dir(name); strings.HasPrefix(d, os.TempDir()+"/"); d = filepath.Dir(d) {
		if err := os.Chmod(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if o := (&owner{name: "nobody", uid: 65534, gid: 65534, groups: []uint32{4711}}); !o.may("-r", name) {
		t.Error("the group that may read it does not count")
	}
	if o := (&owner{name: "nobody", uid: 65534, gid: 65534}); o.may("-r", name) {
		t.Error("everybody can read it")
	}
}
