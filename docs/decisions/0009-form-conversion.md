<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0009 Spreadsheets are converted in the designer's browser

26 December 2026. Accepted.

**Decision.** pyxform, ODK's own converter, runs inside the designer's browser through Pyodide in a background worker. The files are served by the organisation's own server and used only on the pages that need them. The server receives the original spreadsheet, the workbook model and the finished XForm. The visual builder edits the workbook model and uses the same converter.

**Why.** Identical results to ODK's own tools, including error messages; works without internet once loaded; and the server stays one small program with no Python. Preview works on unsaved changes.

**Checks.** Before publishing, the server parses the XForm, refuses unsafe XML, and compares its fields with the previous version. The browser loads the form in the real engine first, so a form that cannot run cannot be published by accident.

**Turned down.** A Python service beside the server (another program to install and secure); a converter written by us (endless catching-up).
