// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package service

import (
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const waits = "OBHIJATRA_TEST_WAITS"

func TestMain(m *testing.M) {
	if os.Getenv(waits) != "" {
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	os.Exit(m.Run())
}

// runs makes a program and starts it. Windows lets nobody delete or replace it until end is called.
func runs(t *testing.T, program string) (end func()) {
	t.Helper()
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(program, self, 0o700); err != nil {
		t.Fatal(err)
	}
	running := exec.Command(program) //nolint:noctx // it ends with its input
	running.Env = append(os.Environ(), waits+"=1")
	in, err := running.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := running.Start(); err != nil {
		t.Fatal(err)
	}
	end = sync.OnceFunc(func() {
		_ = in.Close()
		if err := running.Wait(); err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(end)
	return end
}

// The installed program updates itself, and puts the version before back if the new one does not start. It runs all
// that time.
func TestMovingOverTheProgramThatRuns(t *testing.T) {
	dir := t.TempDir()
	program, next := filepath.Join(dir, "obhijatra.exe"), filepath.Join(dir, "next.exe")
	end := runs(t, program)
	over := func(text string) {
		t.Helper()
		if err := os.WriteFile(next, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := moveOver(next, program); err != nil {
			t.Fatal(text, err)
		}
		if is, err := os.ReadFile(program); err != nil || string(is) != text {
			t.Fatal(string(is), err)
		}
	}
	over("the new version")
	over("the version before")
	over("the new version again")
	if moved, err := aside(program); err != nil || !missingFile(program) || missingFile(moved) || len(olds(program)) != 2 {
		t.Error("taking it away:", moved, err, olds(program))
	}
	over("installed again")
	end()
	over("the last one")
	if left, _ := filepath.Glob(program + "*"); len(left) != 1 {
		t.Error("left behind:", left)
	}
}

// "obhijatra uninstall" runs from the folder that it takes away. What it cannot delete goes when the computer starts
// again, and until then nothing there has the name of a program.
func TestAPortThatIsTaken(t *testing.T) {
	first, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := net.Listen("tcp", first.Addr().String())
	if err == nil {
		_ = second.Close()
	}
	if !Taken(err) || Taken(errors.New("something else")) {
		t.Error(err)
	}
}

func TestTakingAwayTheProgramThatRuns(t *testing.T) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("only an administrator can have something deleted later")
	}
	dir := filepath.Join(t.TempDir(), "Obhijatra")
	p := Places{Program: filepath.Join(dir, "obhijatra.exe"), Previous: filepath.Join(dir, "obhijatra-previous.exe")}
	if err := errors.Join(os.Mkdir(dir, 0o700), os.WriteFile(p.Previous, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	end := runs(t, p.Program)
	if err := removePrograms(p); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*")); len(left) != 1 || filepath.Base(left[0]) != "obhijatra.exe.old" {
		t.Error("left:", left)
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager`, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	later, _, err := k.GetStringsValue("PendingFileRenameOperations")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{`\Obhijatra\obhijatra.exe.old`, `\Obhijatra`} {
		if !slices.ContainsFunc(later, func(s string) bool { return strings.HasSuffix(s, name) }) {
			t.Errorf("%s stays for ever: %q", name, later)
		}
	}

	// If nothing runs from there, nothing is left at all.
	end()
	if err := removePrograms(p); err != nil || !missingFile(dir) {
		t.Error(err, "the folder is still there")
	}
}

func missingFile(name string) bool {
	_, err := os.Stat(name)
	return errors.Is(err, fs.ErrNotExist)
}
