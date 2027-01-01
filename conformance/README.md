<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Form tests

Forms, and what must happen when they are filled in. The browser app and the Android app use different engines for the same forms (`docs/decisions/0002-form-engines.md`); these tests are how we know that a person gets the same questions and an office the same records from both. Everything in the forms is invented. The Bangla wording is a draft, written for tests only.

| Folder or file | What is in it |
|---|---|
| `forms/` | XForms, most of them as pyxform writes them. `legacy.xml`, `full-paths.xml`, `fixed.xml` and `untemplated.xml` are by hand, the way older converters wrote forms. |
| `forms/refused/` | Forms that must not open. One of them is damaged on purpose. |
| `lists/` | Files that come with a form: CSV, GeoJSON and XML. `damaged.xml` is damaged on purpose. |
| `cases/` | The tests, in JSON: one file for each form. |
| `web-gaps.md` | What the browser cannot do, with the test that shows it. |
| `differences.md` | Where the two engines differ by themselves, and which answer counts. |

## A file of cases

```json
{
  "form": "lists.xml",
  "files": { "village.csv": "village.csv" },
  "cases": [
    {
      "name": "choices follow an earlier choice",
      "steps": [
        { "set": { "/data/division": "north" } },
        { "expect": { "/data/district": { "choices": ["hill", "lake"] } } }
      ]
    }
  ]
}
```

- `form`: the file in `forms/`.
- `files`: the files the form came with, as *name in the form*: *file in `lists/`*. A file the form asks for and that is not here is missing.
- The runner brings the form and its files into the form in which the server keeps text (`contracts/xform-profile.md`, section 3) before it opens them. `patterns.xml` holds a pattern typed the other way on purpose.
- `refused`: the form must not open. `code` is the reason, `mentions` is a part of the English message, `only` limits this to some platforms.
- `cases`: each starts a new record. The time stands still at `2026-12-26T10:00:00+06:00`, and the device is set to the time zone Asia/Dhaka, unless `start` says otherwise.

The reasons are `form_not_xml`, `form_too_large`, `form_too_deep`, `form_has_doctype`, `form_incomplete`, `form_expression`, `form_function_missing`, `form_pattern`, `form_cycle`, `form_file_missing`, `form_file_unreadable`, `form_duplicate_question` and `form_unusable`.

### A case

`name`, `steps`, and if needed:

- `only`: `["web"]` or `["android"]`, for what does not hold everywhere. Say why in `web-gaps.md` or `differences.md`.
- `start`: how the record is opened. `mode` (`new`, `edit` or `view`), `now`, `zone` (the time zone of the device, such as `Europe/London`; since 26 December 2026), `language`, `user` (`name`, `email`, `phone`), `device`, `prefill` (field: answer), `location` (`lat lon alt acc`, for places taken in the background), `lastSaved` (XML of the last finished record), `record` (XML of the record to change or look at).

### A step

One object can hold several of these. They are carried out in this order, and the checks come last.

| Key | What happens |
|---|---|
| `now` | The clock jumps to this time, and stands still there (since 1 January 2027). |
| `set` | Gives answers: *path*: *answer*. `null` takes the answer out. |
| `refuse` | Tries to give answers that must not be taken; the earlier answer must stay. |
| `file` | Answers with a small file of this media type; `null` takes it out. |
| `next` | Presses Next. The outcome must be `moved`, `problems` (something on the page is not right) or `add_another` (the last entry of a repeat is done). `leave` names the repeat to which "no more entries" is answered. |
| `back` | Goes back; `false` when that must not be possible. |
| `go` | Goes to a question, a group, an entry or a repeat by its path, or to `end`. |
| `add` | Adds an entry to the repeat at this path, at the end or after the entry in `after`. |
| `remove` | Takes out the entry at this path. `undo: true` puts back the one last taken out. |
| `language` | Changes the language of the form. |
| `lists` | Newer files have come for the form, written like `files` above. The next `reopen` or `edit` opens the form with them (since 26 December 2026). |
| `reopen` | Keeps the record as a draft, closes it and opens the draft. |
| `finalise` | Finishes the record: `ok`, or `problems` when it must be held back. |
| `edit` | Opens the record that was just finished to change it. |

| Check | What must be true |
|---|---|
| `page` | The page that is open: the path of its question, group, entry or repeat; `end` for the end of the form. |
| `pages` | All pages that apply now, in order. |
| `problems` | Everything wrong in the form now: *path*: `required` or `constraint`. |
| `expect` | *path*: what is seen there (below). |
| `record` | *path*: text in the finished record. `@name` for an attribute, `null` when there is no such element, `""` when it is empty. |
| `xml` | The whole finished record. Prefixes, comments and the order of attributes do not matter; `*` stands for any text without markup. |

`expect` can hold `value`, `relevant`, `required`, `readonly`, `label`, `hint`, `guidance`, `choices` (values), `mixed` (since 1 January 2027: the `choices` are there in an order of chance; `anew` is one that this case has not seen yet, `as before` is that of the last look), `choiceLabels`, `gone` (those of the choices that are offered although they are no longer in the list; since 26 December 2026), `problem` (`required`, `constraint` or `null`), `message` (the form's words for the problem), `shown` (whether the person has been told), `image`, `bigImage` (the larger picture), `audio` and `video` (names of files; all but the first since 1 January 2027) and `entries` (of a repeat). Texts are compared without their formatting.

### Paths and answers

Paths are written as in the ODK format, with positions in repeats: `/data/hh[2]/name`. A repeat as a whole is `/data/hh`; its second entry is `/data/hh[2]`.

Answers are written as they stand in a record: `2026-12-26`, `14:05:00`, `2026-12-26T14:05:00.000+06:00`, `23.7 90.4 0 5` for a place, `a b` for several choices or a ranking, `OK` for an acknowledgement. Where a text cannot be known beforehand, an object with a pattern takes its place: `{ "matches": "uuid:[0-9a-f-]{36}" }`. The pattern must fit the whole text.

## Pages

The pages follow ODK Collect. Every question and note has its own page. A group with the appearance `field-list` is one page, with everything in it, also repeats. A repeat begins with an overview of its entries, and then the pages of each entry follow. After the last page of the last entry, Next asks whether to add another one, unless the form fixes the number.

## Running them

In the browser, from `web/`:

```sh
npx vitest run tests/unit/engine/conformance.test.ts
```

The form engine needs a real browser, which Playwright starts: install it once with `npx playwright install chromium`. `ENGINE_BROWSER=firefox` or `webkit` runs the same tests in another one. The runner is `web/tests/unit/engine/harness.ts`; the format in TypeScript is `format.ts` beside it.

A new form is written as an XLSForm and converted with pyxform. Put the two licence lines at its top. Where a case is about what a function gives, find out what JavaRosa gives before writing down what is expected; `dates.json` and `patterns.json` (in both time zones), `triggers.json`, `choice-names.json`, `first-answers.json`, `full-paths.json`, `nested.json`, `refusal.json` and `dropped.json` were compared with JavaRosa 7.0.0 on 26 December 2026, `applies.json`, `not-asked.json`, `decimals.json`, `corrected.json` and `ranking.json` on 27 December 2026, `codes.json`, `grouped.json`, `indexed.json`, `only-once.json`, `people.json`, `tools.json`, `totals.json`, `untemplated.json` and `words.json` on 31 December 2026, up to the step that puts an entry back. `helpers.json` was compared on the same day with the paths written as they are meant, because JavaRosa stops at those that pyxform writes; so it does at those of `roster.json`, which was run with both apps only. The last case of `patterns.json` is a rule of our own (`contracts/xform-profile.md`, section 3).
