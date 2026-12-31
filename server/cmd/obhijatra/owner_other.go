// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build !unix

package main

import "github.com/obhijatra/obhijatra/server/internal/site"

// owner has nothing to do here: who may use a file is decided by the folder it is in.
type owner struct{}

func ownerOf(*site.Config) (*owner, error) { return nil, nil }

func (*owner) goOn(site.Config) error { return nil }

func (*owner) keep(site.Config) error { return nil }

func (*owner) denied(_ site.Config, err error) error { return err }

func ofAdministrator() bool { return false }
