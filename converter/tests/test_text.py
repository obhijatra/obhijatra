# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""The small parts: number formats, formulas, names, versions and message limits."""

import datetime
import json
import unittest

from obhijatra_converter import api, expressions, limits
from obhijatra_converter.check_survey import tidy_name
from obhijatra_converter.convert import next_version
from obhijatra_converter.numfmt import shown_date, shown_number
from obhijatra_converter.report import Report
from obhijatra_converter.vocabulary import FUNCTIONS, nearest


class NumberFormats(unittest.TestCase):
    def test_numbers(self) -> None:
        for value, number_format, shown in (
            (0.45, "0%", "45%"),
            (1234.5, "#,##0.00", "1,234.50"),
            (5, "000", "005"),
            (-3.5, "0.0;(0.0)", "(3.5)"),
            (12, '"Tk "0', "Tk 12"),
            (5, "[Red]0", "5"),
            (0.1 + 0.2, "General", "0.3"),
            (1 / 3, "General", "0.333333333"),
            (1e21, "General", "1E+21"),
            (0.5, "# ?/?", None),
            (3, "0.00E+00", None),
        ):
            with self.subTest(number_format, value=value):
                self.assertEqual(shown_number(value, number_format), shown)

    def test_dates(self) -> None:
        moment = datetime.datetime(2026, 12, 6, 8, 5)
        for value, number_format, shown in (
            (moment, "d-mmm-yy", "6-Dec-26"),
            (moment, "dd/mm/yyyy hh:mm", "06/12/2026 08:05"),
            (moment, "[$-809]dddd, d mmmm yyyy", "Sunday, 6 December 2026"),
            (datetime.time(8, 30), "h:mm AM/PM", "8:30 AM"),
            (datetime.timedelta(hours=30), "[h]:mm:ss", None),
        ):
            with self.subTest(number_format):
                self.assertEqual(shown_date(value, number_format), shown)


class Expressions(unittest.TestCase):
    def test_calls_are_rewritten_from_the_inside(self) -> None:
        def handler(name: str, arguments: list[str]) -> str | None:
            return f"<{name}:{'|'.join(a.strip() for a in arguments)}>" if name in ("index", "count-if") else None

        for before, after in (
            ("count-if(${r}, ${b} > index( ))+1", "<count-if:${r}|${b} > <index:>>+1"),
            ("if('x,y(index()' = 'a', index(), 3)", "if('x,y(index()' = 'a', <index:>, 3)"),
            ("not (true()) and (1)", "not (true()) and (1)"),
            ("index(", "index("),
        ):
            with self.subTest(before):
                self.assertEqual(expressions.rewrite(before, handler), after)

    def test_mistakes(self) -> None:
        for text, code, found in (
            ("a == b", "expression_operator", "=="),
            ("a && b", "expression_operator", "&&"),
            ("${a} = 'x", "expression_quote_open", "'"),
            ("if(${a}, 1, 2", "expression_bracket_open", "("),
            ("${a}) > 1", "expression_bracket_extra", ")"),
            ("5 % 2", "expression_operator", "%"),
        ):
            with self.subTest(text):
                self.assertEqual([(m.code, m.found) for m in expressions.mistakes(text)], [(code, found)])
        for text in (". >= 0 and . <= 10", "/data/a[position(..) = 1]/b", "5 mod 2 != 1", "'it is %'", "@x | y"):
            with self.subTest(text):
                self.assertEqual(list(expressions.mistakes(text)), [])

    def test_deep_formulas_stop(self) -> None:
        deep = "(" * 5000 + "1" + ")" * 5000
        with self.assertRaises(expressions.TooDeep):
            expressions.rewrite(deep, lambda name, arguments: None)
        workbook = {
            "schema": "obhijatra-workbook/1",
            "sheets": [
                {
                    "name": "survey",
                    "columns": [{"header": h} for h in ("type", "name", "calculation")],
                    "rows": [{"cells": ["calculate", "a", deep]}],
                }
            ],
        }
        answer = json.loads(api.convert_model(json.dumps(workbook), "{}"))
        self.assertEqual([p["code"] for p in answer["problems"]], ["expression_too_deep"])


class Names(unittest.TestCase):
    def test_versions(self) -> None:
        today = datetime.date(2026, 12, 26)
        for previous, version in (
            ("", "2026122601"),
            ("2026122601", "2026122602"),
            ("2026122699", "2026122700"),
            ("2026010101", "2026122601"),
            ("2031010101", "2031010102"),
            ("v7", "2026122601"),
        ):
            with self.subTest(previous):
                self.assertEqual(next_version(today, previous), version)

    def test_names(self) -> None:
        self.assertEqual(tidy_name("first name"), "first_name")
        self.assertEqual(tidy_name("2nd"), "_2nd")
        self.assertEqual(tidy_name("???"), "")

    def test_nearest(self) -> None:
        self.assertEqual(nearest("agee", ["age", "name"]), "age")
        self.assertEqual(nearest("cuont-selected", FUNCTIONS), "count-selected")
        self.assertIsNone(nearest("house", ["age", "name"]))


class Messages(unittest.TestCase):
    def test_limits(self) -> None:
        report = Report()
        for number in range(limits.MAX_MESSAGES + 50):
            report.error("name_missing", None, number=number)
            report.change("kept", "scto_search")
        report.warning("row_skipped", None, text="x" * 500)
        report.warning("row_skipped", None, text="x" * 500)
        self.assertEqual(len(report.problems), limits.MAX_MESSAGES)
        self.assertEqual(len(report.changes), limits.MAX_MESSAGES)
        self.assertEqual([len(w["args"]["text"]) for w in report.warnings], [200])


if __name__ == "__main__":
    unittest.main()
