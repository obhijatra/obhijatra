# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""The form's sheets as tables that the checks, the dialects and pyxform share.

A table keeps, for every row and column, where it came from in the spreadsheet. Dialects insert and
remove rows, so a message about row 7 of what pyxform saw must still point to the person's own cell.
"""

import re
from collections.abc import Iterator
from dataclasses import dataclass, field
from typing import Any
from unicodedata import normalize

from pyxform import aliases, constants
from pyxform.parsing.sheet_headers import process_header, to_snake_case
from pyxform.parsing.utils import RE_WHITESPACE
from pyxform.question import Option
from pyxform.survey import Survey

from .model import FORM_SHEETS, cell_text, sheet_with_role
from .report import Place, Report, place
from .vocabulary import SETTINGS_ALIASES, SETTINGS_COLUMNS, SURVEY_COLUMNS, SURVEY_SLOTS

# pyxform stops reading after this many empty columns and rows in a run.
_EMPTY_COLUMNS = 20
_EMPTY_ROWS = 60

_IGNORED = ""

# The letters of India and Bangladesh with a dot below that NFC takes apart, although a keyboard has a key
# for them: Unicode's composition exclusions for these scripts, by what NFC makes of them.
_DOTTED = (
    "\u0958\u0959\u095a\u095b\u095c\u095d\u095e\u095f\u09dc\u09dd\u09df"
    "\u0a33\u0a36\u0a59\u0a5a\u0a5b\u0a5e\u0b5c\u0b5d"
)
_ONE_SIGN = {normalize("NFC", letter): letter for letter in _DOTTED}
_TWO_SIGNS = re.compile("|".join(_ONE_SIGN))

_ALIASES: dict[str, dict[str, Any]] = {
    "survey": aliases.survey_header,
    "choices": aliases.list_header,
    "external_choices": aliases.list_header,
    "settings": aliases.settings_header,
    "entities": aliases.entities_header,
}
_COLUMNS: dict[str, frozenset[str]] = {
    "survey": SURVEY_SLOTS,
    "choices": frozenset(Option.get_slot_names()),
    "external_choices": frozenset(Option.get_slot_names()),
    "settings": frozenset(Survey.get_slot_names()),
    "entities": frozenset(i.value for i in constants.EntityColumns.value_list()),
}
# pyxform's inner name of a column, and the name people know it by.
_KEYS: dict[tuple[str, ...], str] = {
    ("bind", "relevant"): "relevant",
    ("bind", "calculate"): "calculation",
    ("bind", "constraint"): "constraint",
    ("bind", "required"): "required",
    ("bind", "readonly"): "read_only",
    ("bind", "jr:constraintMsg"): "constraint_message",
    ("bind", "jr:requiredMsg"): "required_message",
    ("bind", "entities:saveto"): "save_to",
    ("control", "appearance"): "appearance",
    ("control", "jr:count"): "repeat_count",
    ("control", "rows"): "rows",
    ("control", "autoplay"): "autoplay",
    ("list name",): "list_name",
    ("dataset",): "list_name",
}
# Columns that people can give a language.
TRANSLATED = {
    "label",
    "hint",
    "guidance_hint",
    "constraint_message",
    "required_message",
    "image",
    "big-image",
    "audio",
    "video",
}
# Columns named in two parts, such as "bind::odk:length" or "attribute::xyz".
_IN_TWO_PARTS = {"bind", "control", "media", "instance", "attribute"}
# Columns that are the same in every language.
_UNTRANSLATED = {
    "survey": SURVEY_COLUMNS - TRANSLATED - _IN_TWO_PARTS,
    "choices": {"list_name", "name"},
    "external_choices": {"list_name", "name"},
    "settings": SETTINGS_COLUMNS - _IN_TWO_PARTS,
    "entities": _COLUMNS["entities"] | {"list_name"},
}


@dataclass(slots=True)
class Column:
    """One column: the header pyxform gets, what it means and where it stands in the spreadsheet."""

    header: str
    key: str
    language: str | None
    index: int | None


@dataclass(slots=True)
class Row:
    """One row: its number in the spreadsheet and its non-empty cells by header."""

    number: int
    cells: dict[str, str] = field(default_factory=dict)


class Table:
    """One of the form's sheets."""

    def __init__(self, role: str, sheet: str) -> None:
        self.role = role
        self.sheet = sheet
        self.columns: dict[str, Column] = {}
        self.rows: list[Row] = []

    def add_column(self, header: str, index: int | None = None) -> Column:
        double = "::" in header or any("::" in h for h in self.columns)
        key, language = describe_header(self.role, header, double)
        self.columns[header] = Column(header, key, language, index)
        return self.columns[header]

    def column(self, key: str, language: str | None = None) -> Column | None:
        """The column with this meaning; without a language, the first one there is."""
        fits = [c for c in self.columns.values() if c.key == key]
        if language is not None:
            return next((c for c in fits if c.language == language), None)
        return next((c for c in fits if c.language is None), fits[0] if fits else None)

    def with_key(self, key: str) -> list[Column]:
        return [c for c in self.columns.values() if c.key == key]

    def value(self, row: Row, key: str) -> str:
        """The cell of a row in the column with this meaning, or ""."""
        for column in self.with_key(key):
            text = row.cells.get(column.header)
            if text:
                return text
        return ""

    def put(self, row: Row, key: str, text: str) -> None:
        """Write a cell, adding the column when the sheet does not have it."""
        column = self.column(key) or self.add_column(key)
        if text:
            row.cells[column.header] = text
        else:
            row.cells.pop(column.header, None)

    def drop_column(self, column: Column) -> None:
        del self.columns[column.header]
        for row in self.rows:
            row.cells.pop(column.header, None)

    def at(self, row: Row | None = None, key: str | Column | None = None) -> Place:
        """The place of a cell, a row or the whole sheet, for a message."""
        column = self.column(key) if isinstance(key, str) else key
        if row is None:
            return place(self.sheet, 1, column.index, column.header) if column else place(self.sheet)
        if column is None:
            return place(self.sheet, row.number)
        return place(self.sheet, row.number, column.index, column.header)

    def filled(self) -> Iterator[Row]:
        return (row for row in self.rows if row.cells)


class Source:
    """All sheets of a form."""

    def __init__(self, workbook: dict[str, Any], report: Report) -> None:
        self.sheet_names = [s["name"] for s in workbook["sheets"]]
        self.tables: dict[str, Table] = {}
        # Lists that a matrix of KoboToolbox has turned into groups, so no question names them any more.
        self.lists_unfolded: set[str] = set()
        for role in FORM_SHEETS:
            sheet = sheet_with_role(workbook, role)
            if sheet is not None:
                self.tables[role] = _table(sheet, role, report)

    @property
    def survey(self) -> Table:
        return self.tables["survey"]

    def table(self, role: str) -> Table:
        """A sheet of the form, made on the spot when a conversion needs one the file does not have."""
        if role not in self.tables:
            self.tables[role] = Table(role, role)
            self.sheet_names.append(role)
        return self.tables[role]

    def get(self, role: str) -> Table | None:
        return self.tables.get(role)

    def setting(self, key: str) -> str:
        """The value of one setting. Like pyxform, this reads only the first row under the header."""
        table = self.tables.get("settings")
        return table.value(table.rows[0], key) if table and table.rows else ""

    def for_pyxform(self) -> dict[str, Any]:
        """The dictionary pyxform's own spreadsheet reader would have made."""
        book: dict[str, Any] = {"sheet_names": list(self.sheet_names)}
        for role, table in self.tables.items():
            book[role] = [dict(row.cells) for row in table.rows]
            book[f"{role}_header"] = [dict.fromkeys(table.columns)] if table.columns else []
        return book


def describe_header(role: str, header: str, double_colon: bool) -> tuple[str, str | None]:
    """What a column means ("relevant", "label") and its language, by pyxform's own rules."""
    try:
        _, tokens = process_header(header, double_colon, _ALIASES[role], _COLUMNS[role])
    except IndexError:
        # pyxform stumbles over "jr" at the end of a header.
        return header, None
    if role == "settings":
        tokens = (SETTINGS_ALIASES.get(tokens[0], tokens[0]), *tokens[1:])
    if tokens[0] == "media" and len(tokens) > 1:
        tokens = tokens[1:]
    for length in (2, 1):
        key = _KEYS.get(tokens[:length])
        if key:
            tokens = (key, *tokens[length:])
            break
    parts = 2 if tokens[0] in _IN_TWO_PARTS else 1
    has_language = tokens[0] in TRANSLATED | _UNTRANSLATED[role] or parts == 2
    if has_language and len(tokens) > parts:
        return "::".join(tokens[:parts]), "::".join(tokens[parts:])
    return "::".join(tokens), None


def _table(sheet: dict[str, Any], role: str, report: Report) -> Table:
    table = Table(role, sheet["name"])
    headers = _headers(sheet, table, report)
    empty_rows = 0
    stopped_at = None
    for number, line in enumerate(sheet["rows"], start=2):
        row = Row(number)
        for index, cell in enumerate(line["cells"]):
            text = clean(cell_text(cell))
            if not text:
                continue
            header = headers[index] if index < len(headers) else None
            if header is None:
                if index < len(headers):
                    report.warning("cell_without_header", place(table.sheet, number, index))
                continue
            if header != _IGNORED:
                row.cells[header] = text
        if stopped_at is not None:
            if row.cells:
                report.warning("rows_after_gap", place(table.sheet, number), rows=_EMPTY_ROWS)
                break
            continue
        if row.cells:
            empty_rows = 0
        elif empty_rows == _EMPTY_ROWS:
            # pyxform reads no further; the loop goes on only to see whether something is lost.
            stopped_at = number
            continue
        else:
            empty_rows += 1
        table.rows.append(row)
    while table.rows and not table.rows[-1].cells:
        table.rows.pop()
    return table


def _headers(sheet: dict[str, Any], table: Table, report: Report) -> list[str | None]:
    headers: list[str | None] = []
    texts = [clean(cell_text(c.get("header"))) for c in sheet["columns"]]
    double_colon = any("::" in text for text in texts)
    empty = 0
    for index, text in enumerate(texts):
        if not text:
            headers.append(None)
            if empty == _EMPTY_COLUMNS:
                lost = next((i for i, t in enumerate(texts[index:], index) if t), None)
                if lost is not None:
                    report.warning(
                        "columns_after_gap", place(table.sheet, 1, lost, texts[lost]), columns=_EMPTY_COLUMNS
                    )
                break
            empty += 1
            continue
        empty = 0
        header = RE_WHITESPACE.sub(" ", text)
        if header.endswith("::"):
            # "label::" with the language left out means the same as "label".
            better = header.rstrip(": ")
            at = place(table.sheet, 1, index, header)
            report.change("converted", "language_left_out", at, before=header, after=better)
            header = better
        if double_colon:
            header = _double_colon(header, table, index, report)
        if header in table.columns:
            report.error("column_duplicate", place(table.sheet, 1, index, header), column=header)
            # Its cells are part of the same mistake, so they get no message of their own.
            headers.append(_IGNORED)
            continue
        table.add_column(header, index)
        headers.append(header)
    # The first columns were described before a later "::" was seen.
    for column in table.columns.values():
        column.key, column.language = describe_header(table.role, column.header, double_colon)
    return headers


def _double_colon(header: str, table: Table, index: int, report: Report) -> str:
    """
    Turn "label:Bangla" into "label::Bangla".

    Once any header uses "::", pyxform no longer splits at a single colon and would drop the column
    without a word.
    """
    if "::" in header or ":" not in header:
        return header
    first, rest = (part.strip() for part in header.split(":", 1))
    if to_snake_case(first) not in ("media", "caption", *TRANSLATED, *_COLUMNS[table.role]):
        return header
    if first == "jr" or not rest:
        return header
    better = f"{first}::{rest.replace(':', '::')}" if first == "media" else f"{first}::{rest}"
    report.change(
        "converted", "single_colon", place(table.sheet, 1, index, header), before=header, after=better
    )
    return better


def clean(text: str) -> str:
    """The text of a cell as pyxform reads it: no spaces around it, no non-breaking spaces. And composed."""
    if not text or text.isspace():
        return ""
    return composed(text.strip().replace("\xa0", " "))


def composed(text: str) -> str:
    """
    Text in the one form in which it is kept, as on the server (contracts/xform-profile.md, section 3).

    The Bangla letters য়, ড় and ঢ় can be typed as one sign or as two that look the same. Names, codes
    and answers would differ without anybody seeing it.
    """
    return _TWO_SIGNS.sub(lambda two: _ONE_SIGN[two[0]], normalize("NFC", text))
