// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build !linux && !darwin && !windows

package disk

import (
	"errors"
	"os"
)

func lock(*os.File) error { return errors.ErrUnsupported }

func begins(string) string { return "" }

// Same is not known on this system.
func Same(string, string) (same, known bool) { return false, false }
