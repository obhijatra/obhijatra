<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Differences between the two engines

What `@getodk/xforms-engine` 1.2.0 (browser) and JavaRosa (Android; its source was read on 26 December 2026) do differently by themselves, which of the two counts, and where it is put right. "Browser layer" is `web/src/engine/`, which rewrites the form before the engine sees it.

## Put right in the browser layer: JavaRosa's way counts

| What | Browser engine by itself | JavaRosa, and Obhijatra | Tested by |
|---|---|---|---|
| A calculation that says yes or no | writes `true` or `false` | writes `1` or `0` | `functions.json`, `legacy.json` |
| Such a field compared with `'true'` or `true()` | never equal once it holds `1` | equal | `legacy.json` |
| A field on its own as a rule (`relevant="/data/x"`) | yes, even when it is empty | yes when it is filled in and not 0 | `legacy.json` |
| A full path within an entry of a repeat (`/data/hh/age`) | the first entry, or all of them | this entry | `legacy.json`, `names.json` |
| Rounding a half: `round(-2.5)`, `round(1.005, 2)` | `-3`, `1` | `-2`, `1.01` | `functions-more.json` |
| `is-selected`, `enclosed-area`, `version()` | not known | known | `names.json` |
| `search(…)` lists and `select_one_external` | no choices | choices from the file (ODK Collect does this, not JavaRosa) | `search.json`, `lists.json` |

## Better than both: the Android app has to do the same on top of JavaRosa

| What | Both engines by themselves | Obhijatra | Tested by |
|---|---|---|---|
| The number for a counted repeat goes down | the entries stay, and are sent | the last entries are taken out and kept aside; they return if the number goes up again | `counted.json` |
| The number breaks its own rule, for example 200 people in a household | 200 entries are made at once | more than 20 new entries wait until the number is right, and there are never more than 1,000 | `counted.json` |
| `count-if`, `sum-if`, `min-if`, `max-if`, `join-if`, `index()`, `count-items`, `item-present`, `distance-between`, `choice-label`, `empty`, `linebreak` | not known | known, with the meaning they have in the tools that have them | `names.json` |
| A function nobody knows | the browser engine leaves the field empty; JavaRosa stops when it comes to the question | the form is refused when it is opened, with the names of the functions | `refused-function.json` |
| Typed text | kept as typed | stored as composed Unicode (NFC), without characters XML cannot hold | `types.json`, `household.json` |

## Left as they are

- `uuid(12)` gives the beginning of a UUID in the browser, which can hold a dash, and letters and digits on Android. Both are random.
- Records made by JavaRosa before version 7 write a time as `06:30:00.000+06:00`; both engines now write `06:30:00`. Both forms must be read.
- `%b` and `%a` in `format-date` give English names in the browser and names in the phone's language on Android. Use `%m` where the record must be the same.
- The browser engine also knows XPath functions that JavaRosa does not (`ceiling`, `floor`, `last`, `lang`, `id`, `name`, `local-name`, `namespace-uri`, `substring`). A form for both must not use them.
