# register/: the platform register ("what works where")

**In plain English:** one row for each of the 909 features in the project's feature list (KES-0001 to KES-0909). Each row says how well the feature works in the Android app (Full, a stated fallback, Not possible, or not applicable), which release tier it belongs to, whether ADR-18 moved it (its `phase`), and what the app must tell the user when it is not Full, in English and Bangla.

**Tier is not the same as the version 1.0 scope.** ADR-17 tied the Core tier to version 1.0. ADR-18 (Android first) moves 12 Core rows: 7 browser-only rows are `paused`, because they are not in the Android app (5 web-form rows, the web form interface languages row and the no-app live participant row), and 5 visual-builder rows move to the first update after version 1.0. These rows carry a `phase` (`paused` or `after-v1.0`) with its reason; every other row follows its tier. The owner's version 1.0 decision also adds some rows that are not Core; the exact version 1.0 list is confirmed by the owner at gate G2 and is not in this folder. A small program builds the register from text files and refuses to finish if any rule is broken. First version: spike S-17-1 (results in [`docs/spikes/S-17-1.md`](../docs/spikes/S-17-1.md)).

**The pause of the browser app is over.** The browser app and the iPhone web app resumed on 26 December 2026 ([decision 0001](../docs/decisions/0001-platforms.md)); what works there is in [`tracker/features.json`](../tracker/features.json). In this folder `paused` now only means "not in the Android app", also where a reason quotes ADR-18. A native iPhone app (KES-0398) still waits for a paid Apple account.

## Files

| File | What it is | Edited by |
|---|---|---|
| `source/features.csv` | KID, category, feature name, the catalogue's starting tier, and whether the form engine provides the row (ADR-17 rule 2a). Exported from the owner's private catalogue with only these columns, by an export script the owner keeps privately | Export script only (do not edit by hand) |
| `source/export-info.json` | Which catalogue version the export came from (row count and SHA-256 fingerprint) | Export script only |
| `source/overrides.csv` | Every explicit change to the default rules, one field per line, each with its `layer` and `basis` (the decision that justifies it) | By hand, in a pull request |
| `source/messages.csv` | Status messages in English and Bangla. **Bangla text approved** by the owner on 18 December 2026 (`bn_status = approved`); new or changed Bangla text starts as `draft` until the owner or his named reviewer approves it | By hand |
| `source/security-approvals.csv` | The owner's decisions that approve a status that weakens security: decision number, KID, date, summary. **Empty**: no row is security-reduced | By hand, only with the owner's written decision |
| `source/expected-counts.json` | Counts that must be reproduced exactly: the ADR-17 baseline and the current register | By hand, only together with the change that moves a count |
| `manifest/android.json` | The Android app's capability manifest: which features it has built, and the status it claims. Empty until features are built | The app build, later |
| `register.json` | **Generated.** The register the app and the admin website will read | `generate.py` |
| `rules-per-row.csv` | **Generated.** Every row with the rule that set its surface, Android status, kind, tier and phase: the reviewer's sign-off sheet | `generate.py` |
| `generate.py` | Builds the register and runs the gate | — |
| `traps.py` | Plants 16 made-up faults, one at a time, and checks the gate catches each; 2 correct changes must pass | — |
| `test_generate.py` | Unit tests with invented data | — |

## How to use it

```bash
python3 register/generate.py                   # rebuild register.json and rules-per-row.csv
python3 register/generate.py --check           # what CI runs: fail if anything is broken or out of date
python3 register/generate.py --print-defaults  # list rows rated by a default rule, with the rule
python3 register/traps.py                      # prove every gate still bites
```

Python 3.10 or newer, standard library only.

## Layers

Overrides are applied in this order; a later layer wins.

| Layer | Meaning |
|---|---|
| `adr17` | ADR-17 as published (15 December 2026). The gate rebuilds the register from this layer alone and checks every published count (the "baseline") |
| `adr18` | Changes from ADR-18 (Android first): the JavaRosa column; 21 browser-only rows (7 of them Core) `paused` and not applicable (n/a) in the native Android app, 16 of them after the owner's review of 18 December 2026; form preview (KES-0524) Full in the native app, done on a phone; the 5 visual-builder Core rows `after-v1.0`; the native iPhone row `paused` |
| `owner` | The owner's later decisions (each names its `OD-` number) |
| `draft` | This first version's own ratings (26 rows of the `kind` column), which the owner approved on 18 December 2026 with the default-rated rows |

## The `kind` column

`kind` says what happens to a feature that is not built yet: `logic` is refused at publish with a named reason; `widget` and `device` fall back with a warning (ADR-17 D6 rule 3). A logic feature wrongly called a widget would open with a silent fallback that changes data (ADR-17 risk 15), so **every form row is `logic` unless a reviewed override says otherwise**. Rows in the categories that hold mostly question widgets, appearances and display settings are marked "widget candidate for the reviewer" in `rules-per-row.csv`; none is `widget` yet.

## Gates (the build fails if any breaks)

- `E_KID_MISSING`, `E_KID_DUPLICATE`, `E_KID_EXTRA`: every KID from KES-0001 to KES-0909 exactly once.
- `E_MESSAGE`: every Fallback or Not possible status has a fallback and a message with both English and Bangla text; any row that names a message must name one that exists.
- `E_MANIFEST`: the app's manifest claims only features in the register, with the register's status. **Limit:** the manifest is a hand-kept, empty file until the app build produces it, and the check runs one way only (the app's claims against the register), so today it proves the check works rather than checking real data.
- `E_DEPENDENCY`: no Core row depends on a row that is not Core, or on a Core row that ADR-18 moves (`phase`).
- `E_VERSION_GATE`: a "better on newer Android" note needs an explicit, lower status for Android 10.
- `E_SECURITY`: a status that weakens security names the owner's decision (`OD-<number> <name>`), and that decision must be listed for that KID in `source/security-approvals.csv` (an unused listing also fails).
- `E_COUNT`: the published counts are reproduced exactly.
- `E_STALE`: the generated files match the sources (nobody edited them by hand).

Only the Android column is generated. ADR-18 stopped the iPhone web app, iPhone browser-tab, web and native-iPhone columns of ADR-17, and they have not come back: `tracker/features.json` says what works on those platforms.
