// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build unix

package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// An administrator types the commands, and what they write still belongs to the user that the server runs as.
func TestCommandsOfAnAdministrator(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("only an administrator can test this")
	}
	const user = 65534
	top, err := os.MkdirTemp("", "obhijatra-owner-") // t.TempDir lets nobody else in
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(top) })
	home := filepath.Join(top, "home")
	for _, dir := range []string{home, filepath.Join(home, "data")} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chown(dir, user, user); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(top, 0o755); err != nil { //nolint:gosec // the other user has to pass
		t.Fatal(err)
	}
	program, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	self := filepath.Join(top, "obhijatra")
	if err := os.WriteFile(self, program, 0o755); err != nil { //nolint:gosec // as above
		t.Fatal(err)
	}
	run := func(as uint32, args ...string) (string, error) {
		t.Helper()
		c := exec.CommandContext(t.Context(), self, append([]string{args[0], "-data", filepath.Join(home, "data"), "-keys", filepath.Join(home, "keys", "keys.json")}, args[1:]...)...) //nolint:gosec // this very program
		c.Env = append(os.Environ(), "OBHIJATRA_TEST_MAIN=1")
		c.Dir = "/"
		c.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: as, Gid: as}}
		out, err := c.CombinedOutput()
		return string(out), err
	}
	for _, args := range [][]string{{"setup-code"}, {"backup", "--new-code"}} {
		if out, err := run(0, args...); err != nil {
			t.Fatal(out, err)
		}
	}
	if out, err := run(user, "backup"); err != nil {
		t.Fatal(out, err)
	}
	// A backup that only the administrator can read, onto a folder that is not there yet.
	list, err := filepath.Glob(filepath.Join(home, "obhijatra-backups", "*.zip"))
	if err != nil || len(list) != 2 {
		t.Fatal(list, err)
	}
	b, err := os.ReadFile(list[0])
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(top, "private.zip")
	if err := os.WriteFile(file, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(home, "data")); err != nil {
		t.Fatal(err)
	}
	if out, err := run(0, "restore", file); err != nil || !strings.Contains(out, "is ready for use again") {
		t.Fatal(out, err)
	}
	if out, err := run(user, "backup"); err != nil {
		t.Fatal(out, err)
	}
	err = filepath.WalkDir(home, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		st, err := d.Info()
		if err == nil && st.Sys().(*syscall.Stat_t).Uid != user { //nolint:forcetypeassert // it is one
			t.Error("does not belong to the server:", p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
