# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""The workbook model: every sheet, column and cell of a spreadsheet as plain JSON.

converter/workbook-model.md describes it. The website's form builder edits the same model, so the
names here and in web/src/converter/types.ts must stay the same.
"""

from typing import Any

SCHEMA = "obhijatra-workbook/1"
FORM_SHEETS = ("survey", "choices", "settings", "external_choices", "entities")
OTHER = "other"
Cell = str | dict[str, Any] | None


def cell_text(cell: Cell) -> str:
    """The text of a cell as the converter reads it ("" when the cell is empty)."""
    if cell is None:
        return ""
    if isinstance(cell, str):
        return cell
    return cell["v"]


def cell_shown(cell: Cell) -> str:
    """The text of a cell as a spreadsheet program shows it."""
    if isinstance(cell, dict):
        return cell.get("shown", cell["v"])
    return cell or ""


def column_letters(index: int) -> str:
    """0 is A, 25 is Z, 26 is AA."""
    letters = ""
    index += 1
    while index:
        index, rest = divmod(index - 1, 26)
        letters = chr(65 + rest) + letters
    return letters


def cell_name(column: int, row: int) -> str:
    """The name of a cell, such as C12, from a column counted from 0 and a row counted from 1."""
    return f"{column_letters(column)}{row}"


def assign_roles(sheets: list[dict[str, Any]]) -> None:
    """
    Say which part of the form each sheet is.

    The rule is pyxform's: the lower-cased name decides, and a workbook with one sheet of any other
    name is taken to be the survey.
    """
    for sheet in sheets:
        name = sheet["name"].lower()
        sheet["role"] = name if name in FORM_SHEETS else OTHER
    if len(sheets) == 1 and sheets[0]["role"] == OTHER:
        sheets[0]["role"] = "survey"


def sheet_with_role(workbook: dict[str, Any], role: str) -> dict[str, Any] | None:
    return next((s for s in workbook["sheets"] if s["role"] == role), None)
