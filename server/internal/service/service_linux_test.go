// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package service

import (
	"os"
	"path/filepath"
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
