<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# The workbook model

A form is written as a spreadsheet. Inside Obhijatra that spreadsheet is one JSON document, the workbook. The converter reads a file into it, converts it, and writes it back as a file. The form builder edits the same document.

The workbook keeps everything a person typed, also what the form does not use: notes, extra columns, extra sheets. Reading a file, writing it and reading it again gives the same document.

The types are in [`web/src/converter/types.ts`](../web/src/converter/types.ts). The Python side uses the same names ([`model.py`](python/obhijatra_converter/model.py)).

## Example

```json
{
    "schema": "obhijatra-workbook/1",
    "fileName": "Household visit.xlsx",
    "sheets": [
        {
            "name": "survey",
            "role": "survey",
            "columns": [{ "header": "type" }, { "header": "name" }, { "header": "label::English (en)" }, { "header": "my notes", "hidden": true }],
            "rows": [
                { "cells": ["text", "full_name", "What is your name?"] },
                { "cells": [] },
                { "cells": ["integer", "age", "How old are you?", "ask Rina"], "hidden": true }
            ],
            "merged": ["C9:C12"]
        }
    ]
}
```

## Sheets

| Name | Meaning |
|---|---|
| `name` | As on the tab. At most 31 characters, without `[ ] : * ? / \`, and different from the other names (capital letters do not count) |
| `role` | `survey`, `choices`, `settings`, `external_choices`, `entities` or `other`. It follows from the name; the converter sets it again whenever it gets a workbook. A file with a single sheet of any name is a survey |
| `hidden` | `true` when the tab is hidden. The form uses the sheet all the same |
| `columns` | Row 1 of the sheet, from left to right |
| `rows` | The rows below it: `rows[0]` is row 2 of the spreadsheet |
| `merged` | Merged cells as Excel names them |

The order of sheets, columns and rows is the order in the file. An empty column in between has the header `null`; an empty row has no cells. Rows and columns after the last cell with content are left out.

## Cells

`cells[i]` belongs to `columns[i]`. Empty cells at the end of a row are left out, so `cells` can be shorter than `columns`.

| Written as | For |
|---|---|
| `null` | An empty cell |
| `"text"` | Text, exactly as typed: spaces at the ends, non-breaking spaces and curly quotes stay |
| `{ "t": …, "v": … }` | Everything else, and text that comes from a formula |

In a cell with a type:

| Name | Meaning |
|---|---|
| `t` | `text`, `number`, `boolean`, `date` or `error` |
| `v` | The text the form gets. This is what pyxform makes of the cell: `1` for the number 1.0, `TRUE`, `2026-12-06 00:00:00` |
| `shown` | What the person sees in Excel, when that is something else: `45%` where the form gets `0.45`. Missing when Excel's number format is one we do not know |
| `n` | For dates and times: Excel's own number |
| `fmt` | Excel's number format, unless it is `General` |
| `f` | The formula with its `=`. `v` then holds the last saved result; it is empty when no program ever worked it out |

An editor should write plain strings. A string is always what the form gets, so `"1.0"`, `"007"` and `"2026-12-06"` arrive unchanged. Replacing a cell that has a type with a string is how the difference between `shown` and `v` is resolved.

## Which cell a message means

Messages name a place: `sheet`, `row` counted as in the spreadsheet (row 1 has the headers), `column` as the text of the header, and `cell` such as `C12`. From there to the model:

```
sheet = workbook.sheets.find((s) => s.name === at.sheet)
cells = at.row === 1 ? sheet.columns : sheet.rows[at.row - 2].cells
```

A message without a row is about the sheet or a column; one without a place is about the whole form, such as a missing version.

## What is not kept

Colours, fonts, column widths, comments, drop-down lists, pictures, charts and macros. Our files get a plain look of their own: bold headers that stay in view, and columns as wide as their text.

## Limits

They are in [`limits.py`](python/obhijatra_converter/limits.py): 20 MB for a file and 120 MB unpacked, 100 sheets, 1,000 columns and 100,000 rows a sheet, 2 million cells in all, 32,767 characters in a cell. A workbook that breaks a rule is refused with the code `workbook_invalid`, or with the code of the limit.

## Changes to this format

`schema` names the version. A change that an older reader would misunderstand gets a new number.
