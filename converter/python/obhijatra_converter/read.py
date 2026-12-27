# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Reads an .xlsx file into the workbook model without losing what the person typed."""

import datetime
import warnings
import zipfile
import zlib
from io import BytesIO
from typing import Any
from xml.etree.ElementTree import ParseError

from defusedxml.common import DefusedXmlException
from openpyxl.reader.excel import ExcelReader
from openpyxl.styles.numbers import BUILTIN_FORMATS
from openpyxl.utils.datetime import to_excel
from openpyxl.utils.exceptions import InvalidFileException
from openpyxl.worksheet._reader import FORMULA_TAG, WorkSheetParser
from pyxform.xls2json_backends import is_empty, xlsx_value_to_str

from . import limits, numfmt
from .model import SCHEMA, Cell, assign_roles
from .report import ConverterError

_OLE_FILE = b"\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"
_ZIP_FILE = b"PK\x03\x04"
_PASSWORD_MARK = "EncryptedPackage".encode("utf-16-le")


def read_workbook(data: bytes, file_name: str | None = None) -> dict[str, Any]:
    """
    Read a spreadsheet file.

    :raises ConverterError: when the file is not a spreadsheet we read, is damaged or is too large.
    """
    _check_container(data, file_name)
    reader = None
    try:
        with warnings.catch_warnings():
            # openpyxl warns about charts and rules it does not know; they do not matter to a form.
            warnings.simplefilter("ignore")
            reader = ExcelReader(BytesIO(data), read_only=True, data_only=True, keep_links=False)
            reader.read()
            workbook = _workbook(reader.wb, file_name)
    except (
        zipfile.BadZipFile,
        InvalidFileException,
        ParseError,
        DefusedXmlException,
        KeyError,
        IndexError,
        ValueError,
        TypeError,
        AttributeError,
        EOFError,
        OSError,
        NotImplementedError,
        zlib.error,
    ) as failure:
        # A damaged file fails in as many ways as there are libraries underneath.
        raise ConverterError("file_damaged", original=f"{type(failure).__name__}: {failure}") from failure
    finally:
        if reader is not None:
            reader.archive.close()
    return workbook


def _check_container(data: bytes, file_name: str | None) -> None:
    if not data:
        raise ConverterError("file_empty")
    if len(data) > limits.MAX_FILE_BYTES:
        raise ConverterError("file_too_large", megabytes=limits.MAX_FILE_BYTES // (1024 * 1024))
    if data.startswith(_OLE_FILE):
        # Both an old .xls file and a password-protected .xlsx file are wrapped like this.
        raise ConverterError("file_password" if _PASSWORD_MARK in data else "file_is_xls")
    if not data.startswith(_ZIP_FILE):
        name = (file_name or "").lower()
        raise ConverterError("file_is_csv" if name.endswith((".csv", ".tsv", ".txt")) else "file_not_xlsx")
    try:
        with zipfile.ZipFile(BytesIO(data)) as archive:
            entries = archive.infolist()
    except (zipfile.BadZipFile, ValueError, NotImplementedError) as failure:
        raise ConverterError("file_damaged", original=str(failure)) from failure
    names = {entry.filename.lower() for entry in entries}
    if "xl/workbook.bin" in names:
        raise ConverterError("file_is_xlsb")
    if "content.xml" in names and "mimetype" in names:
        raise ConverterError("file_is_ods")
    if "[content_types].xml" not in names or not any(name.startswith("xl/") for name in names):
        raise ConverterError("file_not_xlsx")
    if len(entries) > limits.MAX_ENTRIES or sum(e.file_size for e in entries) > limits.MAX_UNPACKED_BYTES:
        raise ConverterError("file_unpacks_too_large")


def _workbook(source: Any, file_name: str | None) -> dict[str, Any]:
    if len(source.worksheets) > limits.MAX_SHEETS:
        raise ConverterError("file_too_many_sheets", limit=limits.MAX_SHEETS)
    workbook: dict[str, Any] = {"schema": SCHEMA}
    if file_name:
        workbook["fileName"] = file_name
    formats = _Formats(source)
    budget = [limits.MAX_CELLS]
    workbook["sheets"] = [_sheet(sheet, formats, budget) for sheet in source.worksheets]
    if not workbook["sheets"]:
        raise ConverterError("file_not_xlsx")
    assign_roles(workbook["sheets"])
    return workbook


class _Formats:
    """The number format behind each cell style number."""

    def __init__(self, source: Any) -> None:
        self._styles = source._cell_styles
        self._own = source._number_formats

    def of(self, style: int) -> str:
        number = self._styles[style].numFmtId if style < len(self._styles) else 0
        if number < 164:
            return BUILTIN_FORMATS.get(number, "General")
        return self._own[number - 164] if number - 164 < len(self._own) else "General"


class _Parser(WorkSheetParser):
    """openpyxl's reader, which returns a formula or its result; this one keeps both."""

    def parse_cell(self, element: Any) -> dict[str, Any]:
        cell = super().parse_cell(element)
        if element.find(FORMULA_TAG) is not None:
            formula = self.parse_formula(element)
            # An array formula or a data table is an object; its text is inside.
            cell["formula"] = formula if isinstance(formula, str) else getattr(formula, "text", None) or "="
        return cell


def _sheet(source: Any, formats: _Formats, budget: list[int]) -> dict[str, Any]:
    book = source.parent
    grid: list[list[Cell]] = []
    with source._get_source() as stream:
        parser = _Parser(
            stream,
            source._shared_strings,
            data_only=True,
            epoch=book.epoch,
            date_formats=book._date_formats,
            timedelta_formats=book._timedelta_formats,
        )
        for number, cells in parser.parse():
            row = _row(cells, formats, source.title)
            if not row:
                continue
            budget[0] -= len(cells)
            if number > limits.MAX_ROWS + 1 or budget[0] < 0:
                raise ConverterError("file_too_many_rows", {"sheet": source.title}, limit=limits.MAX_ROWS)
            grid.extend([] for _ in range(number - 1 - len(grid)))
            # A file may name one row twice; the last one counts, as in openpyxl.
            if number - 1 < len(grid):
                grid[number - 1] = row
            else:
                grid.append(row)
    return _finish(source, parser, grid)


def _row(cells: list[dict[str, Any]], formats: _Formats, title: str) -> list[Cell]:
    row: list[Cell] = []
    for item in cells:
        cell = _cell(item, formats)
        if cell is None:
            continue
        index = item["column"] - 1
        if index >= limits.MAX_COLUMNS:
            raise ConverterError("file_too_many_columns", {"sheet": title}, limit=limits.MAX_COLUMNS)
        row.extend([None] * (index + 1 - len(row)))
        row[index] = cell
    return row


def _cell(item: dict[str, Any], formats: _Formats) -> Cell:
    value, formula = item["value"], item.get("formula")
    if value is None or value == "":
        # A formula whose result was never saved reads as empty; keep it so that we can say so.
        return {"t": "text", "v": "", "f": formula} if formula else None
    kind = item["data_type"]
    if kind == "s":
        text = str(value)[: limits.MAX_CELL_TEXT]
        return {"t": "text", "v": text, "f": formula} if formula else text
    cell: dict[str, Any] = {"t": "error" if kind == "e" else "text", "v": xlsx_value_to_str(value)}
    number_format = formats.of(item["style_id"])
    shown: str | None = None
    if isinstance(value, bool):
        cell["t"] = "boolean"
    elif isinstance(value, int | float):
        cell["t"] = "number"
        shown = numfmt.shown_number(value, number_format)
    elif isinstance(value, datetime.date | datetime.time | datetime.timedelta):
        cell["t"] = "date"
        cell["n"] = to_excel(value)
        shown = numfmt.shown_date(value, number_format)
    if shown is not None and shown != cell["v"]:
        cell["shown"] = shown
    if cell["t"] in ("number", "date") and number_format != "General":
        cell["fmt"] = number_format
    if formula:
        cell["f"] = formula
    return cell


def _finish(source: Any, parser: _Parser, grid: list[list[Cell]]) -> dict[str, Any]:
    while grid and all(is_empty(_plain(cell)) and not _is_formula(cell) for cell in grid[-1]):
        grid.pop()
    width = max((len(row) for row in grid), default=0)
    header = grid[0] if grid else []
    hidden_columns = _hidden_columns(parser, width)
    columns: list[dict[str, Any]] = []
    for index in range(width):
        column: dict[str, Any] = {"header": header[index] if index < len(header) else None}
        if index in hidden_columns:
            column["hidden"] = True
        columns.append(column)
    rows: list[dict[str, Any]] = []
    for number, cells in enumerate(grid[1:], start=2):
        row: dict[str, Any] = {"cells": cells}
        if parser.row_dimensions.get(str(number), {}).get("hidden") in ("1", "true"):
            row["hidden"] = True
        rows.append(row)
    sheet: dict[str, Any] = {"name": source.title, "role": "other"}
    if source.sheet_state != "visible":
        sheet["hidden"] = True
    sheet["columns"] = columns
    sheet["rows"] = rows
    if parser.merged_cells:
        sheet["merged"] = [str(merged.ref) for merged in parser.merged_cells.mergeCell]
    return sheet


def _plain(cell: Cell) -> str | None:
    return cell["v"] if isinstance(cell, dict) else cell


def _is_formula(cell: Cell) -> bool:
    return isinstance(cell, dict) and "f" in cell


def _hidden_columns(parser: _Parser, width: int) -> set[int]:
    hidden: set[int] = set()
    for dimension in parser.column_dimensions.values():
        if dimension.get("hidden") in ("1", "true"):
            first, last = int(dimension["min"]), int(dimension.get("max", dimension["min"]))
            hidden.update(range(first - 1, min(last, width)))
    return hidden
