<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# What forms can ask for and the browser does not do

For `@getodk/xforms-engine` 1.2.0 with the layer in `web/src/engine/`, tried out on 26 December 2026. Each entry has a test: `gaps` is `web/tests/unit/engine/gaps.test.ts`, the rest are files in `cases/`. What the engine lacks but the layer adds is in `differences.md`.

## The form does not open, and says why

It is better to refuse a form than to leave its fields empty without a word.

| What | Test |
|---|---|
| `intersects()`, `extract-signed()`, `property()`, `depend()` | `refused-crossing.json`, `refused-signed.json`, `gaps` |
| Functions of other tools that ODK does not have: `duration()`, `username()`, `device-info()`, `hash()`, `item-at()`, `de-duplicate()`, `geo-scatter()`, `format-number()`, `rank-value()`, `phone-call-duration()`, `upper()` and any other unknown name | `refused-function.json`, `gaps` |
| The operator `\|` between two sets of fields; JavaRosa has none either | `refused-union.json` |
| Ways through the form other than to what is in a group, out of it and to an attribute: `//name`, `ancestor::`, `preceding-sibling::`, `parent::hh`, `text()`, `count(${house}/*)` and the like. JavaRosa does not know them, or finds nothing there, so both apps refuse them, although the browser's engine could follow them. `*` may stand only for the rows of a list: `instance('villages')/root/*`. `child::name`, `parent::node()` and `self::node()` are `name`, `..` and `.` | `refused-axis.json`, `refused-star.json`, `gaps`, `full-paths.json` |
| `format-date` with `%A`, `%B` or `%Z` (Collect stops at these too), with `%W` (Collect gives the week) or with `%%` | `gaps` |
| `search()` where the choices of the form name columns twice, and `search()` or `select_one_external` written in some way other than ODK documents | `refused-search.json`, `gaps` |
| A pattern in `regex()` with `(?i)` or the like in the middle, `(?>…)`, `a++`, `(?x)`, a set within a set such as `[a-z&&[^b]]`, a block other than `\p{InBengali}`, `\X` or `\N{…}`. A pattern that is put together while the form is filled in is only looked at then; the rule then counts as one that cannot be worked out. | `pattern.test.ts`, `refused-pattern.json` |
| Two questions for one field | `refused-twice.json` |

## Left empty, or lost

| What | What happens | Test |
|---|---|---|
| `simserial`, `subscriberid` | A browser does not tell these. `deviceid`, `username`, `email` and `phonenumber` hold what the app gives. | `gaps`, `meta.json` |
| A place at exactly 0, 0 | The engine takes it for "no place". | `gaps` |
| Whole numbers beyond 2,147,483,647 | Refused when typed; use a text for telephone and identity numbers. | `types.json` |
| Fields in a finished record that this version of the form does not have | Gone when the record is changed. Change a record with the version of the form it was made with. | `gaps` |
| A ranking in a finished record or a draft, when the form's list has got a new choice since | Empty when the record is opened to go on with or to correct it. A question that has to be answered is asked again; any other is easily overlooked. | `ranking.json` |
| An answer from a list that did not apply when a draft was saved, and whose choice has left the list since | Not answered when the question applies again. (An answer that did apply stays; see `kept.json`.) | `gaps` |

## Plainer than in ODK Collect

| What | What happens | Test |
|---|---|---|
| `select_one_external` with labels in several languages | Labels stay in the form's own language. | `gaps` |
| `search()` with several label columns, pictures or a sorting column | Only the first label column is shown, in the order of the file. | `gaps` |
| Names of months and days in `format-date` | English in every language. | `gaps` |
| An answer shown in a label | `*` and `_` in it can turn into bold or slanted letters, and HTML tags in it are left out, as in Collect. In a label or a line that begins with a tag such as `<p>` or `<div>`, and within code, the answer is shown letter by letter. | `web/tests/unit/engine/session.test.ts` |
| A counted repeat | At most 1,000 entries. | `gaps` |

## For the screens and the app around the engine

The engine does nothing with these. The layer reads them from the form and passes them on.

| What | Where it is | Test |
|---|---|---|
| Another app that answers a question (`ex:`), printers | `appearance.external`, `appearance.printer`. A browser cannot open either; show a plain field. | `gaps` |
| Sound recorded in the background | `FormDefinition.recordAudio`, `FormSession.attach` | `gaps`, `session.test.ts` |
| Audit log | `FormDefinition.audit`, `SessionOptions.onEvent`, `FormSession.attach` | `session.test.ts` |
| The form's own ODK encryption key | `FormDefinition.encryptionKey`. Records are not encrypted with it; Obhijatra has its own (`contracts/crypto-v1.md`). | `gaps` |
| Entities made without a connection | They are in the record. The device layer reads them from there and lays them over the lists it builds for other forms (`web/src/device/vault/changes.ts`). | `entity-new.json`, `device/lists.test.ts` |

## Slow

Measured in Chromium with the processor slowed down six times, which is like a cheap phone, on a machine that was busy with other work.

- Opening a form up to its first page: under a second for 50 questions, two to four seconds for 500, and ten seconds or more for 2,000. The engine compares every rule with every other one to find circles, so long forms with many rules take longer than in proportion. Once a form is open, an answer and the next page take a few milliseconds at any of these sizes.
- A list of 50,000 rows takes about four seconds to load, and two seconds each time an answer changes that it is narrowed down by, or that `pulldata()` looks up in it. The engine reads the whole list every time. With 5,000 rows it is a tenth of that.
- A list of 20,000 rows that nothing narrows down takes about five seconds when the form opens.
