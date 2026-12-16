# Seeded traps for the licence-notice check (S-15-4)

Made-up files that `tools/snippetcheck/traps.py` feeds to `notice_check.py`. Each one is checked
as if it sat at an ordinary path in the app (for example `android/app/src/main/kotlin/...`). Some
traps hold short pieces of real licence notices (GPL, LGPL, AGPL, MPL, CC BY-SA, SSPL), copied
word for word from the SPDX licence list as those licences allow (recorded in `PROVENANCE.csv`);
the others are made-up short notices, licence tags, copyright lines and author tags. The check
must FAIL on every trap. The controls (`own-file`, `docs-prose`, `short-forms-prose`,
`own-header-in-strings`) must PASS. Nothing here is ever built into the app, and this folder is
skipped by the normal check (see `EXEMPT_PREFIXES` in `notice_check.py`).
