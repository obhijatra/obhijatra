// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build unix

package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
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
	data, keys := filepath.Join(home, "data"), filepath.Join(home, "keys", "keys.json")
	code := ""
	rootHome := filepath.Join(top, "root") // where an administrator's own key file is
	run := func(as uint32, args ...string) (string, error) {
		t.Helper()
		options := []string{args[0], "-data", data}
		if keys != "" {
			options = append(options, "-keys", keys)
		}
		c := exec.CommandContext(t.Context(), self, append(options, args[1:]...)...) //nolint:gosec // this very program
		c.Env = append(os.Environ(), "OBHIJATRA_TEST_MAIN=1", "HOME="+rootHome, "XDG_CONFIG_HOME=")
		c.Dir, c.Stdin = "/", strings.NewReader(code+"\n")
		c.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: as, Gid: as}}
		out, err := c.CombinedOutput()
		return string(out), err
	}
	for _, args := range [][]string{{"setup-code"}, {"backup", "--new-code"}} {
		out, err := run(0, args...)
		if err != nil {
			t.Fatal(out, err)
		}
		if made := codeLine.FindStringSubmatch(out); made != nil {
			code = made[1]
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
	// Somebody has worked in there as administrator. What the message names puts it right.
	certificates := filepath.Join(data, "certificates")
	if err := errors.Join(os.MkdirAll(certificates, 0o700), os.WriteFile(filepath.Join(certificates, "mine"), nil, 0o600), os.Chown(certificates, 0, 0)); err != nil {
		t.Fatal(err)
	}
	out, err := run(0, "restore", "--replace", file)
	if err == nil || strings.Count(out, "\n  sudo ") != 2 {
		t.Fatal(out, err)
	}
	for line := range strings.Lines(out) {
		if command, ok := strings.CutPrefix(strings.TrimSpace(line), "sudo "); ok {
			if out, err := exec.CommandContext(t.Context(), "sh", "-c", command).CombinedOutput(); err != nil { //nolint:gosec // what was just printed
				t.Fatal(command, string(out), err)
			}
		}
	}
	if out, err := run(0, "restore", "--replace", file); err != nil {
		t.Fatal(out, err)
	}
	// The key file would come where that user cannot write.
	data, keys = filepath.Join(home, "second", "data"), filepath.Join(top, "keys.json")
	if out, err := run(0, "restore", file); err == nil || !strings.Contains(out, "--keys") {
		t.Fatal(out, err)
	}
	// Below a folder of the administrator everything becomes the administrator's, and that is said.
	data, keys = filepath.Join(top, "third", "data"), filepath.Join(top, "third", "keys.json")
	if out, err := run(0, "restore", file); err != nil || !strings.Contains(out, "chown -R <user>") {
		t.Fatal(out, err)
	}
	// No other user can open the administrator's own folder, so the key file cannot stay there.
	data, keys = filepath.Join(top, "own", "data"), ""
	if out, err := run(0, "restore", file); err != nil || !strings.Contains(out, "first move it to a folder that the user can open") {
		t.Fatal(out, err)
	}
	// From here on the administrator has a key file of another server in the usual place.
	of := func(name string, want uint32) {
		t.Helper()
		if st, err := idOf(name); err != nil || st.Uid != want {
			t.Error("belongs to somebody else:", name, err)
		}
	}
	data, keys = filepath.Join(home, "second", "data"), filepath.Join(home, "second", "keys.json")
	if out, err := run(0, "restore", file); err != nil {
		t.Fatal(out, err)
	}
	named := keys
	keys = ""
	if out, err := run(0, "backup"); err == nil || !strings.Contains(out, "there is no key file") || strings.Contains(out, rootHome) {
		t.Error(out, err)
	}
	// Somebody names a copy of the key file that the server's user cannot read.
	private := filepath.Join(top, "copy.json")
	if b, err = os.ReadFile(named); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(private, b, 0o600); err != nil {
		t.Fatal(err)
	}
	keys = private
	if out, err := run(0, "backup"); err == nil || !strings.Contains(out, "who cannot use the key file") {
		t.Error(out, err)
	}
	keys = named
	if out, err := run(user, "backup"); err != nil {
		t.Error(out, err)
	}

	// An administrator starts the server itself, in a folder that somebody else has made, or after that person has
	// started it. It goes on as the owner of the folder too.
	serve := func(as uint32) (stop func()) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		c := exec.CommandContext(ctx, self, "serve", "-data", data, "-keys", keys, "-listen", "127.0.0.1:0") //nolint:gosec // this very program
		c.Env = append(os.Environ(), "OBHIJATRA_TEST_MAIN=1")
		c.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: as, Gid: as}}
		log, err := c.StderrPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		ready := false
		for lines := bufio.NewScanner(log); !ready && lines.Scan(); {
			ready = strings.Contains(lines.Text(), "ready")
		}
		if !ready {
			t.Fatal("the server does not start")
		}
		return func() {
			_ = c.Process.Signal(syscall.SIGTERM)
			_, _ = io.Copy(io.Discard, log)
			_ = c.Wait()
			cancel()
		}
	}
	for _, first := range []uint32{0, user} {
		dir := filepath.Join(home, "served-"+strconv.Itoa(int(first)))
		data, keys = filepath.Join(dir, "data"), filepath.Join(dir, "keys.json")
		if err := errors.Join(os.MkdirAll(data, 0o700), os.Chown(dir, user, user), os.Chown(data, user, user)); err != nil {
			t.Fatal(err)
		}
		if first == user {
			serve(user)()
			of(filepath.Join(data, "obhijatra.db"), user)
		}
		stop := serve(0)
		of(filepath.Join(data, "obhijatra.db"), user)
		if out, err := run(0, "backup"); err != nil {
			t.Error(out, err)
		}
		stop()
		list, err := filepath.Glob(filepath.Join(dir, "obhijatra-backups", "*.zip"))
		if err != nil || len(list) != 1 {
			t.Fatal(list, err)
		}
		if out, err := run(0, "restore", "--replace", list[0]); err != nil {
			t.Error(out, err)
		}
		of(filepath.Join(data, "obhijatra.db"), user)
		serve(user)()
	}
}
