// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build !unix

package main

// asOwner has nothing to do here: who may use a file is decided by the folder it is in.
func asOwner(string) error { return nil }
