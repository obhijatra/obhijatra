// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Package licences holds the licence texts of everything by other authors that is in the server program. Those of
// the website, which is in the program too, are among the files of the website.
package licences

import _ "embed"

// Text has a section for each library, with a rule of 80 "=" above and below its name.
// tools/licencegate/server_and_web.py writes it, and fails while it is not that of the present libraries:
// run python3 tools/licencegate/server_and_web.py --server --write after changing them.
//
//go:embed licences.txt
var Text string
