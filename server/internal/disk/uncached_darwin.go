// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package disk

import (
	"os"

	"golang.org/x/sys/unix"
)

// Uncached lets what is written to a file and read from it go past the memory of the computer. Call it for the
// file that is written and for the one that is read. It reports whether it could.
func Uncached(f *os.File) bool {
	_, err := unix.FcntlInt(f.Fd(), unix.F_NOCACHE, 1)
	return err == nil
}
