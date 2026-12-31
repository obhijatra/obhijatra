# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""KoboToolbox spreadsheets: rating tables, rankings and matrices become plain ODK questions.

Written from Kobo's public help pages. Kobo's own bookkeeping columns stay in the workbook model and
are left out of the form.
"""

import re

from .report import Report
from .source import Column, Row, Source, Table

_TYPES = re.compile(r"^(begin|end)[ _](score|rank|kobomatrix)$|^(score|rank)__(row|level)$")
_PRIVATE_COLUMNS = re.compile(r"^(\$.*|kuid|tags|hxl|hxl::.*|kobo--.*)$")
_RANK_MESSAGE = "Items cannot be selected more than once"


def signs(source: Source) -> int:
    """How many things in the spreadsheet only KoboToolbox writes."""
    survey = source.survey
    found = sum(1 for c in survey.columns if c.startswith(("$", "kobo--")) or c == "kuid")
    found += sum(1 for r in survey.filled() if _TYPES.match(survey.value(r, "type")))
    return found + sum(1 for name in source.sheet_names if name.startswith("kobo--"))


def convert(source: Source, report: Report) -> None:
    _Kobo(source, report).run()


class _Kobo:
    def __init__(self, source: Source, report: Report) -> None:
        self.source = source
        self.table = source.survey
        self.report = report

    def run(self) -> None:
        rows, out = self.table.rows, []
        position = 0
        while position < len(rows):
            match = _TYPES.match(self.table.value(rows[position], "type"))
            if not match or match[1] != "begin":
                out.append(rows[position])
                position += 1
                continue
            end = self._end_of(position, match[2])
            if end is None:
                at = self.table.at(rows[position], "type")
                name = self.table.value(rows[position], "name")
                self.report.error("begin_without_end", at, kind=match[2], name=name)
                position += 1
                continue
            build = {"score": self._score, "rank": self._rank, "kobomatrix": self._matrix}[match[2]]
            out.extend(build(rows[position], rows[position + 1 : end], rows[end]))
            position = end + 1
        self.table.rows = out
        self._drop_private_columns()

    def _end_of(self, start: int, kind: str) -> int | None:
        for index in range(start + 1, len(self.table.rows)):
            match = _TYPES.match(self.table.value(self.table.rows[index], "type"))
            if match and match[1] == "end" and match[2] == kind:
                return index
            if match and match[1]:
                return None
        return None

    def _score(self, begin: Row, inside: list[Row], end: Row) -> list[Row]:
        """One question per line, all with the same choices, shown as a table."""
        list_name = self.table.value(begin, "kobo--score-choices")
        if not list_name:
            return self._without_list(begin, inside, end, "kobo--score-choices")
        header = self._copy(begin, f"select_one {list_name}", f"{self.table.value(begin, 'name')}_header", "label")
        self.table.put(header, "relevant", "")
        rows = [self._group(begin), header]
        for row in inside:
            if self.table.value(row, "type") == "score__row":
                row = self._copy(row, f"select_one {list_name}", None, "list-nolabel")
            rows.append(row)
        self._converted(begin, "kobo_score")
        return [*rows, self._end_group(end)]

    def _rank(self, begin: Row, inside: list[Row], end: Row) -> list[Row]:
        """One question per place in the ranking; the same item cannot take two places."""
        list_name = self.table.value(begin, "kobo--rank-items")
        if not list_name:
            return self._without_list(begin, inside, end, "kobo--rank-items")
        message = self.table.value(begin, "kobo--rank-constraint-message") or _RANK_MESSAGE
        levels = [r for r in inside if self.table.value(r, "type") == "rank__level"]
        names = [self.table.value(r, "name") for r in levels]
        label = self._copy(begin, "note", f"{self.table.value(begin, 'name')}_label", "")
        self.table.put(label, "relevant", "")
        self.table.put(label, "required", "")
        rows = [self._group(begin), label]
        for row in inside:
            if row in levels:
                name = self.table.value(row, "name")
                row = self._copy(row, f"select_one {list_name}", None, "minimal")
                others = [f". != ${{{other}}}" for other in names if other and other != name]
                if others:
                    self.table.put(row, "constraint", " and ".join(others))
                    self.table.put(row, "constraint_message", message)
            rows.append(row)
        self._converted(begin, "kobo_rank")
        return [*rows, self._end_group(end)]

    def _matrix(self, begin: Row, inside: list[Row], end: Row) -> list[Row]:
        """Every question once for every line of the matrix, in a group per line."""
        list_name = self.table.value(begin, "kobo--matrix_list")
        choices = self.source.get("choices")
        lines = [r for r in choices.filled() if choices.value(r, "list_name") == list_name] if choices else []
        if not list_name or not lines:
            return self._without_list(begin, inside, end, "kobo--matrix_list")
        assert choices is not None
        self.source.lists_unfolded.add(list_name)
        group_name = self.table.value(begin, "name")
        own_names = {self.table.value(r, "name") for r in inside} - {""}
        rows = [self._group(begin)]
        for line in lines:
            item = choices.value(line, "name")
            header = Row(begin.number)
            self.table.put(header, "type", "begin_group")
            self.table.put(header, "name", f"{group_name}_{item}")
            self._copy_labels(choices, line, header)
            rows.append(header)
            for question in inside:
                rows.append(self._for_line(question, item, own_names))
            rows.append(self._end_group(end))
        self._converted(begin, "kobo_matrix")
        return [*rows, self._end_group(end)]

    def _without_list(self, begin: Row, inside: list[Row], end: Row, column: str) -> list[Row]:
        """Report the one real mistake; as notes, the rows then cause no messages of their own."""
        self.report.error("kobo_list_missing", self.table.at(begin, "type"), column=column)
        notes = [self._copy(row, "note", None, "") for row in inside]
        return [self._group(begin), *notes, self._end_group(end)]

    def _for_line(self, question: Row, item: str, own_names: set[str]) -> Row:
        def rename(match: re.Match[str]) -> str:
            return f"${{{item}_{match[1]}}}" if match[1] in own_names else match[0]

        cells = {h: re.sub(r"\$\{([^}]+)\}", rename, text) for h, text in question.cells.items()}
        row = Row(question.number, cells)
        name = self.table.value(row, "name")
        if name:
            self.table.put(row, "name", f"{item}_{name}")
        return row

    def _copy_labels(self, choices: Table, line: Row, header: Row) -> None:
        for column in choices.with_key("label"):
            text = line.cells.get(column.header)
            if text:
                target = self.table.column("label", column.language) if column.language else None
                target = target or self._label_column(column)
                header.cells[target.header] = text

    def _label_column(self, column: Column) -> Column:
        for own in self.table.with_key("label"):
            if own.language == column.language:
                return own
        return self.table.add_column(f"label::{column.language}" if column.language else "label")

    def _group(self, begin: Row) -> Row:
        return self._copy(begin, "begin_group", None, "field-list", keep_required=False)

    def _end_group(self, end: Row) -> Row:
        row = Row(end.number)
        self.table.put(row, "type", "end_group")
        return row

    def _copy(
        self, row: Row, type_: str, name: str | None, appearance: str, *, keep_required: bool = True
    ) -> Row:
        copy = Row(row.number, dict(row.cells))
        self.table.put(copy, "type", type_)
        if name is not None:
            self.table.put(copy, "name", name)
        self.table.put(copy, "appearance", appearance)
        if not keep_required:
            self.table.put(copy, "required", "")
        return copy

    def _converted(self, begin: Row, code: str) -> None:
        name = self.table.value(begin, "name")
        self.report.change("converted", code, self.table.at(begin, "type"), name=name)

    def _drop_private_columns(self) -> None:
        for table in self.source.tables.values():
            for column in list(table.columns.values()):
                if _PRIVATE_COLUMNS.match(column.header):
                    self.report.change("ignored", "kobo_column", table.at(None, column), column=column.header)
                    table.drop_column(column)
