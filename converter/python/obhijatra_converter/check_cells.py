# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Checks of single cells: what Excel did to them, and what the sheet hides."""

from typing import Any

from openpyxl.utils.cell import range_boundaries

from .model import sheet_with_role
from .report import Report, place
from .source import Column, Source, Table


def check_cells(workbook: dict[str, Any], source: Source, report: Report) -> None:
    for role, table in source.tables.items():
        sheet = sheet_with_role(workbook, role)
        if sheet is None:
            continue
        if sheet.get("hidden"):
            report.hint("sheet_hidden", table.at(), sheet=table.sheet)
        _check_hidden_rows(sheet, table, report)
        by_index = {c.index: c for c in table.columns.values() if c.index is not None}
        for number, row in enumerate(sheet["rows"], start=2):
            for index, cell in enumerate(row["cells"]):
                if isinstance(cell, dict) and index in by_index:
                    _check_cell(cell, table, number, by_index[index], report)
        for merged in sheet.get("merged", []):
            if _covers_rows(merged, set(by_index)):
                report.warning("cells_merged", place(table.sheet), range=merged)


def _check_hidden_rows(sheet: dict[str, Any], table: Table, report: Report) -> None:
    hidden = [n for n, r in enumerate(sheet["rows"], start=2) if r.get("hidden") and any(r["cells"])]
    if hidden:
        report.hint("rows_hidden", place(table.sheet, hidden[0]), count=len(hidden))


def _check_cell(cell: dict[str, Any], table: Table, number: int, column: Column, report: Report) -> None:
    at = place(table.sheet, number, column.index, column.header)
    value, shown = cell["v"], cell.get("shown", "")
    if cell["t"] == "error":
        report.error("cell_error", at, value=value)
    elif not value and "f" in cell:
        report.warning("formula_without_result", at)
    elif cell["t"] == "date":
        report.warning("cell_is_date", at, shown=shown or value, value=value)
    elif cell["t"] == "number" and shown and _differs(value, shown):
        report.warning("cell_shown_differently", at, shown=shown, value=value)


def _differs(value: str, shown: str) -> bool:
    """1,234 for 1234 is only a way of writing; 45% for 0.45 and 007 for 7 are not."""
    if "E" in shown:
        return False
    return shown.replace(",", "").replace(" ", "") != value


def _covers_rows(merged: str, columns: set[int]) -> bool:
    """Does a merged range go over more than one row of a column that the form uses?"""
    try:
        first_column, first_row, last_column, last_row = range_boundaries(merged)
    except (TypeError, ValueError):
        return False
    if not all((first_column, first_row, last_column, last_row)) or first_row == last_row:
        return False
    return any(first_column - 1 <= c < last_column for c in columns)
