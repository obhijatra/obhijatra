// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package backup

import (
	"context"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/crypto"
	"github.com/obhijatra/obhijatra/server/internal/site"
)

// Renames puts something else in the place of os.Rename for a test.
func Renames(t *testing.T, f func(from, to string) error) {
	was := rename
	rename = f
	t.Cleanup(func() { rename = was })
}

// Notes puts something else in the place of what keeps the note about a restore.
func Notes(t *testing.T, f func(c site.Config, j any) error) {
	was := note
	note = f
	t.Cleanup(func() { note = was })
}

// SavingKeys puts something else in the place of what writes the new key file.
func SavingKeys(t *testing.T, f func(k *crypto.Keys, name string) error) {
	was := saveKeys
	saveKeys = f
	t.Cleanup(func() { saveKeys = was })
}

// Reading puts something else in the place of what reads the certificates that are here now.
func Reading(t *testing.T, f func(name string) ([]byte, error)) {
	was := readFile
	readFile = f
	t.Cleanup(func() { readFile = was })
}

// Writing says what an error means that ended the writing of a file.
func Writing(err error, file string) error { return writing(err, file) }

// Look does what Run does every minute.
func (r *Runner) Look(ctx context.Context) { r.look(ctx) }

// Due says whether the runner would make a backup now.
func (r *Runner) Due(ctx context.Context) (bool, error) { return r.due(ctx) }
