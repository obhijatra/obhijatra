# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Finds questions that wait for each other's answers.

pyxform converts such a form, but neither ODK's phone app nor its web engine opens it. A calculation
with a trigger is no rule that always holds but something done when another answer is given, so it
waits for nothing: a counter may add to itself, and two fields may each be worked out from the other.
"""

from dataclasses import dataclass

from . import expressions
from .check_survey import Survey, is_disabled
from .report import Place, Report
from .source import Source

# A constraint is not among them: it is looked at after the answer is given.
_WORKED_OUT_EARLY = ("calculation", "relevant", "read_only", "required")


@dataclass(frozen=True, slots=True)
class _Rule:
    """One expression of a question or group, and the answers it needs."""

    owner: str
    at: Place
    needs: tuple[str, ...]
    # A group that is hidden hides everything in it, so what is inside waits for this rule as well.
    covers_inside: bool


def check_circles(source: Source, survey: Survey, report: Report) -> None:
    rules = []
    for rule in _rules(source, survey):
        own = next((name for name in rule.needs if _is_own(rule, name, survey)), None)
        if own is None:
            rules.append(rule)
        elif own in (".", rule.owner):
            report.error("reference_to_itself", rule.at, name=rule.owner)
        else:
            report.error("reference_circle", rule.at, name=rule.owner, other=own)
    waits_for = _connections(rules, survey)
    waited_for = _reversed(waits_for)
    # A rule that waits for nothing can be worked out, and then it no longer keeps others waiting.
    # What is left in the end is in a circle or waits for one; the same from the other side drops
    # the ones that only wait.
    in_circle = _left_over(waits_for, waited_for) & _left_over(waited_for, waits_for)
    for number in sorted(in_circle):
        rule = rules[number]
        other = next(name for to, name in waits_for[number].items() if to in in_circle)
        report.error("reference_circle", rule.at, name=rule.owner, other=other)


def _rules(source: Source, survey: Survey) -> list[_Rule]:
    table = source.survey
    rules = []
    for column in table.columns.values():
        if column.key not in _WORKED_OUT_EARLY:
            continue
        for row in table.filled():
            needs = tuple(dict.fromkeys(expressions.answers_needed(row.cells.get(column.header, ""))))
            # A name that stands for several questions has its own message.
            needs = tuple(name for name in needs if name == "." or survey.names[name] == 1)
            is_action = column.key == "calculation" and table.value(row, "trigger") != ""
            if needs and not is_action and not is_disabled(table, row):
                name = table.value(row, "name")
                rules.append(_Rule(name, table.at(row, column), needs, column.key == "relevant"))
    return rules


def _is_own(rule: _Rule, name: str, survey: Survey) -> bool:
    if name == ".":
        return True
    inside = rule.covers_inside and rule.owner in survey.parents.get(name, ())
    return survey.names[rule.owner] == 1 and (name == rule.owner or inside)


# For every rule, the rules it is connected to and the answer that connects them.
_Connections = list[dict[int, str]]


def _connections(rules: list[_Rule], survey: Survey) -> _Connections:
    """Which rules each rule waits for: those that decide about an answer it needs."""
    of_question: dict[str, list[int]] = {}
    of_group: dict[str, list[int]] = {}
    for number, rule in enumerate(rules):
        if survey.names[rule.owner] == 1:
            of_question.setdefault(rule.owner, []).append(number)
            if rule.covers_inside:
                of_group.setdefault(rule.owner, []).append(number)
    connections: _Connections = []
    for rule in rules:
        waits_for: dict[int, str] = {}
        for name in rule.needs:
            deciding = list(of_question.get(name, ()))
            for group in survey.parents.get(name, ()):
                deciding += of_group.get(group, ())
            for number in deciding:
                waits_for.setdefault(number, name)
        connections.append(waits_for)
    return connections


def _reversed(connections: _Connections) -> _Connections:
    back: _Connections = [{} for _ in connections]
    for number, others in enumerate(connections):
        for other, name in others.items():
            back[other][number] = name
    return back


def _left_over(connections: _Connections, back: _Connections) -> set[int]:
    """The rules that remain when those without connections are taken away again and again."""
    open_ends = [len(others) for others in connections]
    free = [number for number, count in enumerate(open_ends) if count == 0]
    left = set(range(len(connections)))
    while free:
        number = free.pop()
        left.discard(number)
        for other in back[number]:
            open_ends[other] -= 1
            if open_ends[other] == 0:
                free.append(other)
    return left
