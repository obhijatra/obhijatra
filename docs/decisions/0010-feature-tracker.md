<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0010 Every feature is tracked per platform and starts as failing

26 December 2026. Accepted.

**Decision.** `tracker/features.json` holds one entry for each of the 909 features in `register/`, with a status for server, web, iOS and Android: `failing`, `passing` or `not-applicable` (with a reason). `passing` needs evidence: named automated tests, in test files of the kind that runs on that platform (for iOS, browser tests that ran in WebKit, which the entry must say). `tracker/check.py` runs in CI and refuses a `passing` entry whose tests do not exist, are commented out or skipped, or belong to another platform, and any entry that disappears. Skipped means: the test itself, a group or class around it, or a Go test that begins with `t.Skip`. The check reads the files and runs nothing, so it does not see a skip further down in a test, under a condition, in a helper, or by a call inside a TypeScript test or group (`test.skip()`). The results of the test run on GitHub show those.

**Why.** With this many features it is easy to believe something works. The tracker makes "not yet" the default answer and keeps sessions honest with each other.

**Turned down.** Issues or a spreadsheet: neither can be checked against the code.
