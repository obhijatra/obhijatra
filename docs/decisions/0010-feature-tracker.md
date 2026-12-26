<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0010 Every feature is tracked per platform and starts as failing

26 December 2026. Accepted.

**Decision.** `tracker/features.json` holds one entry for each of the 909 features in `register/`, with a status for server, web, iOS and Android: `failing`, `passing` or `not-applicable` (with a reason). `passing` needs evidence: named automated tests, and the platform they ran on. `tracker/check.py` runs in CI and refuses a `passing` entry whose tests do not exist, and any entry that disappears.

**Why.** With this many features it is easy to believe something works. The tracker makes "not yet" the default answer and keeps sessions honest with each other.

**Turned down.** Issues or a spreadsheet: neither can be checked against the code.
