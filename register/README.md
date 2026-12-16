# register/: the platform register ("what works where")

**In plain English:** one row for each of the 909 features in the project's feature list (KES-0001 to KES-0909). Each row says how well the feature works in the Android app (Full, a stated fallback, Not possible, or not applicable), which release tier it belongs to, and what the app must tell the user when it is not Full, in English and Bangla. A small program builds the register from text files and refuses to finish if any rule is broken. First version: spike S-17-1 (results in [`docs/spikes/S-17-1.md`](../docs/spikes/S-17-1.md)).

## Files

| File | What it is | Edited by |
|---|---|---|
| `source/features.csv` | KID, category, feature name, the catalogue's starting tier, and whether the form engine provides the row (ADR-17 rule 2a). Exported from the owner's private catalogue with only these columns | Export script only (do not edit by hand) |
| `source/export-info.json` | Which catalogue version the export came from (row count and SHA-256 fingerprint) | Export script only |
| `source/overrides.csv` | Every explicit change to the default rules, one field per line, each with its `layer` and `basis` (the decision that justifies it) | By hand, in a pull request |
| `source/messages.csv` | Status messages in English and Bangla. **Bangla text is a draft** (`bn_status = draft`) until the owner's approved reviewer checks it | By hand |
| `source/expected-counts.json` | Counts that must be reproduced exactly: the ADR-17 baseline and the current register | By hand, only together with the change that moves a count |
| `manifest/android.json` | The Android app's capability manifest: which features it has built, and the status it claims. Empty until features are built | The app build, later |
| `register.json` | **Generated.** The register the app and the admin website will read | `generate.py` |
| `rules-per-row.csv` | **Generated.** Every row with the rule that set its surface, Android status, kind and tier: the reviewer's sign-off sheet | `generate.py` |
| `generate.py` | Builds the register and runs the gate | — |
| `traps.py` | Plants 12 faults, one at a time, and checks the gate catches each; 2 correct changes must pass | — |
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
| `adr18` | Changes from ADR-18 (Android first): the JavaRosa column |
| `owner` | The owner's later decisions (each names its `OD-` number) |
| `review` | This first version's own ratings (the `kind` column), waiting for a reviewer's sign-off |

## Gates (the build fails if any breaks)

- `E_KID_MISSING`, `E_KID_DUPLICATE`, `E_KID_EXTRA`: every KID from KES-0001 to KES-0909 exactly once.
- `E_MESSAGE`: every Fallback or Not possible status has a fallback and a message with both English and Bangla text.
- `E_MANIFEST`: the app's manifest claims only features in the register, with the register's status.
- `E_DEPENDENCY`: no Core row depends on a row that is not Core.
- `E_VERSION_GATE`: a "better on newer Android" note needs an explicit, lower status for Android 10.
- `E_SECURITY`: a status that weakens security names the owner's decision (`OD-<number> <name>`).
- `E_COUNT`: the published counts are reproduced exactly.
- `E_STALE`: the generated files match the sources (nobody edited them by hand).

Only the Android column is active. The iPhone web app, iPhone browser-tab, web and native-iPhone columns of ADR-17 are paused by ADR-18 and are not generated.
