# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""The four things the web worker asks for. JSON text and bytes go in, JSON text and bytes come out.

No function raises for a bad spreadsheet: the answer then holds problems like any other answer.
"""

import json
from typing import Any

from .convert import convert
from .read import read_workbook
from .report import ConverterError, Report
from .write import check_workbook, write_workbook


def convert_file(data: bytes, options: str) -> str:
    """Convert the bytes of an .xlsx file. The answer includes the workbook that was read."""
    settings = json.loads(options)
    try:
        workbook = read_workbook(bytes(data), settings.get("fileName"))
        return _json(convert(workbook, settings) | {"workbook": workbook})
    except ConverterError as failure:
        return _json(_refused(failure))


def convert_model(workbook: str, options: str) -> str:
    """Convert a workbook model."""
    try:
        return _json(convert(check_workbook(json.loads(workbook)), json.loads(options)))
    except ConverterError as failure:
        return _json(_refused(failure))


def read_file(data: bytes, file_name: str | None = None) -> str:
    """Read an .xlsx file into the workbook model."""
    try:
        return _json({"workbook": read_workbook(bytes(data), file_name), "problems": []})
    except ConverterError as failure:
        return _json({"workbook": None, "problems": _problems(failure)})


def write_file(workbook: str) -> tuple[str, bytes | None]:
    """Write a workbook model as an .xlsx file: the problems as JSON, and the bytes."""
    try:
        return _json([]), write_workbook(check_workbook(json.loads(workbook)))
    except ConverterError as failure:
        return _json(_problems(failure)), None


def _problems(failure: ConverterError) -> list[dict[str, Any]]:
    report = Report()
    report.error(failure.code, failure.at, **failure.args_)
    return report.problems


def _refused(failure: ConverterError) -> dict[str, Any]:
    empty: dict[str, Any] = {"ok": False, "xform": None, "dialect": "odk", "settings": None}
    empty |= {"languages": [], "expectedFiles": [], "problems": _problems(failure)}
    return empty | {"warnings": [], "changes": [], "workbook": None}


def _json(value: Any) -> str:
    return json.dumps(value, ensure_ascii=False, separators=(",", ":"))
