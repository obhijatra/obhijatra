// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build !windows

package service

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
)

// Run is for Windows, which starts services in a way of its own. Elsewhere it does nothing.
func Run(func(context.Context) error) (bool, error) { return false, nil }

// Apart keeps a program from hearing what somebody types in this window, such as Ctrl-C.
func Apart(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// Taken says whether an error means that another program has the port.
func Taken(err error) bool { return errors.Is(err, syscall.EADDRINUSE) }

// OwnWindow is for Windows too.
func OwnWindow() bool { return false }

// Elevate is for Windows too.
func Elevate(string) error { return errors.ErrUnsupported }
