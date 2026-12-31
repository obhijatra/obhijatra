# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Turns what pyxform says into our codes, with the cell and the values the sentence needs.

A message this module does not know is never lost: it is reported as "converter_message" with
pyxform's own words. pyxform's words are always kept as "original".
"""

import re
from typing import Any

from pyxform.errors import PyXFormError

from .report import Place, Report
from .source import Column, Row, Source, Table

# pyxform code: our code, the sheet, the column, and pyxform's names of the values we show.
_BY_CODE: dict[str, tuple[str, str, str, dict[str, str]]] = {
    "ENTITY_001": ("entity_sheet_missing", "survey", "save_to", {}),
    "ENTITY_002": ("entity_property_duplicate", "survey", "save_to", {"property": "saveto"}),
    "ENTITY_003": ("entity_property_on_group", "survey", "save_to", {}),
    "ENTITY_004": ("entity_list_unknown", "survey", "save_to", {"list": "dataset"}),
    "ENTITY_005": ("entity_label_missing", "entities", "label", {"list": "dataset"}),
    "ENTITY_006": ("entity_update_if_missing", "entities", "update_if", {"list": "dataset"}),
    "ENTITY_007": ("entity_id_missing", "entities", "entity_id", {"list": "dataset"}),
    "ENTITY_008": ("entity_list_prefix_missing", "survey", "save_to", {}),
    "ENTITY_009": ("entity_place_conflict", "entities", "list_name", {}),
    "ENTITY_011": ("entity_place_conflict", "survey", "save_to", {}),
    "ENTITY_012": ("entity_place_conflict", "entities", "list_name", {}),
    "ENTITY_013": ("entity_property_invalid", "survey", "save_to", {}),
    "ENTITY_014": ("entity_list_not_loaded", "entities", "list_name", {"list": "dataset"}),
    "GEO_001": ("background_geopoint_calculation", "survey", "calculation", {}),
    "GEO_002": ("background_geopoint_trigger", "survey", "trigger", {}),
    "HEADER_001": ("header_row_missing", "", "", {"sheet": "sheet_name"}),
    "HEADER_002": ("column_same_meaning", "", "", {"column": "header", "other": "other"}),
    "HEADER_003": ("column_missing", "", "", {"column": "missing", "sheet": "sheet_name"}),
    "HEADER_005": ("entity_column_unknown", "entities", "", {"column": "columns"}),
    "INTERNAL_003": ("expression_unreadable", "", "", {}),
    "INTERNAL_004": ("expression_unreadable", "", "", {}),
    "INTERNAL_005": ("expression_unreadable", "", "", {}),
    "LABEL_001": ("choice_label_missing", "choices", "label", {}),
    "LABEL_002": ("big_image_without_image", "", "image", {}),
    "LABEL_003": ("label_missing", "survey", "label", {}),
    "NAMES_001": ("name_duplicate", "survey", "name", {"name": "value"}),
    "NAMES_003": ("repeat_name_reserved", "survey", "name", {"name": "value"}),
    "NAMES_004": ("repeat_name_duplicate", "survey", "name", {"name": "value"}),
    "NAMES_005": ("name_reserved", "survey", "name", {}),
    "NAMES_006": ("choice_name_missing", "choices", "name", {}),
    "NAMES_007": ("choice_duplicate", "choices", "name", {}),
    "NAMES_008": ("name_invalid", "", "", {}),
    "NAMES_009": ("name_invalid", "", "", {"name": "name"}),
    "NAMES_010": ("entity_name_underscores", "", "", {}),
    "NAMES_011": ("entity_name_full_stop", "", "", {}),
    "NAMES_012": ("entity_name_reserved", "", "", {}),
    "NAMES_014": ("entity_list_duplicate", "entities", "list_name", {}),
    "NAMES_015": ("entity_list_missing", "entities", "list_name", {}),
    "NAMES_016": ("choice_list_unknown", "survey", "type", {}),
    "NAMES_017": ("choice_duplicate", "choices", "name", {}),
    "NAMES_018": ("choice_name_reference", "choices", "name", {}),
    "PYREF_001": ("reference_broken", "", "", {}),
    "PYREF_002": ("trigger_needs_commas", "", "", {}),
    "PYREF_003": ("reference_unknown", "", "", {"name": "q"}),
    "PYREF_004": ("reference_ambiguous", "", "", {"name": "q"}),
    "RANGE_001": ("range_not_a_number", "survey", "parameters", {"parameter": "name"}),
    "RANGE_002": ("range_zero", "survey", "parameters", {"parameter": "name"}),
    "RANGE_003": ("range_step_too_large", "survey", "parameters", {"parameter": "name"}),
    "RANGE_004": ("range_not_on_step", "survey", "parameters", {"parameter": "name"}),
    "RANGE_005": ("range_outside", "survey", "parameters", {"parameter": "name"}),
    "RANGE_006": ("range_labels_unknown", "survey", "parameters", {}),
    "RANGE_007": ("range_labels_ends_only", "survey", "parameters", {}),
    "RANGE_008": ("range_appearance", "survey", "appearance", {}),
    "RANGE_009": ("range_labels_not_numbers", "survey", "parameters", {}),
    "RANGE_010": ("range_labels_outside", "survey", "parameters", {}),
    "RANGE_011": ("range_labels_not_on_step", "survey", "parameters", {}),
    "RANGE_012": ("range_labels_ends_only", "survey", "parameters", {}),
    "SURVEY_001": ("end_without_begin", "survey", "type", {"kind": "type"}),
    "SURVEY_002": ("begin_without_end", "survey", "type", {"kind": "type", "name": "name"}),
    "SURVEY_003": ("parameter_value", "survey", "parameters", {}),
    "SURVEY_004": ("parameters_unreadable", "survey", "parameters", {}),
    "SURVEY_005": ("parameter_unknown", "survey", "parameters", {"parameter": "rejected", "accepted": "accepted"}),
    "SURVEY_006": ("map_list_unknown", "survey", "parameters", {}),
    "SURVEY_007": ("parameter_value", "survey", "parameters", {}),
    "SURVEY_008": ("parameter_value", "survey", "parameters", {}),
    "SURVEY_009": ("parameter_value", "survey", "parameters", {}),
    "SURVEY_010": ("file_list_in_repeat", "survey", "type", {}),
    "SURVEY_011": ("survey_sheet_missing", "", "", {}),
    "SURVEY_012": ("survey_sheet_missing", "", "", {"suggestion": "candidates"}),
    "SURVEY_013": ("choices_sheet_missing", "survey", "type", {"sheet": "missing"}),
    "SURVEY_014": ("choices_sheet_missing", "survey", "type", {"sheet": "missing"}),
    "SURVEY_015": ("trigger_not_visible", "survey", "trigger", {"name": "q"}),
}
# Values of the parameters column whose own message names no parameter.
_PARAMETER_OF = {
    "SURVEY_003": "incremental",
    "SURVEY_007": "capture-accuracy",
    "SURVEY_008": "warning-accuracy",
    "SURVEY_009": "allow-mock-accuracy",
}
# Values that pyxform leaves out and that we read from the person's own row: our name of the value
# and the column. An empty column means the cell the message is about.
_FROM_ROW = {
    "calculation_missing": ("name", "name"),
    "choice_duplicate": ("choice", "name"),
    "choice_label_missing": ("choice", "name"),
    "choice_list_not_named": ("type", "type"),
    "choice_list_unknown": ("list", "type"),
    "choice_name_missing": ("list", "list_name"),
    "choice_name_reference": ("choice", "name"),
    "label_missing": ("name", "name"),
    "name_invalid": ("name", ""),
    "name_reserved": ("name", "name"),
    "reference_broken": ("reference", ""),
}

# pyxform's inner names of columns that it shows in its messages.
_COLUMN_NAMES = {"dataset": "list_name", "list name": "list_name"}

_ROW = re.compile(r"^\[row : (\d+)\]\s*")
# pyxform's older messages have no code. The pattern, our code, the column; groups become values.
_BY_TEXT: tuple[tuple[re.Pattern[str], str, str], ...] = tuple(
    (re.compile(pattern, re.DOTALL), code, column)
    for pattern, code, column in (
        (r"Question with no type", "type_missing", "type"),
        (r"Question or group with no name", "name_missing", "name"),
        (r"Missing calculation", "calculation_missing", "calculation"),
        (r"Audits must always be named", "audit_name", "name"),
        (r"Unknown question type '(?P<type>.*)'\.$", "type_unknown", ""),
        (r"List name not in external choices sheet: (?P<list>.*)$", "choice_list_unknown", "type"),
        (r"List name not in columns sheet: (?P<list>.*)$", "choice_list_unknown", "type"),
        (r"Repeat loop without list name", "choice_list_not_named", "type"),
        (r"Choice names with spaces .*See \[(?P<choice>.*?)\] in \[(?P<list>.*?)\]", "choice_name_with_space", ""),
        (r"Choice filter not supported with or_other", "or_other_with_filter", "choice_filter"),
        (r"Please specify choices for this 'or other'", "choice_list_not_named", "type"),
        (r"Choice filter not supported for table-list", "table_list_filter", "choice_filter"),
        (r"Badly formatted table list, list names don't match: (?P<list>.*?) vs\. (?P<other>.*)$",
         "table_list_mixed", "type"),
        (r"File name for '.*? (?P<file>\S+)' should end with", "choice_file_extension", "type"),
        (r"To include location information in the audit", "audit_location_incomplete", "parameters"),
        (r"^(?:Parameter )?(?P<parameter>[\w-]+) (?:must|value must|\s*must) ", "parameter_value", "parameters"),
        (r"Parameters must include randomize=true", "seed_without_randomize", "parameters"),
        (r"Invalid value for (?P<parameter>[\w-]+)\.$", "parameter_value", "parameters"),
        (r"Parameter '(?P<parameter>app)' has an invalid", "parameter_value", "parameters"),
        (r"same instance id will be generated .*Instance name: '(?P<name>.*?)'", "list_name_used_twice", ""),
        (r"Instance names must be unique .*The name '(?P<name>.*?)'", "list_name_used_twice", ""),
        (r"Question '(?P<name>.*?)' is a select from file type, using 'search\(\)'", "search_with_file", ""),
        (r"Question '(?P<name>.*?)' uses 'search\(\)'.*choice list name '(?P<list>.*?)'", "search_shares_list", ""),
        (r"Media type: (?P<type>.*?) not supported", "media_type_unknown", ""),
        (r"There are multiple survey elements named '(?P<name>.*?)'", "reference_ambiguous", ""),
        (r"There is no survey element named '(?P<name>.*?)'", "reference_unknown", ""),
        (r"Survey cannot have an empty id_string", "form_id_missing", ""),
        (r"Duplicate column header: (?P<column>.*)$", "column_duplicate", ""),
    )
)
# Warnings: the pattern, our code, the column, and whether it is only a hint.
_WARNINGS: tuple[tuple[re.Pattern[str], str, str, bool], ...] = tuple(
    (re.compile(pattern, re.DOTALL), code, column, hint)
    for pattern, code, column, hint in (
        (r"'disabled' column header", "column_disabled_old", "disabled", True),
        (r"Use the max-pixels parameter", "image_size_not_limited", "parameters", True),
        (r"(?P<kind>Group|Repeat|Loop) has no label", "group_label_missing", "label", True),
        (r"^(?P<type>\w+) is no longer supported on most devices", "device_id_old", "type", False),
        (r"select one external is only meant for filtered", "external_without_filter", "type", True),
        (r"The form_id and id_string column headers", "form_id_twice", "", False),
        (r"This form uses or_other and translations", "or_other_not_translated", "", False),
        (r"do not contain valid machine-readable codes: (?P<languages>.*?)\. Learn", "language_code_missing", "", True),
        (r"sheet name '(?P<sheet>\w+)' is recognised.*found: (?P<other>.*?)\. To ignore",
         "sheet_name_similar", "", False),
        (r"On the 'choices' sheet, the '(?P<column>.*?)' value is invalid. Column headers",
         "choice_column_header", "", False),
        (r"On the 'settings' sheet, the '(?P<setting>.*?)' value may need.*the value '(?P<value>.*?)' was not",
         "setting_not_yes_no", "", False),
    )
)
# Our own checks say the same with the cell, so pyxform's words add nothing.
_COVERED = re.compile(
    r"is missing the (survey|choices) |without name, text, or label is being skipped|'name' value '.*' is problematic"
)

# One mistake that we call by another name.
_SAME_MISTAKE = {
    "end_without_begin": ("end_of_other_kind",),
    "choices_sheet_missing": ("column_missing",),
    "type_unknown": (
        "choice_list_not_named",
        "choice_list_with_space",
        "choice_file_not_named",
        "choice_file_with_space",
    ),
}
# pyxform reports these without a row, so the same mistake cannot be recognised by its place.
_FOUND_BY_US = {"type_unknown", "choice_name_with_space", "reference_ambiguous", "column_duplicate"}


def add_error(failure: PyXFormError, source: Source, report: Report) -> None:
    """Report the error that stopped pyxform, unless our own checks already found it."""
    original = str(failure)
    code, at, args = _coded(failure, source) if failure.code else _worded(original, source)
    same = (code, *_SAME_MISTAKE.get(code, ()))
    if report.has_error(*same, at=None if code in _FOUND_BY_US else at):
        return
    if _has_gap(code, args):
        # A sentence with a gap in it helps nobody: pyxform's own words are better then.
        code, args = "converter_message", {"message": original}
    report.error(code, at, original=original, **args)


def add_warnings(messages: list[str], source: Source, report: Report) -> None:
    for message in messages:
        if _COVERED.search(message):
            continue
        row, text = _row(message, source)
        for pattern, code, column, hint in _WARNINGS:
            match = pattern.search(text)
            if match:
                args = {k: v for k, v in match.groupdict().items() if v}
                break
        else:
            code, column, hint, args = "converter_message", "", False, {"message": text}
        if "kind" in args:
            args["kind"] = args["kind"].lower()
        at = source.survey.at(row, column or None) if row else None
        add = report.hint if hint else report.warning
        add(code, at, original=message, **args)


def _coded(failure: PyXFormError, source: Source) -> tuple[str, Place | None, dict[str, Any]]:
    assert failure.code is not None
    context, name = failure.context, failure.code.name
    code, role, key, wanted = _BY_CODE.get(name, ("converter_message", "", "", {}))
    args: dict[str, Any] = {ours: context.get(theirs) for ours, theirs in wanted.items()}
    if name in _PARAMETER_OF:
        args["parameter"] = _PARAMETER_OF[name]
    table = source.get(role or str(context.get("sheet") or context.get("sheet_name") or ""))
    at = None
    if table is not None:
        key = key or str(context.get("column") or "")
        column = table.columns.get(key) or table.column(_COLUMN_NAMES.get(key, key.split(" ")[0]))
        # For a setting, pyxform names the row of the headers; the value is in the row below.
        row = table.rows[0] if table.role == "settings" and table.rows else _origin(table, context.get("row"))
        other = _origin(table, context.get("other_row"))
        if other:
            args["other_row"] = other.number
        if row is not None:
            _read_row(code, table, row, column, args)
        at = table.at(row, column)
    return code, at, args


def _worded(original: str, source: Source) -> tuple[str, Place | None, dict[str, Any]]:
    table = source.survey
    row, text = _row(original, source)
    for pattern, code, key in _BY_TEXT:
        match = pattern.search(text)
        if match:
            args: dict[str, Any] = match.groupdict()
            if row is None and args.get("name"):
                row = next((r for r in table.filled() if table.value(r, "name") == args["name"]), None)
            if row is not None:
                _read_row(code, table, row, table.column(key), args)
            return code, table.at(row, key or None) if row else None, args
    return "converter_message", table.at(row) if row else None, {"message": text}


def _read_row(code: str, table: Table, row: Row, column: Column | None, args: dict[str, Any]) -> None:
    """Add the value that the sentence needs and pyxform did not give."""
    if code not in _FROM_ROW:
        return
    name, key = _FROM_ROW[code]
    text = table.value(row, key) if key else row.cells.get(column.header, "") if column else ""
    if name == "list" and key == "type":
        words = [word for word in text.split() if word != "or_other"]
        text = words[-1] if words else ""
    if text and not args.get(name):
        args[name] = text


def _has_gap(code: str, args: dict[str, Any]) -> bool:
    wanted = {_FROM_ROW[code][0]} if code in _FROM_ROW else set()
    return code == "converter_message" or not all(args.values()) or not wanted <= args.keys()


def _row(message: str, source: Source) -> tuple[Row | None, str]:
    match = _ROW.match(message)
    if not match:
        return None, message
    return _origin(source.survey, match[1]), message[match.end() :]


def _origin(table: Table, number: Any) -> Row | None:
    """The person's own row behind the row number pyxform gave."""
    if not str(number).isdigit():
        return None
    index = int(number) - 2
    return table.rows[index] if 0 <= index < len(table.rows) else None
