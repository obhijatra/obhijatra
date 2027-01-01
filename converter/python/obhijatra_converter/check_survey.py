# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Checks of the survey sheet: types, names, groups, labels and choice lists.

pyxform stops at the first mistake it finds. These checks find the common ones all at once, each
with its cell, so that a person can put the whole sheet right in one go.
"""

import re
from collections import Counter
from dataclasses import dataclass, field
from unicodedata import category

from pyxform import aliases, constants
from pyxform.parsing.expression import is_xml_tag
from pyxform.validators.pyxform.control_content import QUESTION_TYPE_HAS_CONTROL
from pyxform.xls2json import RE_BEGIN_CONTROL, RE_END_CONTROL, RE_SELECT

from . import expressions, vocabulary
from .limits import MAX_GROUP_DEPTH
from .report import Place, Report
from .source import Row, Source, Table
from .xform import unreadable_in_name

# Other words people use for ODK's question types.
_TYPE_HABITS = {
    "begin": "begin_group",
    "calculation": "calculate",
    "checkbox": "select_multiple",
    "checkboxes": "select_multiple",
    "currency": "decimal",
    "dropdown": "select_one",
    "end_group": "end_group",
    "float": "decimal",
    "group": "begin_group",
    "long_text": "text",
    "multiple_choice": "select_one",
    "number": "integer",
    "numeric": "integer",
    "paragraph": "text",
    "phone": "text",
    "photograph": "image",
    "picture": "image",
    "radio": "select_one",
    "repeat": "begin_repeat",
    "select": "select_one",
    "select_multiple_one": "select_multiple",
    "signature": "image",
    "single_choice": "select_one",
    "textarea": "text",
    "yes_no": "select_one",
}
# The longest first: "select one from file" begins with "select one from".
_SELECTS = sorted(aliases.select, key=len, reverse=True)
_SELECT_START = re.compile(r"^(" + "|".join(map(re.escape, _SELECTS)) + r")(?:\s+(.*))?$")
_TICK_LABELS = re.compile(r"tick_labelset\s*=\s*(\S+)")
# Stata cuts longer names off, SPSS allows 64; two long names that start alike then become one.
_SHORT_NAME = 32


@dataclass(slots=True)
class Scope:
    """An open group or repeat, and the names already used directly inside it."""

    kind: str
    row: Row | None
    name: str = ""
    names: dict[str, int] = field(default_factory=dict)
    # The same names without the difference between capital and small letters.
    folded: dict[str, str] = field(default_factory=dict)


@dataclass(slots=True)
class Survey:
    """What the rest of the checks need to know about the survey sheet."""

    names: Counter[str] = field(default_factory=Counter)
    lists_used: set[str] = field(default_factory=set)
    # For every named row, the names of the groups around it.
    parents: dict[str, tuple[str, ...]] = field(default_factory=dict)
    # Of these groups only the repeats.
    repeats_around: dict[str, tuple[str, ...]] = field(default_factory=dict)
    repeats: dict[str, Row] = field(default_factory=dict)
    # For every shared list, the repeats around the answers that go into it; "" is the only list there is.
    saved_in: dict[str, tuple[str, ...]] = field(default_factory=dict)


def is_disabled(table: Table, row: Row) -> bool:
    return bool(aliases.yes_no.get(table.value(row, "disabled")))


def uses_external_choices(type_: str) -> bool:
    select = RE_SELECT.search(type_)
    return bool(select) and select["select_command"] == "select_one_external"


def check_survey(source: Source, report: Report) -> Survey:
    return _SurveyCheck(source, report).run()


class _SurveyCheck:
    def __init__(self, source: Source, report: Report) -> None:
        self.table = source.survey
        self.report = report
        self.lists = _list_names(source.get("choices"))
        self.external_lists = _list_names(source.get("external_choices"))
        self.source = source
        self.survey = Survey()
        self.scopes = [Scope("form", None)]

    def run(self) -> Survey:
        for row in self.table.filled():
            if not is_disabled(self.table, row):
                self._row(row)
            if len(self.scopes) > MAX_GROUP_DEPTH + 1:
                self.report.error("nested_too_deep", self.table.at(row, "type"))
                return self.survey
        for scope in self.scopes[1:]:
            if scope.row is not None:
                at = self.table.at(scope.row, "type")
                self.report.error("begin_without_end", at, kind=scope.kind, name=scope.name)
        self._long_names()
        return self.survey

    def _row(self, row: Row) -> None:
        type_ = self.table.value(row, "type")
        if not type_:
            if self.table.value(row, "name") or self.table.value(row, "label"):
                self.report.error("type_missing", self.table.at(row, "type"))
            else:
                self.report.hint("row_skipped", self.table.at(row))
            return
        end = RE_END_CONTROL.search(type_)
        if end:
            self._end(row, aliases.control[end["type"]])
            return
        begin = RE_BEGIN_CONTROL.search(type_)
        name = self._name(row, type_, begin is not None)
        if begin:
            self._begin(row, aliases.control[begin["type"]], name, begin["list_name"])
            return
        canonical = self._type(row, type_)
        self._save_to(row)
        self._label(row, canonical)
        if canonical == "calculate" and not self.table.value(row, "calculation"):
            if not self.table.value(row, "default"):
                self.report.error("calculation_missing", self.table.at(row, "calculation"), name=name)

    def _begin(self, row: Row, kind: str, name: str, list_name: str | None) -> None:
        if list_name:
            self.survey.lists_used.add(list_name)
        if kind == constants.REPEAT:
            if name in self.survey.repeats:
                self.report.error("repeat_name_duplicate", self.table.at(row, "name"), name=name)
            elif name == (self.source.setting("name") or constants.DEFAULT_FORM_NAME):
                self.report.error("repeat_name_reserved", self.table.at(row, "name"), name=name)
            self.survey.repeats.setdefault(name, row)
        self.scopes.append(Scope(kind, row, name))

    def _end(self, row: Row, kind: str) -> None:
        scope = self.scopes[-1]
        if scope.kind == kind:
            self.scopes.pop()
            return
        at = self.table.at(row, "type")
        if scope.row is None:
            self.report.error("end_without_begin", at, kind=kind)
            return
        opened = scope.row.number
        self.report.error("end_of_other_kind", at, kind=kind, open=scope.kind, name=scope.name, other_row=opened)
        # Go on as if the right word had been written, so that one mistake gives one message.
        self.scopes.pop()

    def _name(self, row: Row, type_: str, is_group: bool) -> str:
        name = self.table.value(row, "name")
        at = self.table.at(row, "name")
        if type_ in aliases.settings_header:
            return ""
        if type_ == "audit":
            if name not in ("", "audit"):
                self.report.error("audit_name", at, name=name)
            return "audit"
        if not name:
            # pyxform names notes by itself.
            if type_ != "note":
                self.report.error("name_missing", at)
            return ""
        check_name(name, at, self.report)
        scope = self.scopes[-1]
        if name == constants.META:
            self.report.error("name_reserved", at, name=name)
        elif name in scope.names:
            self.report.error("name_duplicate", at, name=name, other_row=scope.names[name])
        else:
            twin = scope.folded.setdefault(name.casefold(), name)
            if twin != name:
                self.report.warning("name_differs_by_case", at, name=name, other=twin, other_row=scope.names[twin])
            scope.names[name] = row.number
        if not is_group and name.casefold() in vocabulary.EXPORT_NAMES and len(self.scopes) == 1:
            if name != type_:
                self.report.warning("name_used_by_export", at, name=name)
        self.survey.names[name] += 1
        self.survey.parents[name] = tuple(s.name for s in self.scopes[1:])
        self.survey.repeats_around[name] = self._repeats()
        return name

    def _repeats(self) -> tuple[str, ...]:
        """The names of the open repeats, the outermost first."""
        return tuple(s.name for s in self.scopes if s.kind == constants.REPEAT)

    def _save_to(self, row: Row) -> None:
        save_to = self.table.value(row, "save_to")
        if save_to:
            list_name = save_to.partition("#")[0] if "#" in save_to else ""
            known = self.survey.saved_in.get(list_name, ())
            # They all stand in one repeat, or pyxform says so.
            self.survey.saved_in[list_name] = max(known, self._repeats(), key=len)

    def _type(self, row: Row, type_: str) -> str:
        """Check the question type and give its plain name ("select one", "text")."""
        select = RE_SELECT.search(type_)
        if select:
            self._select(row, select)
            return aliases.select[select["select_command"]]
        canonical = aliases._type_alias_map.get(type_, type_)
        labels = canonical == "range" and _TICK_LABELS.search(self.table.value(row, "parameters"))
        if labels and _has_apostrophe(labels[1]):
            self.report.error("choice_list_apostrophe", self.table.at(row, "parameters"), list=labels[1])
        if vocabulary.is_known_type(type_):
            return canonical
        at = self.table.at(row, "type")
        start = _SELECT_START.match(type_)
        if start:
            list_name = start[2] or ""
            if start[1] in vocabulary.FILE_SELECTS:
                if not list_name:
                    self.report.error("choice_file_not_named", at, type=start[1])
                else:
                    self.report.error("choice_file_with_space", at, file=list_name)
            elif not list_name:
                self.report.error("choice_list_not_named", at, type=start[1])
            else:
                self.report.error("choice_list_with_space", at, list=list_name)
            return "select one"
        self.report.error("type_unknown", at, type=type_, suggestion=_likely_type(type_, self.report))
        return ""

    def _select(self, row: Row, select: re.Match[str]) -> None:
        command, list_name = select["select_command"], select["list_name"]
        at = self.table.at(row, "type")
        if select["specify_other"] and self.table.value(row, "choice_filter"):
            self.report.error("or_other_with_filter", self.table.at(row, "choice_filter"))
        if command in vocabulary.FILE_SELECTS:
            if _has_apostrophe(list_name):
                self.report.error("choice_file_apostrophe", at, file=list_name)
            if not list_name.lower().endswith((".csv", ".xml", ".geojson")):
                self.report.error("choice_file_extension", at, file=list_name)
            group = self.scopes[-1].row
            if group and constants.TABLE_LIST in self.table.value(group, "appearance").split():
                self.report.error("table_list_file", at, file=list_name)
            return
        if "${" in list_name:
            return
        self.survey.lists_used.add(list_name)
        if _has_apostrophe(list_name):
            self.report.error("choice_list_apostrophe", at, list=list_name)
            return
        external = command == "select_one_external"
        lists = self.external_lists if external else self.lists
        if external and list_name not in self.lists and not self.table.value(row, "choice_filter"):
            # Without a filter pyxform looks for the list on the choices sheet.
            self.report.error("external_filter_missing", self.table.at(row, "choice_filter"), list=list_name)
        if list_name in lists:
            return
        sheet = "external_choices" if external else "choices"
        table = self.source.get(sheet)
        if table and table.columns and table.column("list_name") is None:
            # check_columns() reports the missing column, which explains this too.
            return
        if not lists:
            self.report.error("choices_sheet_missing", at, list=list_name, sheet=sheet)
        else:
            near = self.report.suggestion(list_name, lists)
            self.report.error("choice_list_unknown", at, list=list_name, sheet=sheet, suggestion=near)

    def _label(self, row: Row, type_: str) -> None:
        """A question people see needs something to show, by the same rule as pyxform's."""
        if type_ not in QUESTION_TYPE_HAS_CONTROL:
            return
        value = self.table.value
        if value(row, "calculation") or value(row, "trigger") or value(row, "appearance") == "label":
            return
        if any(value(row, key) for key in ("label", "hint", *vocabulary.MEDIA_KEYS)):
            return
        self.report.error("label_missing", self.table.at(row, "label"), name=value(row, "name"))

    def _long_names(self) -> None:
        short: dict[str, str] = {}
        for name in self.survey.names:
            if len(name) < _SHORT_NAME:
                continue
            other = short.setdefault(name[:_SHORT_NAME].casefold(), name)
            if other != name:
                row = next(r for r in self.table.rows if self.table.value(r, "name") == name)
                at = self.table.at(row, "name")
                self.report.hint("name_too_long", at, name=name, other=other, length=_SHORT_NAME)


def _has_apostrophe(list_name: str) -> bool:
    """The form asks for choices with instance('name'), and an apostrophe ends that name too early."""
    return "'" in expressions.straighten(list_name)


def check_name(name: str, at: Place, report: Report) -> None:
    """A name becomes the name of an XML element."""
    if not is_xml_tag(name) or ":" in name:
        report.error("name_invalid", at, name=name, suggestion=tidy_name(name))
        return
    letter = unreadable_in_name(name)
    if letter:
        found = letter if letter.isprintable() else f"U+{ord(letter):04X}"
        report.error("name_letter", at, name=name, found=found)


def tidy_name(name: str) -> str:
    """A valid name that looks like the one the person typed, or "" when nothing useful is left."""
    # A mark, such as a Bangla vowel sign, is no letter to Python but part of the word.
    kept = (c if c in "_.-" or category(c)[0] in "LMN" else " " for c in name)
    tidy = "_".join("".join(kept).split()).strip("_.-")
    if not tidy:
        return ""
    return tidy if is_xml_tag(tidy) else f"_{tidy}" if is_xml_tag(f"_{tidy}") else ""


def _list_names(table: Table | None) -> dict[str, None]:
    if table is None:
        return {}
    names = (table.value(row, "list_name") for row in table.filled())
    return dict.fromkeys(name for name in names if name)


def _likely_type(type_: str, report: Report) -> str | None:
    """The type a person probably meant: the whole text is tried first, then only how it starts."""
    words = type_.lower().split()
    for length in dict.fromkeys((len(words), 2, 1)):
        start = " ".join(words[:length])
        likely = _TYPE_HABITS.get(re.sub(r"[\s/-]+", "_", start))
        likely = likely or report.suggestion(start, vocabulary.COMMON_TYPES)
        if likely:
            return likely
    return None
