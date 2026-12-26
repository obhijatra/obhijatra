<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# strings/

All wording that people see, in English and Bangla, for the website and the Android app. No code holds wording of its own.

## Files

Each area of the product has two files with the same keys: `<area>.en.json` and `<area>.bn.json`.

| Area          | What it holds                                                                                                     |
| ------------- | ----------------------------------------------------------------------------------------------------------------- |
| `common`      | Words every part shares: buttons, field messages, tables, dates, record states                                    |
| `errors`      | One text for every error code the server can answer with: what happened and what to do                            |
| `changes`     | What changed between two versions of a form, one text for each code in `server/internal/xform/compare.go`         |
| `converter`   | What is wrong with a spreadsheet and how to put it right                                                          |
| `console`     | The frame of the admin website, the names of all places in it, signing in, the overview, projects and the account |
| `people`      | People, teams, roles, rights, settings of the site and the audit log                                              |
| `lists`       | Shared lists: their rows, columns and rules, importing, and what a person has to decide                           |
| `forms`       | The Forms area: adding, trying, publishing, versions, who may use a form, encryption, deleting                    |
| `forms_guide` | The guide "Your first form" with an example of every type of question                                             |
| `keys`        | Making, saving and checking the keys of end-to-end encrypted forms                                                |
| `fill`        | The screens for filling in a form: moving, mistakes, dates, places, photos, the end                               |
| `device`      | What the collection app says about joining a server, locking, sending and corrections                             |
| `collect`     | The collection app itself: its pages, warnings, joining a server, PIN, outbox, settings                           |
| `devices`     | The page about connected phones and browsers: problems, revoking, commands                                        |
| `messages`    | Messages from the office to the people of a project, and who has received them                                    |
| `data`        | The records of a form: table, one record, review, charts, map, checks, export, and opening encrypted ones         |

The website loads an area only when a page needs it, and only in the language on screen.

## Format

One flat JSON object. Keys are `snake_case`, because Android uses them as resource names. Values are a small part of the ICU message format:

| Write                                                     | For                                                                                  |
| --------------------------------------------------------- | ------------------------------------------------------------------------------------ |
| `Hello {name}`                                            | A value. A number gets the digits and commas of the language: 1,234,567 or ১২,৩৪,৫৬৭ |
| `{n, plural, =0 {No forms} one {# form} other {# forms}}` | Words that depend on a number; `#` is the number. `other` is always needed           |
| `{n, number}`                                             | The same as `{n}`, when it helps the translator to know that it is a number          |

An apostrophe is an ordinary letter. Only for a real brace write `'{'`.

Write whole sentences. Never build a sentence from pieces in code: the order of words differs between the languages.

## English

UK spelling. Short, plain words. A button says what it does ("Delete form"). An error says what happened and what to do next, and does not blame the reader.

## Bangla

Simple Bangla as field staff in Bangladesh use it, polite (আপনি) and in standard colloquial form (চলিত). Translate the meaning, not the words. Keep the loan words people really use: ফর্ম, সার্ভার, ডিভাইস, পাসওয়ার্ড. Digits are Bangla digits.

**All Bangla here is a draft until a named person has approved it.** [`STATUS.json`](STATUS.json) lists what has been approved, by whom and when. Every key that is not listed there is a draft, and an approved text becomes a draft again when it changes.

## Checks

In `web/`:

```
node scripts/check-strings.mjs                              # both languages complete, placeholders equal, every error code and logged action worded
node scripts/check-strings.mjs --drafts                     # also lists the Bangla that nobody has approved yet
node scripts/check-strings.mjs --approve errors --by NAME   # records that NAME has read and approved an area
```

The first check also runs with the website's tests.
