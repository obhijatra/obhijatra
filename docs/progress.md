<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Progress

Newest first. Facts only: what was built, how it was checked, what is still open. Counts per platform come from `python3 tracker/check.py`.

## 26 December 2026: the server core and the plan for all platforms

**Built**

- Architecture, eleven decision records, and the contracts between devices and server (`docs/`, `contracts/`).
- Server core in Go: encrypted SQLite or PostgreSQL, key file, encrypted file store, 33 capabilities with ready-made and own roles, sign-in with an optional authenticator app, invitations, projects, tamper-evident audit log.
- Website project (Vue 3, strict TypeScript) with typed calls to the server; its types are generated from the Go code.
- Feature tracker: all 909 features, every one starting as failing.
- GitHub checks for the server (both databases, race detector, known weaknesses, four computer types) and the website (types, tests, build, licences).

**Found while testing, and fixed**

- A people manager could have made a password link for someone who can read data, and so read it. Links and device codes now need every right the person has.
- Many wrong passwords sent at the same moment could have slipped past the lock. They are now counted inside the database transaction.
- A rule that managers must use an authenticator app was shown but not enforced. The server now enforces it.

**Open**

- No feature is marked as passing yet: the parts are not joined and no outside review has been done.
- Nothing has been measured on a Raspberry Pi or a low-end phone.
