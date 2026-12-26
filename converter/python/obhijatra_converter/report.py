# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Messages for people: a code, the cell it belongs to and the values the sentence needs.

The sentences are not here. They are in strings/converter.en.json and strings/converter.bn.json
under "problem_<code>" and "change_<code>".
"""

from collections.abc import Collection
from typing import Any

from .limits import MAX_COMPARISONS, MAX_MESSAGES
from .model import cell_name
from .vocabulary import nearest

ERROR = "error"
WARNING = "warning"
HINT = "hint"

Place = dict[str, Any]


def place(sheet: str, row: int | None = None, column: int | None = None, header: str = "") -> Place:
    """Where a message belongs. Rows count from 1 as in the spreadsheet, columns from 0."""
    at: Place = {"sheet": sheet}
    if row is not None:
        at["row"] = row
    if header:
        at["column"] = header
    if row is not None and column is not None:
        at["cell"] = cell_name(column, row)
    return at


class ConverterError(Exception):
    """One problem that stops the work at once, such as a file that is not a spreadsheet."""

    def __init__(self, code: str, at: Place | None = None, **args: Any) -> None:
        super().__init__(code)
        self.code = code
        self.at = at
        self.args_ = args


class Report:
    """Collects the problems, warnings and changes of one conversion."""

    def __init__(self) -> None:
        self.problems: list[dict[str, Any]] = []
        self.warnings: list[dict[str, Any]] = []
        self.changes: list[dict[str, Any]] = []
        self._seen: set[tuple[str, str]] = set()
        self._comparisons = 0

    def error(self, code: str, at: Place | None = None, **args: Any) -> None:
        self._add(self.problems, ERROR, code, at, args)

    def warning(self, code: str, at: Place | None = None, **args: Any) -> None:
        self._add(self.warnings, WARNING, code, at, args)

    def hint(self, code: str, at: Place | None = None, **args: Any) -> None:
        self._add(self.warnings, HINT, code, at, args)

    def change(self, kind: str, code: str, at: Place | None = None, **args: Any) -> None:
        """Record a conversion: kind is converted, kept, ignored, refused or added."""
        if len(self.changes) < MAX_MESSAGES:
            self.changes.append(_message({"kind": kind}, code, at, args))

    def suggestion(self, word: str, known: Collection[str]) -> str | None:
        """The known word a misspelt one was probably meant to be."""
        self._comparisons += len(known)
        return nearest(word, known) if self._comparisons <= MAX_COMPARISONS else None

    def has_error(self, *codes: str, at: Place | None = None) -> bool:
        """Is one of these errors already reported (for the same row, when a place is given)?"""
        return any(
            p["code"] in codes and (at is None or _same_row(p.get("at"), at)) for p in self.problems
        )

    def _add(
        self, target: list[dict[str, Any]], severity: str, code: str, at: Place | None, args: dict[str, Any]
    ) -> None:
        key = (code, repr((at, sorted(args.items(), key=lambda item: item[0]))))
        if key in self._seen or len(target) >= MAX_MESSAGES:
            return
        self._seen.add(key)
        target.append(_message({"severity": severity}, code, at, args))


def _message(base: dict[str, Any], code: str, at: Place | None, args: dict[str, Any]) -> dict[str, Any]:
    message: dict[str, Any] = {**base, "code": code, "args": {}}
    for name, value in args.items():
        if name in ("original", "also"):
            if value:
                message[name] = value
        elif value is not None:
            message["args"][name] = value if isinstance(value, int) else _short(str(value))
    if at:
        message["at"] = at
    return message


def _short(text: str, limit: int = 200) -> str:
    return text if len(text) <= limit else text[: limit - 1] + "…"


def _same_row(one: Place | None, other: Place) -> bool:
    return bool(one) and one.get("sheet") == other.get("sheet") and one.get("row") == other.get("row")
