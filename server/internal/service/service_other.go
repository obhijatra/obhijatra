// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build !linux && !darwin && !windows

package service

import (
	"errors"
	"os"

	"github.com/obhijatra/obhijatra/server/internal/settings"
)

// LogHint says where the log is.
const LogHint = ""

var errOther = errors.New("Obhijatra cannot install itself on this kind of computer; let its service manager run: obhijatra serve") //nolint:staticcheck // a name

func programFolder(dir string) error { return os.MkdirAll(dir, 0o755) }
func moveOver(from, to string) error { return os.Rename(from, to) }

// Places returns nothing but the file with settings.
func (System) Places() Places { return Places{Settings: settings.Installed()} }

// Sudo is what goes before a command that only an administrator may use.
const Sudo = "sudo "

// Admin always returns an error.
func (System) Admin(string) error { return errOther }

// Ended does nothing.
func (System) Ended(bool, error) {}

// Installed says that there is no service.
func (System) Installed() bool { return false }

// Register always returns an error.
func (System) Register(Plan) error { return errOther }

// Start always returns an error.
func (System) Start() error { return errOther }

// Stop always returns an error.
func (System) Stop() error { return errOther }

// Remove always returns an error.
func (System) Remove() error { return errOther }
