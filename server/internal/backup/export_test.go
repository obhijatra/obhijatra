// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package backup

import (
	"context"
	"testing"
)

// Renames puts something else in the place of os.Rename for a test.
func Renames(t *testing.T, f func(from, to string) error) {
	was := rename
	rename = f
	t.Cleanup(func() { rename = was })
}

// Due says whether the runner would make a backup now.
func (r *Runner) Due(ctx context.Context) (bool, error) { return r.due(ctx) }
