// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package settings

import (
	"cmp"
	"os"
	"path/filepath"
)

// Folder is where the file is: in the folder for the data of programs that belong to nobody in particular.
var Folder = filepath.Join(cmp.Or(os.Getenv("ProgramData"), `C:\ProgramData`), "Obhijatra")
