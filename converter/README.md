<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# converter/

Turns a spreadsheet form (XLSForm) into an XForm, in the browser of the person who designs the form. The spreadsheet never leaves that computer until the person adds the form to a project.

The conversion is done by [pyxform](https://github.com/XLSForm/pyxform), the converter of the ODK project, which runs unchanged in [Pyodide](https://pyodide.org): Python for the browser. Our own code around it reads and writes spreadsheets, translates the spellings of KoboToolbox and SurveyCTO, looks for mistakes, and says what is wrong in plain English or Bangla, with the cell.

## What is where

| Path | What it is |
|---|---|
| `python/obhijatra_converter/` | Our Python code that runs in the browser |
| `python/pack.py`, `python/templates.py` | Used while building: packs the code, makes the spreadsheets for beginners |
| `python/examples.py` | Used while building: a small working form for every type of question, for the guide of the website (`examples.json`) and the spreadsheet `question-types.xlsx` |
| `bundle.json` | The exact versions, sources, licences and SHA-256 fingerprints of everything that is not ours |
| `build.mjs` | Fetches those files, checks them and writes `web/public/tools/converter-<hash>/` |
| `samples/` | Our own sample forms, and in `golden/` what plain pyxform makes of them |
| `tests/` | The Python tests |
| `workbook-model.md` | The JSON form of a spreadsheet, which the form builder edits too |
| `../web/src/converter/` | The TypeScript side: the web worker and the class `XlsFormConverter` |
| `../strings/converter.*.json` | All wording. The Bangla is a draft until a named person has approved it |

## Build

```
cd web
npm run converter                # or: node ../converter/build.mjs --force
```

The first build downloads five Python packages (6.4 MB) from PyPI into `converter/.cache/`; Pyodide comes with `npm ci`. A file whose fingerprint differs from `bundle.json` stops the build. The same sources always give the same bytes, and the name of the folder changes only when they do, so browsers may keep the files for a year. Nothing is fetched from elsewhere when the website runs.

To take a new version of pyxform: change its entry in `bundle.json`, install it in the Python for testing (below), make the golden files again, and read what changed in them.

## Use

```ts
import { XlsFormConverter, describe } from '@/converter';

const converter = new XlsFormConverter();
void converter.load(({ phase, loaded, total }) => …);   // optional: start before it is needed
const result = await converter.convert(file, { files: ['map.png'], previousVersion: '2026122601' });
if (result.ok) upload(result.xform, result.itemsets);
for (const problem of [...result.problems, ...result.warnings]) show(describe(problem));
```

- `convert` takes an .xlsx file or a workbook. A form with mistakes gives `ok: false` and problems; it never throws for them. `load` and `convert` throw `ConverterLoadError` when the converter itself cannot start.
- Only problems of severity `error` stop a form. Warnings and hints never do.
- `changes` lists everything that was filled in, translated, left out or refused.
- A form without an ID gets one from the name of the file. A form without a version gets the date and a number, such as 2026122601, and always a higher one than `previousVersion`.
- `readWorkbook` and `writeWorkbook` go from file to workbook and back. `templateURL` gives the address of a spreadsheet for beginners.

One form may take 60 seconds and Python may use 512 MB. A worker that needs more, or that crashes, is replaced, and the next form works again.

## Same result as pyxform

For a form written for ODK the XForm is the one that pyxform gives, apart from an ID or a version that we filled in and from letters that can be typed in two ways: all text is brought into the one form in which the server keeps every form ([xform-profile.md](../contracts/xform-profile.md), section 3), so the Bangla য় is the same letter whether it was typed as one sign or as two. The workbook keeps what was typed. The tests compare every sample, and copies of the samples with random damage, with the output of a plain pyxform. `RANDOM_FORMS=20000 RANDOM_SEED=2` in front of the command for the Python tests tries more damage.

Two slips are repaired instead, and listed in `changes`: `label:Bangla` with one colon beside a column with two, which pyxform drops without a word, and a line break inside `indexed-repeat()`, over which it fails.

We refuse some forms that pyxform lets through, because no ODK app can open them or because they lose data without a word: questions that wait for each other's answers (a calculation with a trigger waits for none), functions that do not exist, names with letters that common XML readers refuse (emoji, but also the Bangla ৎ), columns with a language that cannot have one, groups more than 50 deep, a row of a shared list that pyxform leaves out, because it names an answer from a repeat further inside. The sample forms in `samples/broken_forms.py` show each of them.

## Other spreadsheets

The converter finds out for which program a spreadsheet was written, or is told with the option `dialect`. A feature is translated only when the ODK form gives the same answers. When leaving it out would change answers, the form is refused; otherwise the feature is left out. Either way it is in `changes`, with the cell.

**KoboToolbox**

| In the spreadsheet | Becomes |
|---|---|
| `begin_score`, `begin_rank`, `begin_kobomatrix` | Groups of plain questions, with the names that Kobo's help pages give |
| `$autoname`, `$kuid`, `kuid`, `tags`, `hxl`, `kobo--…` | Left out of the form; kept in the workbook |
| `label:Bangla` with one colon, `media::image` | Read like `label::Bangla` and `image` |

**SurveyCTO**

| In the spreadsheet | Becomes |
|---|---|
| `text audit` | `audit` |
| `calculate_here` | `calculate`; refused when the formula uses the clock or chance |
| `geopoint` with `background`, `accuracy_threshold` | `start-geopoint` at the start of a form, `capture-accuracy` |
| `count-if`, `sum-if`, `min-if`, `max-if`, `join-if`, `index`, `choice-label`, `item-at`, `item-present`, `count-items`, `distance-between`, `short-geopoint`, `empty`, `lower`, `upper`, `linebreak`, `username` | The same in ODK's functions, where that is exact |
| `numbers_phone`, `numbers_decimal`, `show_formatted`, `month`, `likert-min`, `likert-mid`, `compact-N`, `quickcompact-N`, `randomized` | The nearest ODK appearance or parameter; `numbers-phone` and `numbers-decimal` beside `numbers` for the keys of a telephone and for a decimal point |
| `search()` | Kept; only some phone apps know it |
| `publishable`, `minimum_seconds`, `note`, `response_note`, custom appearances | Left out |
| `audio audit`, `speed violations …`, `sensor_…`, `comments`, `caseid` | Left out; refused when a formula uses their answer |
| `enumerator`, `hash()`, `rank-index()`, `duration()`, `format-number()`, `phone-call-log()` and other functions without an equal | Refused |

## Limits

- .xls files (Excel 2003 and older) are refused with advice to save them as .xlsx: pyxform no longer reads them.
- The names inside a Kobo matrix follow Kobo's help pages. A server of KoboToolbox may name them in another way.
- Datasets of SurveyCTO, among them case lists, are files on a server and not part of a form.
- The oldest browsers that Pyodide supports are Chrome and Edge 119, Firefox 124 and Safari 17.4. The rest of the website works in older ones too: [`docs/guides/browsers.md`](../docs/guides/browsers.md). In a browser that is too old, `load` fails with the code `browser`.
- ODK Validate is not part of it, because that is a Java program. Our tests open every sample in ODK's web engine instead.

## Test

```
cd web
npx vitest run tests/unit/converter          # all of it in Node, with the Python of the browser
npm run e2e:converter                        # in Chromium, with the server's security rules
```

The Python tests also run in a plain Python 3.12 or newer. The packages that the build has checked are in `.cache`:

```
python3 -m venv converter/.venv
converter/.venv/bin/pip install --no-index --no-deps converter/.cache/*.whl
converter/.venv/bin/python -m unittest discover -s converter/tests -t converter
cd converter && .venv/bin/python -m samples.make --check     # are the golden files up to date?
```
