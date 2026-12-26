// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package disk

import "syscall"

// blockSize is the unit of the numbers in s.
func blockSize(s *syscall.Statfs_t) int64 { return int64(s.Bsize) }
