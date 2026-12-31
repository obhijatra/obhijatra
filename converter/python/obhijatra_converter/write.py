# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Writes the workbook model as an .xlsx file.

Written by hand rather than with openpyxl because openpyxl drops the saved result of a formula, and
a form whose choices are formulas would then read as empty. The same model always gives the same
bytes, so two versions of a form can be compared.
"""

import re
import zipfile
from io import BytesIO
from typing import Any
from xml.sax.saxutils import escape, quoteattr

from openpyxl.styles.numbers import BUILTIN_FORMATS_REVERSE

from . import limits
from .model import FORM_SHEETS, SCHEMA, Cell, assign_roles, cell_name, cell_shown
from .report import ConverterError

_MAIN = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
_RELATIONS = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
_PACKAGE = "http://schemas.openxmlformats.org/package/2006"
_TYPES = "application/vnd.openxmlformats-officedocument.spreadsheetml"
_DECLARATION = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>\n'
# XML 1.0 has no way to write these, and neither has Excel.
_FORBIDDEN = re.compile("[\x00-\x08\x0b\x0c\x0e-\x1f\ufffe\uffff\ud800-\udfff]")
_LOOKS_ESCAPED = re.compile(r"_(?=x[0-9A-Fa-f]{4}_)")
_BAD_SHEET_NAME = re.compile(r"[\[\]:*?/\\]")
_NUMBER = re.compile(r"-?\d+(\.\d+)?([eE][+-]?\d+)?")
_RANGE = re.compile(r"[A-Z]{1,3}[1-9]\d{0,6}(:[A-Z]{1,3}[1-9]\d{0,6})?")
_CELL_KINDS = ("text", "number", "boolean", "date", "error")
_ERRORS = ("#NULL!", "#DIV/0!", "#VALUE!", "#REF!", "#NAME?", "#NUM!", "#N/A")
_FIXED_STYLES = 2
_HEADER_STYLE = 1


def check_workbook(workbook: Any) -> dict[str, Any]:
    """
    Check a workbook model that did not come from read_workbook, and give every sheet its role.

    :raises ConverterError: when it does not have the shape of converter/workbook-model.md.
    """
    if not isinstance(workbook, dict) or workbook.get("schema") != SCHEMA:
        raise ConverterError("workbook_invalid", reason="schema")
    sheets = workbook.get("sheets")
    if not isinstance(sheets, list) or not 0 < len(sheets) <= limits.MAX_SHEETS:
        raise ConverterError("workbook_invalid", reason="sheets")
    names: set[str] = set()
    budget = limits.MAX_CELLS
    for sheet in sheets:
        name = _check_sheet_name(sheet, names)
        columns, rows = sheet.get("columns"), sheet.get("rows")
        if not isinstance(columns, list) or not isinstance(rows, list):
            raise ConverterError("workbook_invalid", reason=name)
        if len(columns) > limits.MAX_COLUMNS:
            raise ConverterError("file_too_many_columns", {"sheet": name}, limit=limits.MAX_COLUMNS)
        for line in (*columns, *rows):
            if not isinstance(line, dict):
                raise ConverterError("workbook_invalid", reason=name)
            cells = line.get("cells") if "cells" in line else [line.get("header")]
            if not isinstance(cells, list) or len(cells) > limits.MAX_COLUMNS or not all(map(_is_cell, cells)):
                raise ConverterError("workbook_invalid", reason=name)
            budget -= len(cells)
        if len(rows) > limits.MAX_ROWS or budget < 0:
            raise ConverterError("file_too_many_rows", {"sheet": name}, limit=limits.MAX_ROWS)
    assign_roles(sheets)
    return workbook


def write_workbook(workbook: dict[str, Any]) -> bytes:
    """Write a checked workbook model as the bytes of an .xlsx file."""
    strings = _Strings()
    styles = _Styles()
    sheets = workbook["sheets"]
    parts = {f"xl/worksheets/sheet{n}.xml": _sheet(s, strings, styles) for n, s in enumerate(sheets, 1)}
    overrides = [("/xl/workbook.xml", "sheet.main+xml"), ("/xl/styles.xml", "styles+xml")]
    overrides += [("/xl/sharedStrings.xml", "sharedStrings+xml")]
    overrides += [(f"/{name}", "worksheet+xml") for name in parts]
    files = {
        "[Content_Types].xml": f'<Types xmlns="{_PACKAGE}/content-types">'
        '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>'
        '<Default Extension="xml" ContentType="application/xml"/>'
        + "".join(f'<Override PartName="{n}" ContentType="{_TYPES}.{t}"/>' for n, t in overrides)
        + "</Types>",
        "_rels/.rels": _relations([("officeDocument", "xl/workbook.xml")]),
        "xl/workbook.xml": _workbook_part(sheets),
        "xl/_rels/workbook.xml.rels": _relations(
            [
                *(("worksheet", f"worksheets/sheet{n}.xml") for n in range(1, len(sheets) + 1)),
                ("styles", "styles.xml"),
                ("sharedStrings", "sharedStrings.xml"),
            ]
        ),
        "xl/styles.xml": styles.part(),
        "xl/sharedStrings.xml": strings.part(),
        **parts,
    }
    return pack({name: (_DECLARATION + text).encode() for name, text in files.items()})


def pack(files: dict[str, bytes]) -> bytes:
    """A zip file whose bytes depend only on its content: no clock, no user name."""
    target = BytesIO()
    with zipfile.ZipFile(target, "w", zipfile.ZIP_DEFLATED) as archive:
        for name, content in files.items():
            entry = zipfile.ZipInfo(name, (1980, 1, 1, 0, 0, 0))
            entry.compress_type = zipfile.ZIP_DEFLATED
            entry.external_attr = 0o644 << 16
            archive.writestr(entry, content)
    return target.getvalue()


def _check_sheet_name(sheet: Any, names: set[str]) -> str:
    name = sheet.get("name") if isinstance(sheet, dict) else None
    if not isinstance(name, str):
        raise ConverterError("workbook_invalid", reason="name")
    # Excel's own rules; it refuses to open a file that breaks them.
    if not 0 < len(name) <= 31 or _BAD_SHEET_NAME.search(name) or name[0] == "'" or name[-1] == "'":
        raise ConverterError("sheet_name_invalid", sheet=name)
    if name.lower() in names:
        raise ConverterError("sheet_name_duplicate", sheet=name)
    names.add(name.lower())
    return name


def _is_cell(cell: Any) -> bool:
    if cell is None:
        return True
    if isinstance(cell, dict):
        extras = (cell.get("shown"), cell.get("fmt"), cell.get("f"))
        if cell.get("t") not in _CELL_KINDS or not all(e is None or isinstance(e, str) for e in extras):
            return False
        if not isinstance(cell.get("n", 0), int | float):
            return False
        cell = cell.get("v")
    return isinstance(cell, str) and len(cell) <= limits.MAX_CELL_TEXT


def _text(value: str) -> str:
    value = _LOOKS_ESCAPED.sub("_x005F_", _FORBIDDEN.sub("", value))
    # A bare carriage return would be read back as a line feed.
    return escape(value, {"\r": "&#13;"})


def _relations(targets: list[tuple[str, str]]) -> str:
    items = "".join(
        f'<Relationship Id="rId{n}" Type="{_RELATIONS}/{kind}" Target="{target}"/>'
        for n, (kind, target) in enumerate(targets, 1)
    )
    return f'<Relationships xmlns="{_PACKAGE}/relationships">{items}</Relationships>'


def _workbook_part(sheets: list[dict[str, Any]]) -> str:
    # Excel needs at least one visible sheet.
    all_hidden = all(s.get("hidden") for s in sheets)
    items = "".join(
        f"<sheet name={quoteattr(_FORBIDDEN.sub('', s['name']))} sheetId=\"{n}\""
        f"{' state="hidden"' if s.get('hidden') and not all_hidden else ''} r:id=\"rId{n}\"/>"
        for n, s in enumerate(sheets, 1)
    )
    return f'<workbook xmlns="{_MAIN}" xmlns:r="{_RELATIONS}"><sheets>{items}</sheets></workbook>'


class _Strings:
    """The table of texts that all sheets share."""

    def __init__(self) -> None:
        self._index: dict[str, int] = {}
        self._uses = 0

    def index(self, text: str) -> int:
        self._uses += 1
        return self._index.setdefault(text, len(self._index))

    def part(self) -> str:
        items = "".join(f'<si><t xml:space="preserve">{text}</t></si>' for text in self._index)
        return f'<sst xmlns="{_MAIN}" count="{self._uses}" uniqueCount="{len(self._index)}">{items}</sst>'


class _Styles:
    """Style 0 is plain, style 1 is a header; every number format in use gets one of its own."""

    def __init__(self) -> None:
        self._formats: dict[str, int] = {}

    def index(self, number_format: str | None) -> int:
        if not number_format or number_format == "General":
            return 0
        return self._formats.setdefault(number_format, len(self._formats) + _FIXED_STYLES)

    def part(self) -> str:
        own, used = [], []
        for number_format in self._formats:
            number = BUILTIN_FORMATS_REVERSE.get(number_format)
            if number is None:
                number = 164 + len(own)
                own.append(f"<numFmt numFmtId=\"{number}\" formatCode={quoteattr(_text(number_format))}/>")
            used.append(f'<xf numFmtId="{number}" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>')
        formats = f'<numFmts count="{len(own)}">{"".join(own)}</numFmts>' if own else ""
        wrap = '<alignment vertical="top" wrapText="1"/>'
        return (
            f'<styleSheet xmlns="{_MAIN}">{formats}'
            '<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font>'
            '<font><b/><sz val="11"/><name val="Calibri"/></font></fonts>'
            '<fills count="3"><fill><patternFill patternType="none"/></fill>'
            '<fill><patternFill patternType="gray125"/></fill>'
            '<fill><patternFill patternType="solid"><fgColor rgb="FFE7EEF5"/></patternFill></fill></fills>'
            "<borders count=\"1\"><border><left/><right/><top/><bottom/><diagonal/></border></borders>"
            '<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>'
            f'<cellXfs count="{_FIXED_STYLES + len(used)}">'
            f'<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0" applyAlignment="1">{wrap}</xf>'
            '<xf numFmtId="0" fontId="1" fillId="2" borderId="0" xfId="0" applyFont="1" applyFill="1"/>'
            f"{''.join(used)}</cellXfs>"
            '<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>'
            "</styleSheet>"
        )


def _sheet(sheet: dict[str, Any], strings: _Strings, styles: _Styles) -> str:
    out = [f'<worksheet xmlns="{_MAIN}">']
    if sheet["role"] in FORM_SHEETS:
        # The header stays in view while the person scrolls.
        out.append(
            '<sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" '
            'activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>'
        )
    columns = sheet["columns"]
    if columns:
        out.append("<cols>")
        for number, column in enumerate(columns, 1):
            hidden = ' hidden="1"' if column.get("hidden") else ""
            width = _width(sheet, number - 1)
            out.append(f'<col min="{number}" max="{number}" width="{width}" customWidth="1"{hidden}/>')
        out.append("</cols>")
    out.append("<sheetData>")
    _write_row(out, 1, [c.get("header") for c in columns], False, strings, styles)
    for number, row in enumerate(sheet["rows"], 2):
        _write_row(out, number, row["cells"], bool(row.get("hidden")), strings, styles)
    out.append("</sheetData>")
    merged = [m for m in sheet.get("merged") or [] if isinstance(m, str) and _RANGE.fullmatch(m)]
    if merged:
        items = "".join(f'<mergeCell ref="{m}"/>' for m in merged)
        out.append(f'<mergeCells count="{len(merged)}">{items}</mergeCells>')
    out.append("</worksheet>")
    return "".join(out)


def _width(sheet: dict[str, Any], index: int) -> int:
    sample = [sheet["columns"][index].get("header")]
    sample += [r["cells"][index] for r in sheet["rows"][:50] if index < len(r["cells"])]
    longest = max((len(line) for cell in sample for line in cell_shown(cell).split("\n")), default=0)
    return min(max(longest + 2, 10), 50)


def _write_row(
    out: list[str], number: int, cells: list[Cell], hidden: bool, strings: _Strings, styles: _Styles
) -> None:
    written = [_write_cell(cell_name(i, number), c, number == 1, strings, styles) for i, c in enumerate(cells)]
    if hidden or any(written):
        out.append(f'<row r="{number}"{" hidden=\"1\"" if hidden else ""}>{"".join(written)}</row>')


def _write_cell(name: str, cell: Cell, header: bool, strings: _Strings, styles: _Styles) -> str:
    if cell is None or cell == "":
        return ""
    if isinstance(cell, str):
        style = f' s="{_HEADER_STYLE}"' if header else ""
        return f'<c r="{name}"{style} t="s"><v>{strings.index(_text(cell))}</v></c>'
    kind, value = cell["t"], cell["v"]
    formula = _text(cell["f"].removeprefix("=")) if cell.get("f") else ""
    number_format = cell.get("fmt")
    if kind == "date":
        number_format = number_format or "yyyy-mm-dd"
        value, kind = (repr(cell["n"]), "number") if "n" in cell else (value, "text")
    attribute = "str" if formula else "s"
    if kind == "number" and _NUMBER.fullmatch(value):
        attribute = "n"
    elif kind == "boolean" and value in ("TRUE", "FALSE"):
        attribute, value = "b", str(int(value == "TRUE"))
    elif kind == "error" and value in _ERRORS:
        attribute = "e"
    if attribute == "s":
        value = str(strings.index(_text(value)))
    elif attribute == "str":
        value = _text(value)
    style = _HEADER_STYLE if header else styles.index(number_format)
    body = f"<f>{formula}</f>" if formula else ""
    if value or not formula:
        body += f"<v>{value}</v>"
    return f'<c r="{name}" s="{style}" t="{attribute}">{body}</c>'
