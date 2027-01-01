<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Decision records

One short file per significant decision: what was decided, why, and what was turned down. Add a new record to change an old decision; do not rewrite history. ADR numbers in the Android code refer to the owner's earlier private records; these public records use plain four-digit numbers.

| No. | Decision |
|---|---|
| [0001](0001-platforms.md) | Android, web and iPhone go ahead together |
| [0002](0002-form-engines.md) | One form format, two ODK engines, shared tests |
| [0003](0003-web-stack.md) | Vue 3, TypeScript and Vite for everything in the browser |
| [0004](0004-server-and-database.md) | One Go program; encrypted SQLite or PostgreSQL |
| [0005](0005-cryptography.md) | ES256 signatures and age encryption everywhere |
| [0006](0006-sync-protocol.md) | Our own small sync protocol, OSP v1 |
| [0007](0007-identity.md) | Cookie sessions for staff, signed requests for devices |
| [0008](0008-roles.md) | Capabilities, roles and row limits checked in one place |
| [0009](0009-form-conversion.md) | Spreadsheets are converted in the designer's browser |
| [0010](0010-feature-tracker.md) | Every feature is tracked per platform and starts as failing |
| [0011](0011-live-sessions.md) | Live sessions are part of the server, over server-sent updates |
| [0012](0012-backups.md) | A backup is one encrypted file, opened by a code, and is read back each time |
| [0013](0013-live-details.md) | How live sessions work inside: memory, numbers, names, late answers |
| [0014](0014-installing.md) | The program installs itself, updates itself when told, and makes an office's certificate |
| [0015](0015-form-builder.md) | The form builder edits the spreadsheet itself |
| [0016](0016-passwords.md) | Passwords do not run out, and nobody is told to take another one |
| [0017](0017-other-survey-apps.md) | Other survey apps can fetch forms and send records over OpenRosa |
| [0018](0018-other-programs.md) | Keys, a described API, and webhooks for other programs |
| [0019](0019-forms-by-link.md) | Forms by link: sealed in the browser, no account, no trace |
| [0020](0020-e-mail.md) | The server can send e-mail, and never needs to |
| [0021](0021-work-from-a-row.md) | Work starts from a row of a shared list |
