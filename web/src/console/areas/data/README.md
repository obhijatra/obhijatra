<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# The records of a form

`FormFrame.vue` is around every page here. It loads the form and its questions once and gives them to the pages with `useForm()`:

| In `useForm()`       | What it is                                                                                                |
| -------------------- | --------------------------------------------------------------------------------------------------------- |
| `shape`              | The questions of the form in order, with their wording, choices, groups and repeats (`shape.ts`)          |
| `records`            | Where the records come from: the server (`records.ts`) or, once a key is open, this browser (`opened/`)   |
| `singly`, `readable` | Whether the person may see single records at all, and whether the answers can be read here at this moment |
| `at()`, `above()`    | Addresses of the other pages about this form                                                              |

A page asks `records` and never the server itself, so it works for an end-to-end encrypted form without knowing it.

## What somebody looks at is in the address

Search, state and filters (`filters.ts`), the order and the columns are written after the `?`. They go along from the table to the charts, the map, the checks and the export, and a colleague who gets the address sees the same, as far as their rights allow. The server applies those rights to every request; nothing here is a protection.

One thing is not in the address: what somebody searches for, or filters by, in the answers of an end-to-end encrypted form whose key is open. An address goes to the server when the page is loaded anew, and stays in the history of the browser. The search text and the conditions about answers are kept beside the key (`opened.ts`), the address has only a number for them (`quest`), and both end together. Such an address shows a colleague all records.

## A question that became a group

A name can be a question in one version of a form and a group or repeat in another. Then `shape` has both: `who` is the group or repeat, `who#` the question. Answers use the same names, whether they come from the server or from `opened/`.

## End-to-end encrypted forms

The key is read from its file by the page and kept in a variable (`opened.ts`), never in the browser's storage, and is forgotten when the page is loaded anew, when somebody signs out or somebody else signs in, also in another tab, or with the button. The records are fetched sealed, opened by a few workers (`src/device/crypto`) and kept in memory. `opened/` then answers the same questions the server answers for other forms: `find.ts` searches, filters and sorts, `summary.ts` counts, `export.ts` writes CSV, Excel and ZIP files. The rules are those of `server/internal/store` and `server/internal/export`; `tests/unit/console/data` holds both to the same examples, so change them together.

Not possible for such a form: correcting a record in the browser, and exports for SPSS, Stata and maps.

## Charts, map and checks

- **Charts** (`charts.ts`, `QuestionChart.vue`): the kind of chart follows from the question. Every chart has a table with the same numbers. A comparison shows the six largest groups, in the same order and with patterns besides colours.
- **The map** (`DataMap.vue`) stands on `MapFrame` of the form screens: a grid of degrees and a scale, no pictures from outside. The list beside it says the same as the map and is the way for whoever cannot use a map. `MapFrame` already takes the pictures of a map file of one's own (`tiles`); what is missing is a place to keep such a file.
- **Checks** (`checks.ts`) are worked out in the browser over the newest 2,000 records, and over older ones when asked. They point out what is unusual and decide nothing.

## In tests

`tests/console/fieldwork.ts` fills a form with made-up household visits: corrected, sent back, changed by two people, put aside, in the bin, unusually quick, equal and far away. `sealedForm()` does it for an encrypted form and gives the key.
