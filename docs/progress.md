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
- GitHub checks for the server (both databases, race detector, known weaknesses, four computer types, four packages also on Windows) and the website (types, tests, build, size of each page, licences).
- Licence check for the server and the website: it reads what is really built in, on every computer type and in the tests; a licence counts only when its text is one we know word for word (apart from its title and the names of the holders) or have reviewed; code packed inside other packages must be known, as far as the package shows what is in it; Google and Firebase libraries are refused by name.

**Found while testing, and fixed**

- A people manager could have made a password link for someone who can read data, and so read it. Links and device codes now need every right the person has, both when they are made and when they are used. They also need the right to read the shared lists of the projects where that person fills in forms, because a device of theirs receives them.
- Many wrong passwords sent at the same moment could have slipped past the lock. Each try is now checked against the lock again in the database transaction that decides it.
- A rule that managers must use an authenticator app was shown but not enforced. The server now enforces it. "Managers" are all people with a sensitive right, also in only one project.
- **A separate review** by four reviewers, each checked by a second one, confirmed 84 faults in the first version of this work before it reached `main`. The serious ones: a limit to certain rows could be escaped by changing a person's properties; on PostgreSQL two requests at the same moment could remove the last owner or slip past the lock; a network that opens HTTPS could have put its own keys in place of a new device's. All are fixed with a test each, or written into the contracts where the code does not exist yet.
- The feature tracker could not fail on GitHub, because its result was lost, and it took any text in any file as proof. Both are fixed. The workflow rules now refuse a check whose result is lost because it is piped into `tee`, `cat`, a loop, a group of commands or a file; they do not judge other pipes.
- The licence check took a well-known licence with an added limit ("not for commercial purposes") for the well-known one, and did not see libraries used only on Windows or only in tests.

- **A second review** of the corrected version, again with every point checked by someone else, confirmed 45 smaller faults and none that was serious. Examples: a visitor who asks for much and reads nothing could fill the server's memory; whoever could make a device code for a collector could read shared lists that they may not see; changes could wait for ever behind a dead connection to PostgreSQL; the contracts did not say what happens to waiting records after a device is connected again, or to a shared list when a record is edited. Each correction was checked by someone who had not written it, in up to four rounds. What is left on purpose is in `docs/security/limits.md`.

**Open**

- No feature is marked as passing yet: the parts are not joined, and no outside expert has audited anything.
- **Not built yet:** the Android app is an empty screen (the form engine behind it runs in tests only) and the website is a placeholder page. Forms, form conversion, records, review, tables and charts, shared lists and cases, sync, export, backup and restore, links between office and cloud servers, and live sessions do not exist yet, on any platform.
- Test vectors named in the contracts but not written yet: `content.json`, `age.json` and `stability.json`. None exist yet for the sync messages.
- The licence texts are not yet shown to people who use the product. The checks on Windows cover four packages, not the whole server.
- Nothing has been measured on a Raspberry Pi or a low-end phone.
