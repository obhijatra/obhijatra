// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package service makes the computer run the server by itself: from when it is switched on, without anybody signed
// in, and as a user that may do nothing else. Linux, macOS and Windows each do that in their own way.
package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/disk"
)

// Places are where the parts of an installed server are.
type Places struct {
	Program  string
	Previous string // the version before
	Settings string
	Data     string
	Keys     string
	Backups  string
	Log      string // empty where the system keeps the log of a service itself
	// Errors is what a service said last that ended before it had a log. It is empty where the system keeps that too.
	Errors string
}

// Waiting is where the version before stands during an update. It becomes Previous when the new one has answered: if
// that fails, the one before both is still there to go back to.
func (p Places) Waiting() string { return p.Previous + ".waiting" + filepath.Ext(p.Program) }

// Newer is where the newer version stands while somebody goes back.
func (p Places) Newer() string { return p.Previous + ".newer" + filepath.Ext(p.Program) }

func (p Places) programs() []string { return []string{p.Program, p.Previous, p.Waiting(), p.Newer()} }

// Plan is what a service needs to know.
type Plan struct {
	Places
	// Settings are the lines of the file of that name.
	Settings string
	// Open says that other computers connect to it.
	Open bool
	// Reads are files that the server has to read and that are somebody else's, such as a certificate.
	Reads []string
}

// ErrAdmin means that only an administrator can do this.
var ErrAdmin = errors.New("only an administrator can do this")

// System is this computer.
type System struct{}

// Replace puts a program in the place of another in one step. The other may be running.
func (System) Replace(program, with string) error {
	in, err := os.Open(with)
	if err != nil {
		return err
	}
	defer in.Close()
	dir := filepath.Dir(program)
	if err := programFolder(dir); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".obhijatra-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, in)
	if err = errors.Join(err, tmp.Chmod(0o755), tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	if err := moveOver(tmp.Name(), program); err != nil {
		return err
	}
	return disk.SyncDir(dir)
}

// Move puts a program in the place of another in one step, and it is then gone from where it was. The other may be
// running. Both are in the same folder, so this needs no room on the disk.
func (System) Move(program, from string) error {
	if err := moveOver(from, program); err != nil {
		return err
	}
	return disk.SyncDir(filepath.Dir(program))
}

// keepError keeps why a service ended, for whoever installs it. There is only ever the last one, because the system
// starts the service again and again.
func keepError(file string, err error) {
	if disk.MkdirAll(filepath.Dir(file)) == nil {
		_ = os.WriteFile(file, []byte(err.Error()+"\n"), 0o600)
	}
}

// command runs a program of the system, and returns what it says as part of the error.
func command(name string, args ...string) error {
	_, err := output(name, args...)
	return err
}

func output(name string, args ...string) (string, error) {
	var out bytes.Buffer
	c := exec.CommandContext(context.Background(), name, args...)
	c.Stdout, c.Stderr = &out, &out
	Apart(c)
	if err := c.Run(); err != nil {
		return out.String(), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(out.String()))
	}
	return out.String(), nil
}
