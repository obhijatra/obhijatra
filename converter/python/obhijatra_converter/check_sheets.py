# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Checks of the choices, the expressions, the references, the shared lists, the languages and the columns."""

import re

from pyxform import aliases
from pyxform.parsing.expression import is_xml_tag
from pyxform.utils import default_is_dynamic
from pyxform.xls2json import RE_BEGIN_CONTROL

from . import expressions, vocabulary
from .check_survey import Survey, is_disabled
from .report import Place, Report
from .source import TRANSLATED, Column, Row, Source, Table
from .xform import unreadable_in_name

_YES_NO = frozenset(aliases.BINDING_CONVERSIONS)
_LANGUAGE_STYLE = re.compile(
    r"^(label|hint|guidance[ _]hint|constraint[ _]message|required[ _]message|image|audio|video)"
    r"\s*[\s_(\[-]+(?P<language>[^)\]]{2,40})[)\]]?$",
    re.IGNORECASE,
)
_ALSO = 20
# What the sheet "entities" says of a row, in answers of the form.
_SAID_OF_ROWS = ("label", "entity_id", "create_if", "update_if")


def check_choices(source: Source, survey: Survey, report: Report) -> None:
    table = source.get("choices")
    if table is None or table.column("list_name") is None:
        return
    duplicates_allowed = aliases.yes_no.get(source.setting("allow_choice_duplicates")) is True
    multiple = _lists_with_many_answers(source.survey)
    lists: dict[str, dict[str, int]] = {}
    first_rows: dict[str, Row] = {}
    for row in table.filled():
        list_name, name = table.value(row, "list_name"), table.value(row, "name")
        if not list_name:
            if name or table.value(row, "label"):
                report.warning("choice_without_list", table.at(row, "list_name"), choice=name)
            continue
        first_rows.setdefault(list_name, row)
        names = lists.setdefault(list_name, {})
        at = table.at(row, "name")
        has_wording = any(table.value(row, key) for key in ("label", *vocabulary.MEDIA_KEYS))
        if not name:
            report.error("choice_name_missing" if has_wording else "choice_empty", at, list=list_name)
            continue
        if "${" in name:
            report.error("choice_name_reference", at, choice=name)
        if name in names and not duplicates_allowed:
            report.error("choice_duplicate", at, choice=name, list=list_name, other_row=names[name])
        names.setdefault(name, row.number)
        if " " in name and list_name in multiple:
            report.error("choice_name_with_space", at, choice=name, suggestion=re.sub(r"\s+", "_", name))
        if not has_wording:
            report.error("choice_label_missing", table.at(row, "label"), choice=name)
    used = survey.lists_used | source.lists_unfolded | _lists_in_expressions(source)
    for list_name, row in first_rows.items():
        if list_name not in used:
            report.hint("choice_list_unused", table.at(row, "list_name"), list=list_name)


def _lists_with_many_answers(table: Table) -> set[str]:
    lists = set()
    for row in table.filled():
        parts = table.value(row, "type").rsplit(None, 1)
        if len(parts) == 2 and aliases.select_multiple.get(parts[0]):
            lists.add(parts[1])
    return lists


def _lists_in_expressions(source: Source) -> set[str]:
    used = set()
    for table in source.tables.values():
        for row in table.filled():
            for text in row.cells.values():
                if "instance(" in text or "tick_labelset" in text:
                    used.update(re.findall(r"instance\(\s*['\"]([^'\"]+)['\"]", text))
                    used.update(re.findall(r"tick_labelset\s*=\s*(\S+)", text))
    return used


def check_expressions(source: Source, survey: Survey, report: Report) -> None:
    """Check every ${reference} and every expression on all sheets."""
    known = {*survey.names, "instanceID", "instanceName"}
    for role, table in source.tables.items():
        if role == "external_choices":
            continue
        for column in table.columns.values():
            if not _may_hold_references(role, column):
                continue
            for row in table.filled():
                text = row.cells.get(column.header)
                if not text or (role == "survey" and is_disabled(table, row)):
                    continue
                at = table.at(row, column)
                _check_references(text, at, known, survey, report)
                if _is_expression(role, table, row, column, text):
                    _check_expression(text, at, report)
                    if role == "survey" and column.key != "default":
                        _check_words(source, table, row, column, text, known, report)
                if role == "survey" and column.key == "default":
                    _check_default(table, row, text, at, report)


def _may_hold_references(role: str, column: Column) -> bool:
    if role == "survey":
        return column.key not in ("type", "name")
    if role == "choices":
        return column.key == "label" or column.key in vocabulary.MEDIA_KEYS
    if role == "entities":
        return column.key not in ("list_name", "repeat")
    return True


def _is_expression(role: str, table: Table, row: Row, column: Column, text: str) -> bool:
    if role == "settings":
        return column.key == "instance_name"
    if role == "entities":
        return column.key in vocabulary.ENTITY_EXPRESSION_KEYS or column.key == "label"
    if role != "survey" or text in _YES_NO:
        return False
    if column.key == "default":
        return "${" in text or default_is_dynamic(text, table.value(row, "type"))
    return column.key in vocabulary.EXPRESSION_KEYS


def _check_references(text: str, at: Place, known: set[str], survey: Survey, report: Report) -> None:
    if "${" not in text:
        return
    broken = expressions.broken_reference(text)
    if broken is not None:
        name = re.sub(r"[${}\s]", "", broken)
        near = report.suggestion(name, known)
        better = f"${{{near}}}" if near else None
        report.error("reference_broken", at, reference=broken, suggestion=better)
        return
    for name in dict.fromkeys(expressions.references(text)):
        if name not in known:
            near = report.suggestion(name, known)
            better = f"${{{near}}}" if near else None
            report.error("reference_unknown", at, name=name, suggestion=better)
        elif survey.names[name] > 1:
            report.error("reference_ambiguous", at, name=name, count=survey.names[name])


def _check_expression(text: str, at: Place, report: Report) -> None:
    for mistake in expressions.mistakes(text):
        report.error(mistake.code, at, found=mistake.found or None, suggestion=mistake.better or None)
    if report.has_error("function_not_supported", at=at):
        # The dialect's own message about this cell says more than ours would.
        return
    for name in dict.fromkeys(expressions.function_names(text)):
        if name in vocabulary.FUNCTIONS:
            continue
        if name in vocabulary.APP_ONLY_FUNCTIONS:
            report.warning("function_app_only", at, function=name)
            continue
        habit = vocabulary.FUNCTION_HABITS.get(name.lower())
        near = habit or report.suggestion(name, vocabulary.FUNCTIONS)
        report.error("function_unknown", at, function=name, suggestion=near)


def _check_words(
    source: Source, table: Table, row: Row, column: Column, text: str, known: set[str], report: Report
) -> None:
    """Find question names without ${ } and filters on columns that the list does not have."""
    at = table.at(row, column)
    date = expressions.unquoted_date(text)
    if date:
        report.warning("date_without_quotes", at, date=date, suggestion=f"date('{date}')")
    words = dict.fromkeys(expressions.bare_names(text))
    if column.key != "choice_filter":
        for word in words:
            better = f"${{{word}}}" if word in known else None
            report.warning("name_without_braces", at, name=word, suggestion=better)
        return
    choices = source.get("choices")
    if choices is None or "_from_file" in table.value(row, "type") or "external" in table.value(row, "type"):
        return
    columns = {c.header for c in choices.columns.values()} | {c.key for c in choices.columns.values()}
    for word in words:
        if word not in columns:
            near = f"${{{word}}}" if word in known else report.suggestion(word, columns)
            report.warning("filter_column_unknown", at, column=word, suggestion=near)


def _check_default(table: Table, row: Row, text: str, at: Place, report: Report) -> None:
    """A default such as "Dhaka - North" is read as a subtraction."""
    if "${" in text or "(" in text or re.search(r"\d", text):
        return
    if default_is_dynamic(text, table.value(row, "type")):
        report.warning("default_read_as_formula", at, text=text)


def check_entities(source: Source, survey: Survey, made: set[str], report: Report) -> None:
    """
    Every row of the sheet "entities" is in the finished form, which writes to the lists `made`, or it is said why not.

    A row stands beside the answers that go into it. When something is said of it that is asked in a repeat further
    inside, pyxform may find no place for the row, and then it leaves it out without a word.
    """
    table = source.get("entities")
    for row in table.filled() if table else ():
        list_name = table.value(row, "list_name")
        if list_name in made:
            continue
        _check_inner_repeats(table, row, source, survey, report)
        if not report.has_error("entity_inner_repeat", at=table.at(row)):
            report.error("entity_left_out", table.at(row, "list_name"), list=list_name)


def _check_inner_repeats(table: Table, row: Row, source: Source, survey: Survey, report: Report) -> None:
    list_name = table.value(row, "list_name")
    beside = survey.saved_in.get(list_name, survey.saved_in.get("", ()))
    types = {source.survey.value(one, "name"): source.survey.value(one, "type") for one in source.survey.filled()}
    for key in _SAID_OF_ROWS:
        for name in dict.fromkeys(expressions.references(table.value(row, key))):
            around = survey.repeats_around.get(name, ())
            inside = around[len(beside) :]
            if not inside or around[: len(beside)] != beside or survey.names[name] > 1:
                continue
            way = survey.parents[name][survey.parents[name].index(inside[0]) + 1 :] + (name,)
            report.error(
                "entity_inner_repeat",
                table.at(row, key),
                list=list_name,
                column=key,
                name=name,
                repeat=inside[0],
                example=_first_of(inside, way) if key == "entity_id" else _all_of(name, types[name]),
            )


def _all_of(name: str, type_: str) -> str:
    """All answers to a question in one value, for a calculation outside of its repeat."""
    if type_ in ("integer", "decimal", "range"):
        return f"sum(${{{name}}})"
    return f"count(${{{name}}})" if RE_BEGIN_CONTROL.search(type_) else f"join(', ', ${{{name}}})"


def _first_of(repeats: tuple[str, ...], way: tuple[str, ...]) -> str:
    """The answer in the first entry, as several IDs in one text are no ID. `way` leads there from the outer repeat."""
    steps = (f"{step}[position() = 1]" if step in repeats else step for step in way)
    return f"${{{repeats[0]}}}[position() = 1]/{'/'.join(steps)}"


def check_languages(source: Source, report: Report) -> None:
    """Every text needs every language the form uses."""
    form_languages: dict[str | None, None] = {}
    for role in ("survey", "choices"):
        table = source.get(role)
        if table:
            for column in table.columns.values():
                if column.key in (*vocabulary.TEXT_KEYS, *vocabulary.MEDIA_KEYS) and _in_use(table, column):
                    form_languages.setdefault(column.language)
    if len(form_languages) < 2:
        return
    default = source.setting("default_language")
    if None in form_languages and default not in form_languages:
        report.hint("language_not_named", source.survey.at(None, "label"), column="label")
    if default and default not in form_languages:
        near = vocabulary.nearest(default, tuple(n for n in form_languages if n))
        settings = source.tables["settings"]
        at = settings.at(settings.rows[0], "default_language")
        report.warning("default_language_unknown", at, language=default, suggestion=near)
    for role in ("survey", "choices"):
        table = source.get(role)
        if table:
            _check_sheet_languages(table, form_languages, default, report)


def _in_use(table: Table, column: Column) -> bool:
    return any(column.header in row.cells for row in table.rows)


def _check_sheet_languages(
    table: Table, languages: dict[str | None, None], default: str, report: Report
) -> None:
    for key in (*vocabulary.TEXT_KEYS, *vocabulary.MEDIA_KEYS):
        columns = [c for c in table.with_key(key) if _in_use(table, c)]
        if not columns:
            continue
        have = {c.language: c for c in columns}
        if len(have) == 1 and None in have and key in vocabulary.MEDIA_KEYS:
            # One picture for all languages is a normal choice, not an omission.
            continue
        for language in languages:
            named = language or default or "default"
            column = have.get(language)
            if column is None:
                if language is None and default in have:
                    continue
                report.warning(
                    "translation_column_missing", table.at(None, columns[0]), language=named, column=key
                )
                continue
            gaps = [
                row
                for row in table.filled()
                if column.header not in row.cells and any(c.header in row.cells for c in columns)
            ]
            if gaps:
                report.warning(
                    "translation_missing",
                    table.at(gaps[0], column),
                    language=named,
                    column=key,
                    count=len(gaps),
                    also=[table.at(row, column) for row in gaps[1 : _ALSO + 1]],
                )


def check_translated_columns(source: Source, report: Report) -> None:
    """Only texts, pictures and sounds have languages; pyxform fails or writes nonsense for the rest."""
    for table in source.tables.values():
        for column in list(table.columns.values()):
            if column.language is None:
                continue
            at = table.at(None, column)
            if column.key in TRANSLATED and table.role != "entities":
                if "::" in column.language and _in_use(table, column):
                    report.error("column_two_languages", at, column=column.header)
            elif _in_use(table, column):
                better = column.header.removesuffix(column.language).rstrip(": ")
                report.error("column_not_translated", at, column=column.header, suggestion=better)
            else:
                table.drop_column(column)


def check_columns(source: Source, report: Report) -> None:
    """Point out columns that are misspelt or that nothing reads."""
    survey = source.survey
    for column in survey.columns.values():
        base = column.key.split("::", 1)[0]
        if base in vocabulary.SURVEY_COLUMNS or base in ("control", "media", "attribute"):
            continue
        _check_column(survey, column, vocabulary.SURVEY_COLUMNS, report)
    settings = source.get("settings")
    if settings:
        for column in settings.columns.values():
            if column.key.split("::", 1)[0] not in vocabulary.SETTINGS_COLUMNS:
                _check_column(settings, column, vocabulary.SETTINGS_COLUMNS, report)
    choices = source.get("choices")
    if choices and choices.columns:
        # Any other column of this sheet may serve a choice filter, so only a gap is a sign.
        missing = [k for k in ("list_name", "name", "label") if choices.column(k) is None]
        for column in choices.columns.values():
            # pyxform writes every column of this sheet as an XML element of the same name. It leaves
            # out names with spaces by itself, but other signs would give a broken form.
            name = column.key.split("::", 1)[0]
            if " " not in column.header and (not is_xml_tag(name) or unreadable_in_name(name)):
                report.error("choice_column_name", choices.at(None, column), column=column.header)
            if column.key in vocabulary.MEDIA_KEYS or column.key in ("list_name", "name", "label"):
                continue
            style = _LANGUAGE_STYLE.match(column.header)
            near = vocabulary.nearest(column.header, missing)
            if style or near:
                _check_column(choices, column, frozenset(missing), report)
        if "list_name" in missing or "name" in missing:
            for key in ("list_name", "name"):
                if key in missing and any(choices.filled()):
                    report.error("column_missing", choices.at(), column=key, sheet=choices.sheet)


def _check_column(table: Table, column: Column, known: frozenset[str], report: Report) -> None:
    at = table.at(None, column)
    style = _LANGUAGE_STYLE.match(column.header)
    if style:
        better = f"{style[1].lower().replace(' ', '_')}::{style['language'].strip()}"
        report.warning("column_language_style", at, column=column.header, suggestion=better)
        return
    near = vocabulary.nearest(column.header, known)
    if near and table.column(near) is None:
        report.warning("column_misspelt", at, column=column.header, suggestion=near)
    else:
        report.hint("column_ignored", at, column=column.header)


def check_appearances(source: Source, report: Report) -> None:
    table = source.survey
    for row in table.filled():
        text = table.value(row, "appearance")
        # An app or a printer takes what follows; it is not a list of words.
        if not text or "(" in text or "$" in text or text.startswith(("ex:", "intent:", "printer:")):
            continue
        for word in text.split():
            if not vocabulary.is_known_appearance(word):
                near = report.suggestion(word, vocabulary.APPEARANCES)
                at = table.at(row, "appearance")
                report.hint("appearance_unknown", at, appearance=word, suggestion=near)
