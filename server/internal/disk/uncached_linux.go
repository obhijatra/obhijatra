// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package disk

import (
	"os"

	"golang.org/x/sys/unix"
)

// Uncached lets what is read from a file come from the disk from now on, and not from what the computer still
// remembers of writing it. Call it after Sync. It reports whether it could.
func Uncached(f *os.File) bool {
	return unix.Fadvise(int(f.Fd()), 0, 0, unix.FADV_DONTNEED) == nil //nolint:gosec // a file's number fits
}
