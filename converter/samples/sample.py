# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""How a sample form is written down, and how it becomes a spreadsheet.

A sheet is a text table: the first line holds the headers, "|" separates the cells, an empty line is
an empty row. All people, places and organisations in the samples are invented.
"""

from dataclasses import dataclass, field
from io import BytesIO
from typing import Any

from openpyxl import Workbook

SETTINGS = "form_title | form_id | version\n{title} | {id} | 2026010101"


@dataclass(frozen=True)
class Sample:
    """One sample spreadsheet and what the converter must make of it."""

    name: str
    sheets: dict[str, str]
    title: str = ""
    # Cells that are not text: "survey!C5": value, or (value, number format).
    cells: dict[str, Any] = field(default_factory=dict)
    merged: dict[str, str] = field(default_factory=dict)
    # Problems, as "code" or "code@sheet!cell"; empty for a form that converts.
    problems: tuple[str, ...] = ()
    # Warnings and hints that must be among those given.
    warnings: tuple[str, ...] = ()
    changes: tuple[str, ...] = ()
    dialect: str = "odk"
    # For Kobo and SurveyCTO samples: the same form as a person would write it for ODK.
    twin: dict[str, str] | None = None
    files: tuple[str, ...] = ()


def with_settings(sample: Sample, sheets: dict[str, str]) -> dict[str, str]:
    """Give a form a title, an ID and a version unless the sample brings its own settings."""
    if any(name.lower() == "settings" for name in sheets):
        return sheets
    title = sample.title or sample.name.replace("_", " ").capitalize()
    return {**sheets, "settings": SETTINGS.format(title=title, id=sample.name)}


def table(text: str) -> list[list[str | None]]:
    """The rows of a text table; None stands for an empty cell."""
    rows = []
    for line in text.strip("\n").split("\n"):
        cells = [cell.strip().replace("\\n", "\n").replace("\\p", "|") for cell in line.split("|")]
        rows.append([cell or None for cell in cells])
    return rows


def spreadsheet(sample: Sample, sheets: dict[str, str] | None = None) -> bytes:
    """The sample as an .xlsx file, written with openpyxl so that our own writer is not involved."""
    book = Workbook()
    book.remove(book.active)
    sheets = sheets or (sample.sheets if sample.problems else with_settings(sample, sample.sheets))
    for name, text in sheets.items():
        sheet = book.create_sheet(name)
        for number, row in enumerate(table(text), start=1):
            for column, value in enumerate(row, start=1):
                if value is not None:
                    cell = sheet.cell(number, column)
                    cell.value = value
                    # Text that starts with "=" is a formula only where a sample asks for one.
                    cell.data_type = "s"
        if name in sample.merged:
            sheet.merge_cells(sample.merged[name])
    for place, value in sample.cells.items():
        name, _, reference = place.partition("!")
        value, number_format = value if isinstance(value, tuple) else (value, None)
        cell = book[name][reference]
        cell.value = value
        if number_format:
            cell.number_format = number_format
    target = BytesIO()
    book.save(target)
    return target.getvalue()
