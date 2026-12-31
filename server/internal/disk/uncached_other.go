// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build !linux && !darwin

package disk

import "os"

// Uncached can do nothing here.
func Uncached(*os.File) bool { return false }
