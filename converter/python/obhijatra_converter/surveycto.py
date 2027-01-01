# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""SurveyCTO spreadsheets: what has an exact ODK equal is translated, the rest is refused or ignored.

Written from SurveyCTO's public documentation. The rule for every feature is the same: translate it
only when the ODK form gives the same answers; refuse it when leaving it out would change answers;
otherwise leave it out and say so.
"""

import re
import string
from collections.abc import Callable

from pyxform import constants
from pyxform.xls2json import RE_BEGIN_CONTROL, RE_END_CONTROL

from . import expressions, vocabulary
from .check_survey import is_disabled
from .report import Place, Report
from .source import Row, Source, Table

# Fields about the interview itself that no ODK app records; no answer is lost without them.
_IGNORED_TYPES = re.compile(
    r"^(audio audit|speed violations (count|list|audit)|sensor_(statistic|stream)( .*)?|comments|caseid)$"
)
_OWN_TYPES = re.compile(r"^(calculate_here|text audit|enumerator)$")
_OWN_COLUMNS = {"accuracy_threshold", "minimum_seconds", "publishable", "response_note", "response_notes"}
_IGNORED_COLUMNS = {
    "publishable",
    "minimum_seconds",
    "minimum_seconds_message",
    "note",
    "response_note",
    "response_notes",
}
_CLOCK = {"now", "today", "random", "once", "uuid", "duration"}
_UNSUPPORTED = {
    "collect-is-phone-app",
    "de-duplicate",
    "device-info",
    "duration",
    "enumerator-id",
    "enumerator-name",
    "format-number",
    "geo-scatter",
    "hash",
    "item-index",
    "phone-call-duration",
    "phone-call-log",
    "plug-in-metadata",
    "rank-index",
    "rank-index-if",
    "rank-value",
    "relevant",
}
_TRANSLATED = {
    "choice-label",
    "count-if",
    "count-items",
    "distance-between",
    "empty",
    "index",
    "item-at",
    "item-present",
    "join-if",
    "linebreak",
    "lower",
    "max-if",
    "min-if",
    "short-geopoint",
    "sum-if",
    "upper",
    "username",
}
_WORDS = re.compile(r"[^\s(]+(?:\([^)]*\))?")
_LATIN_LOWER = string.ascii_lowercase + "àáâãäåæçèéêëìíîïðñòóôõöøùúûüýþ"
_LATIN_UPPER = string.ascii_uppercase + "ÀÁÂÃÄÅÆÇÈÉÊËÌÍÎÏÐÑÒÓÔÕÖØÙÚÛÜÝÞ"
_WORD_FOR_WORD = {
    "likert-mid": "likert",
    "likert-min": "likert",
    "month": "month-year",
    "numbers_decimal": "numbers numbers-decimal",
    "numbers_phone": "numbers numbers-phone",
    "show_formatted": "thousands-sep",
    "compact": "columns-pack no-buttons",
    "quickcompact": "columns-pack no-buttons quick",
}
# ODK apps show the question in their usual way instead.
_IGNORED_WORDS = re.compile(r"^(organized.*|table.+|intro|thankyou|custom-.*|show_buttons|choices)$")


class _NotSupported(Exception):
    """A function that has no exact equal here; the message carries the reason's code."""

    def __init__(self, function: str) -> None:
        super().__init__(function)
        self.function = function


def signs(source: Source) -> int:
    """How many things in the spreadsheet only SurveyCTO writes."""
    survey = source.survey
    found = sum(1 for c in survey.columns.values() if c.key in _OWN_COLUMNS)
    for row in survey.filled():
        type_ = survey.value(row, "type")
        if _OWN_TYPES.match(type_) or _IGNORED_TYPES.match(type_):
            found += 1
        if re.search(r"\b(numbers_phone|numbers_decimal|show_formatted|custom-\S+)", survey.value(row, "appearance")):
            found += 1
        for column in survey.columns.values():
            text = row.cells.get(column.header)
            if text and "(" in text and column.key in vocabulary.EXPRESSION_KEYS:
                found += sum(1 for f in expressions.function_names(text) if f in _TRANSLATED | _UNSUPPORTED)
    return found


def convert(source: Source, report: Report) -> None:
    _SurveyCto(source, report).run()


class _SurveyCto:
    def __init__(self, source: Source, report: Report) -> None:
        self.source = source
        self.table = source.survey
        self.report = report
        self.inside: dict[str, tuple[tuple[str, str], ...]] = {}
        self.username = ""

    def run(self) -> None:
        self._look_around()
        self._rows()
        self._columns()
        for row in self.table.filled():
            if not is_disabled(self.table, row):
                self._appearance(row)
        self._expressions()

    def _look_around(self) -> None:
        """Note which groups and repeats each field is in; many translations depend on it."""
        open_: list[tuple[str, str]] = []
        for row in self.table.filled():
            type_, name = self.table.value(row, "type"), self.table.value(row, "name")
            if RE_END_CONTROL.search(type_):
                if open_:
                    open_.pop()
                continue
            self.inside[name] = tuple(open_)
            if RE_BEGIN_CONTROL.search(type_):
                kind = "repeat" if type_.endswith("repeat") else "group"
                open_.append((kind, name))
            elif type_ == "username":
                self.username = name

    # Rows

    def _rows(self) -> None:
        rows, audits = [], 0
        for row in self.table.rows:
            type_ = self.table.value(row, "type")
            if is_disabled(self.table, row):
                rows.append(row)
            elif type_ == "text audit" and audits == 0 and not self._is_used(row):
                audits = 1
                rows.append(self._audit(row))
            elif type_ == "text audit" or _IGNORED_TYPES.match(type_):
                if self._leave_out(row, type_):
                    continue
                rows.append(self._stand_in(row, "hidden"))
            elif type_ == "enumerator":
                self._refuse_type(row, type_)
                rows.append(self._stand_in(row, "text"))
            else:
                self._keep(row, type_)
                rows.append(row)
        self.table.rows = rows

    def _is_used(self, row: Row) -> bool:
        name = self.table.value(row, "name")
        wanted = f"${{{name}}}"
        return bool(name) and any(wanted in text for r in self.table.rows for text in r.cells.values())

    def _stand_in(self, row: Row, type_: str) -> Row:
        """A plain field for a refused one, so that one refusal does not cause more messages."""
        copy = Row(row.number, dict(row.cells))
        self.table.put(copy, "type", type_)
        return copy

    def _leave_out(self, row: Row, type_: str) -> bool:
        at = self.table.at(row, "type")
        if self._is_used(row):
            name = self.table.value(row, "name")
            self.report.error("type_not_supported_but_used", at, type=type_, name=name)
            self.report.change("refused", "scto_type_refused", at, type=type_)
            return False
        self.report.warning("type_left_out", at, type=type_)
        self.report.change("ignored", "scto_type_left_out", at, type=type_)
        return True

    def _refuse_type(self, row: Row, type_: str) -> None:
        at = self.table.at(row, "type")
        self.report.error("type_not_supported", at, type=type_)
        self.report.change("refused", "scto_type_refused", at, type=type_)

    def _audit(self, row: Row) -> Row:
        at = self.table.at(row, "type")
        self.report.change("converted", "scto_text_audit", at, before="text audit", after="audit")
        audit = Row(row.number)
        self.table.put(audit, "type", "audit")
        self.table.put(audit, "name", "audit")
        return audit

    def _keep(self, row: Row, type_: str) -> None:
        at = self.table.at(row, "type")
        if type_ == "calculate_here":
            self.table.put(row, "type", "calculate")
            used = set(expressions.function_names(self.table.value(row, "calculation"))) & _CLOCK
            if used:
                # It would be worked out when the form opens, not when the person gets here.
                self.report.error("calculate_here_clock", at, function=f"{min(used)}()")
                self.report.change("refused", "scto_type_refused", at, type=type_)
                return
            self.report.change("converted", "scto_calculate_here", at, before=type_, after="calculate")
        elif type_ == "geopoint":
            self._geopoint(row)

    def _geopoint(self, row: Row) -> None:
        accuracy = self.table.value(row, "accuracy_threshold")
        if accuracy:
            at = self.table.at(row, "accuracy_threshold")
            after = f"capture-accuracy={accuracy}"
            parameters = self.table.value(row, "parameters")
            self.table.put(row, "parameters", f"{parameters} {after}".strip())
            self.table.put(row, "accuracy_threshold", "")
            self.report.change("converted", "scto_accuracy", at, before=accuracy, after=after)
        if "background" not in self.table.value(row, "appearance").split():
            return
        at = self.table.at(row, "appearance")
        if self._first_question(row) and not self.inside.get(self.table.value(row, "name")):
            for key in ("appearance", "label", "hint", "required", "parameters"):
                for column in self.table.with_key(key):
                    row.cells.pop(column.header, None)
            self.table.put(row, "type", "start-geopoint")
            self.report.change("converted", "scto_background_geopoint", at, before="background", after="start-geopoint")
        else:
            self.table.put(row, "appearance", "")
            self.report.error("background_geopoint_late", at)
            self.report.change("refused", "scto_appearance_refused", at, appearance="background")

    def _first_question(self, row: Row) -> bool:
        for other in self.table.filled():
            if other is row:
                return True
            type_ = self.table.value(other, "type")
            if type_ in vocabulary.INVISIBLE_TYPES or type_ in ("text audit", "calculate_here"):
                continue
            if not _IGNORED_TYPES.match(type_):
                return False
        return False

    # Columns

    def _columns(self) -> None:
        for column in list(self.table.columns.values()):
            if column.key in _IGNORED_COLUMNS:
                if any(column.header in r.cells for r in self.table.rows):
                    at = self.table.at(None, column)
                    self.report.change("ignored", "scto_column", at, column=column.header)
                self.table.drop_column(column)
            elif column.key == "accuracy_threshold" and all(column.header not in r.cells for r in self.table.rows):
                self.table.drop_column(column)

    # Appearances

    def _appearance(self, row: Row) -> None:
        text = self.table.value(row, "appearance")
        if not text:
            return
        at = self.table.at(row, "appearance")
        words: list[str] = []
        for word in _WORDS.findall(text):
            new = self._word(row, word, at)
            if new is None:
                self.report.change("ignored", "scto_appearance_left_out", at, appearance=word)
                self.report.hint("appearance_left_out", at, appearance=word)
            elif new:
                words.extend(w for w in new.split() if w not in words)
        self.table.put(row, "appearance", " ".join(words))

    def _word(self, row: Row, word: str, at: Place) -> str | None:
        """The ODK appearance for one word: None to leave it out, "" when it went elsewhere."""
        columns = re.fullmatch(r"(quick)?compact-(\d+)", word)
        if columns:
            new = f"columns-{columns[2]} no-buttons" + (" quick" if columns[1] else "")
        elif word == "randomized" or word.startswith("randomized("):
            return self._randomized(row, word, at)
        elif word.startswith("search("):
            self.report.warning("search_app_only", at)
            self.report.change("kept", "scto_search", at)
            return word
        elif _IGNORED_WORDS.match(word):
            return None
        else:
            new = _WORD_FOR_WORD.get(word, word)
        if new != word:
            self.report.change("converted", "scto_appearance", at, before=word, after=new)
        return new

    def _randomized(self, row: Row, word: str, at: Place) -> str | None:
        inner = word.partition("(")[2].removesuffix(")")
        numbers = [part.strip() for part in inner.split(",")] if inner.strip() else []
        if len(numbers) > 1 and numbers[:2] != ["0", "0"]:
            # ODK shuffles the whole list; "Other" must not land in the middle without a word.
            self.report.warning("randomize_fixed_choices", at, appearance=word)
            self.report.change("ignored", "scto_appearance_left_out", at, appearance=word)
            return ""
        seed = numbers[2] if len(numbers) > 2 else numbers[0] if len(numbers) == 1 else ""
        parameters = "randomize=true" + (f" seed={seed}" if seed else "")
        before = self.table.value(row, "parameters")
        self.table.put(row, "parameters", f"{before} {parameters}".strip())
        self.report.change("converted", "scto_appearance", at, before=word, after=parameters)
        return ""

    # Expressions

    def _expressions(self) -> None:
        for role in ("survey", "settings", "entities"):
            table = self.source.get(role)
            for row in table.filled() if table else ():
                for header, text in list(row.cells.items()):
                    if table and "(" in text and self._holds_expression(table, row, header):
                        self._expression(table, row, header, text)

    def _holds_expression(self, table: Table, row: Row, header: str) -> bool:
        if table.role == "survey" and is_disabled(table, row):
            return False
        key = table.columns[header].key
        if table.role == "settings":
            return key == "instance_name"
        if table.role == "entities":
            return key in vocabulary.ENTITY_EXPRESSION_KEYS or key == "label"
        return key in vocabulary.EXPRESSION_KEYS or key == "default"

    def _expression(self, table: Table, row: Row, header: str, text: str) -> None:
        at = table.at(row, table.columns[header])
        done: list[str] = []
        translate = _Translator(self.inside, self.username, self._place_of(table, row))

        def handler(name: str, arguments: list[str]) -> str | None:
            if name not in _TRANSLATED and name not in _UNSUPPORTED:
                return None
            new = translate.call(name, [a.strip() for a in arguments])
            done.append(name)
            return new

        try:
            new = expressions.rewrite(text, handler)
        except _NotSupported as refusal:
            self.report.error("function_not_supported", at, function=f"{refusal.function}()")
            self.report.change("refused", "scto_function_refused", at, function=f"{refusal.function}()")
            return
        except expressions.TooDeep:
            self.report.error("expression_too_deep", at)
            return
        if done:
            row.cells[header] = new
            self.report.change("converted", "scto_function", at, before=text, after=new)

    def _place_of(self, table: Table, row: Row) -> tuple[tuple[str, str], ...] | None:
        """The groups and repeats around a row; None on the other sheets."""
        if table.role != "survey":
            return None
        return self.inside.get(table.value(row, "name"), ())


class _Translator:
    """Writes one SurveyCTO function call in the functions ODK engines know."""

    def __init__(
        self,
        inside: dict[str, tuple[tuple[str, str], ...]],
        username: str,
        place: tuple[tuple[str, str], ...] | None,
    ) -> None:
        self.inside = inside
        self.username = username
        self.place = place

    def call(self, name: str, arguments: list[str]) -> str:
        methods: dict[str, tuple[int, Callable[..., str | None]]] = {
            "choice-label": (2, self._choice_label),
            "count-if": (2, self._count_if),
            "count-items": (2, lambda mark, items: self._items(mark, f"count-selected({items})")),
            "distance-between": (2, lambda one, other: f"distance({one}, {other})"),
            "empty": (1, lambda field: f"({field} = '')"),
            "index": (0, self._index),
            "item-at": (3, lambda mark, items, n: self._items(mark, f"selected-at({items}, {n})")),
            "item-present": (3, lambda mark, items, v: self._items(mark, f"selected({items}, {v})")),
            "join-if": (3, lambda mark, field, test: self._each("join", field, test, f"{mark}, ")),
            "linebreak": (0, lambda: "'\n'"),
            "lower": (1, lambda text: f"translate({text}, '{_LATIN_UPPER}', '{_LATIN_LOWER}')"),
            "max-if": (2, lambda field, test: self._each("max", field, test)),
            "min-if": (2, lambda field, test: self._each("min", field, test)),
            "short-geopoint": (1, lambda p: f"concat(selected-at({p}, 0), ' ', selected-at({p}, 1))"),
            "sum-if": (2, lambda field, test: self._each("sum", field, test)),
            "upper": (1, lambda text: f"translate({text}, '{_LATIN_LOWER}', '{_LATIN_UPPER}')"),
            "username": (0, lambda: f"${{{self.username}}}" if self.username else None),
        }
        count, method = methods.get(name, (-1, None))
        result = method(*arguments) if method and count == len(arguments) else None
        if result is None:
            raise _NotSupported(name)
        return result

    def _index(self) -> str | None:
        kinds = [kind for kind, _ in self.place or ()]
        if constants.REPEAT not in kinds:
            return None
        steps = kinds[::-1].index(constants.REPEAT) + 1
        return f"position({'/'.join(['..'] * steps)})"

    def _choice_label(self, field: str, value: str) -> str | None:
        name = expressions.only_reference(field)
        return f"jr:choice-name({value}, '${{{name}}}')" if name else None

    def _items(self, mark: str, call: str) -> str | None:
        # ODK's lists are separated by spaces; for commas there is no function.
        return call if expressions.literal(mark) == " " else None

    def _count_if(self, repeat: str, test: str) -> str | None:
        name = expressions.only_reference(repeat)
        if not name or not self._outside(name):
            return None
        return f"count(${{{name}}}[{self._relative(test, name)}])"

    def _each(self, function: str, field: str, test: str, first: str = "") -> str | None:
        name = expressions.only_reference(field)
        repeats = [n for kind, n in self.inside.get(name or "", ()) if kind == constants.REPEAT]
        if not name or not repeats or not self._outside(repeats[-1]):
            return None
        path = self._path(name, repeats[-1]).removeprefix("./")
        return f"{function}({first}${{{repeats[-1]}}}[{self._relative(test, repeats[-1])}]/{path})"

    def _outside(self, repeat: str) -> bool:
        """From inside a repeat, ${repeat} means only the current one, so the sum would be wrong."""
        return self.place is not None and all(name != repeat for _, name in self.place)

    def _path(self, field: str, repeat: str) -> str:
        around = [name for _, name in self.inside[field]]
        return "/".join([".", *around[around.index(repeat) + 1 :], field])

    def _relative(self, test: str, repeat: str) -> str:
        """In a condition about each repeat, its own fields are written from where it stands."""

        def replace(match: re.Match[str]) -> str:
            name = match[1]
            is_own = any(n == repeat for _, n in self.inside.get(name, ()))
            return self._path(name, repeat) if is_own else match[0]

        return re.sub(r"\$\{([^}]+)\}", replace, test)
