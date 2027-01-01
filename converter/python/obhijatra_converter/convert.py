# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Converts one form: reads, translates, checks, runs pyxform and reads the result back."""

import datetime
import re
from typing import Any
from xml.etree.ElementTree import ParseError

from pyxform.builder import create_survey_element_from_dict
from pyxform.errors import PyXFormError
from pyxform.utils import external_choices_to_csv
from pyxform.xls2json import workbook_to_json
from pyxform.xls2json_backends import get_xlsform

from . import check_cells, check_circles, check_sheets, dialects, pyxform_messages, vocabulary, xform
from .check_survey import Survey, check_name, check_survey, tidy_name, uses_external_choices
from .report import Report
from .source import Row, Source, composed

_OPTIONAL_SHEETS = ("choices", "settings", "external_choices", "entities")
# Mistakes that would make pyxform run out of memory or fail in ways that say nothing.
_NOT_FOR_PYXFORM = ("nested_too_deep", "expression_too_deep", "column_not_translated", "column_two_languages")
_INDEXED_REPEAT = re.compile(r"indexed-repeat\([^)]*[\r\n][^)]*\)")
_DATED_VERSION = re.compile(r"\d{10}")


def convert(workbook: dict[str, Any], options: dict[str, Any] | None = None) -> dict[str, Any]:
    """
    Convert a workbook model.

    Options: fileName, files (names of the files added to the form), dialect, today (yyyy-mm-dd),
    previousVersion and prettyPrint; all may be left out.
    """
    options = options or {}
    report = Report()
    result: dict[str, Any] = {"ok": False, "xform": None, "dialect": dialects.ODK}
    result |= {"settings": None, "languages": [], "expectedFiles": []}
    source = Source(workbook, report)
    check_sheets.check_translated_columns(source, report)
    if _has_survey(source, report):
        dialect = options.get("dialect")
        result["dialect"] = dialect if dialect in dialects.DIALECTS else dialects.detect(source)
        dialects.convert(result["dialect"], source, report)
        _join_lines(source, report)
        _settings(workbook, source, options, report)
        survey = _check(workbook, source, report)
        if not report.has_error(*_NOT_FOR_PYXFORM):
            _build(source, survey, options, report, result)
    result["ok"] = result["xform"] is not None and not report.problems
    if not result["ok"]:
        result["xform"] = None
        result.pop("itemsets", None)
    return result | {"problems": report.problems, "warnings": report.warnings, "changes": report.changes}


def _has_survey(source: Source, report: Report) -> bool:
    if "survey" not in source.tables:
        near = vocabulary.nearest("survey", tuple(source.sheet_names))
        report.error("survey_sheet_missing", None, suggestion=near)
        return False
    survey = source.survey
    if survey.column("type") is None:
        # Without a type column nothing else on the sheet can be understood.
        found = ", ".join(list(survey.columns)[:5])
        report.error("header_row_missing", survey.at(), sheet=survey.sheet, found=found or None)
        return False
    if not any(survey.filled()):
        report.error("survey_sheet_empty", survey.at(), sheet=survey.sheet)
        return False
    for role in _OPTIONAL_SHEETS:
        if role not in source.tables:
            others = [n for n in source.sheet_names if n.lower() not in source.tables]
            near = vocabulary.nearest(role, tuple(others))
            if near:
                report.warning("sheet_name_similar", {"sheet": near}, sheet=role, other=near)
    return True


def _join_lines(source: Source, report: Report) -> None:
    """A line break inside indexed-repeat() means no more than a space, but pyxform fails over it."""
    table = source.survey
    columns = [c for c in table.columns.values() if c.key in vocabulary.EXPRESSION_KEYS]
    for row in table.filled():
        for column in columns:
            text = row.cells.get(column.header, "")
            joined = _INDEXED_REPEAT.sub(lambda call: re.sub(r"\s+", " ", call[0]), text)
            if joined != text:
                row.cells[column.header] = joined
                report.change("converted", "line_break", table.at(row, column))


def _settings(workbook: dict[str, Any], source: Source, options: dict[str, Any], report: Report) -> None:
    """Fill in the form ID and the version when the person left them out."""
    table = source.table("settings")
    if not table.rows:
        table.rows.append(Row(2))
    row = table.rows[0]
    later = next((r for r in table.rows[1:] if r.cells), None)
    if later is not None:
        report.warning("settings_second_row", table.at(later))
    if not table.value(row, "form_id"):
        stem = re.sub(r"\.[A-Za-z]{3,4}$", "", options.get("fileName") or workbook.get("fileName") or "")
        form_id = tidy_name(composed(stem)) or "form"
        table.put(row, "form_id", form_id)
        report.change("added", "form_id", None, value=form_id)
    if not table.value(row, "form_title"):
        report.hint("form_title_missing", None, title=table.value(row, "form_id"))
    name = table.value(row, "name")
    if name:
        check_name(name, table.at(row, "name"), report)
    previous = str(options.get("previousVersion") or "")
    version = table.value(row, "version")
    if not version:
        version = next_version(_today(options.get("today")), previous)
        table.put(row, "version", version)
        report.change("added", "version", None, value=version)
    elif version == previous:
        report.warning("version_not_changed", table.at(row, "version"), version=version)


def _today(text: Any) -> datetime.date:
    try:
        return datetime.date.fromisoformat(str(text or ""))
    except ValueError:
        return datetime.date.today()


def next_version(today: datetime.date, previous: str) -> str:
    """
    The version for a form without one: the date and a number, such as 2026122601.

    It is always larger than the previous version of the same kind, also when a computer's clock is
    wrong or more than 99 versions are made on one day.
    """
    version = int(f"{today:%Y%m%d}01")
    if _DATED_VERSION.fullmatch(previous):
        version = max(version, int(previous) + 1)
    return str(version)


def _check(workbook: dict[str, Any], source: Source, report: Report) -> Survey:
    check_cells.check_cells(workbook, source, report)
    survey = check_survey(source, report)
    if report.has_error("nested_too_deep"):
        # The rest of the form was not looked at, so there is nothing to compare with.
        return survey
    check_sheets.check_choices(source, survey, report)
    check_sheets.check_expressions(source, survey, report)
    check_circles.check_circles(source, survey, report)
    check_sheets.check_languages(source, report)
    check_sheets.check_columns(source, report)
    check_sheets.check_appearances(source, report)
    return survey


def _build(
    source: Source, survey: Survey, options: dict[str, Any], report: Report, result: dict[str, Any]
) -> None:
    messages: list[str] = []
    try:
        text, itemsets = _run_pyxform(source, bool(options.get("prettyPrint")), messages)
        root = xform.parse(text)
    except PyXFormError as failure:
        pyxform_messages.add_error(failure, source, report)
        return
    except RecursionError:
        report.error("nested_too_deep", source.survey.at())
        return
    except ParseError as failure:
        if "unbound prefix" in str(failure):
            report.error("prefix_not_declared", None, original=str(failure))
        elif not report.problems:
            report.error("xform_not_well_formed", None, original=str(failure))
        return
    except (AttributeError, IndexError, KeyError, TypeError, ValueError) as failure:
        # A form that pyxform's own checks did not foresee. If we know what is wrong, that is enough.
        if not report.problems:
            report.error("converter_failed", None, original=f"{type(failure).__name__}: {failure}")
        return
    finally:
        pyxform_messages.add_warnings(messages, source, report)
    result["xform"] = text
    check_sheets.check_entities(source, survey, xform.lists_written(root), report)
    if itemsets:
        result["itemsets"] = itemsets
    result["settings"] = xform.settings_of(root)
    result["languages"] = xform.languages_of(root)
    result["expectedFiles"] = xform.expected_files(root, source, bool(itemsets))
    if options.get("files") is not None:
        xform.check_files(result["expectedFiles"], [composed(str(f)) for f in options["files"]], report)


def _run_pyxform(source: Source, pretty_print: bool, messages: list[str]) -> tuple[str, str | None]:
    """
    The steps of pyxform's own convert(): the XForm, and the content of itemsets.csv if it needs one.

    convert() finds out whether a question uses external choices by going through every choice of
    every question, which takes most of the time for a large form. The survey sheet tells us at once.
    """
    definition = get_xlsform(source.for_pyxform())
    form = workbook_to_json(workbook_dict=definition, warnings=messages)
    survey = source.survey
    uses_external = any(uses_external_choices(survey.value(row, "type")) for row in survey.filled())
    itemsets = external_choices_to_csv(definition) if uses_external else None
    text = create_survey_element_from_dict(form).to_xml(
        validate=False, pretty_print=pretty_print, warnings=messages
    )
    return text, itemsets
