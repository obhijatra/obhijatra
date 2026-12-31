// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package service

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The installed program updates itself, and puts the version before back if the new one does not start. It runs all
// that time, and Windows lets nobody delete or replace a program that runs.
func TestMovingOverTheProgramThatRuns(t *testing.T) {
	const waits = "OBHIJATRA_TEST_WAITS"
	if os.Getenv(waits) != "" {
		_, _ = io.Copy(io.Discard, os.Stdin)
		return
	}
	dir := t.TempDir()
	program, next := filepath.Join(dir, "obhijatra.exe"), filepath.Join(dir, "next.exe")
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(program, self, 0o700); err != nil {
		t.Fatal(err)
	}
	running := exec.Command(program, "-test.run=^TestMovingOverTheProgramThatRuns$") //nolint:noctx // it ends with its input
	running.Env = append(os.Environ(), waits+"=1")
	in, err := running.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := running.Start(); err != nil {
		t.Fatal(err)
	}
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
	_ = in.Close()
	if err := running.Wait(); err != nil {
		t.Error(err)
	}
	over("the last one")
	if left, _ := filepath.Glob(program + "*"); len(left) != 1 {
		t.Error("left behind:", left)
	}
}

func missingFile(name string) bool {
	_, err := os.Stat(name)
	return errors.Is(err, fs.ErrNotExist)
}
