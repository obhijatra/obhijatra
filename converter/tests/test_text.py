# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""The small parts: number formats, formulas, names, versions and message limits."""

import copy
import datetime
import json
import unittest
from typing import Any

from obhijatra_converter import api, expressions, limits
from obhijatra_converter.check_survey import tidy_name
from obhijatra_converter.convert import convert, next_version
from obhijatra_converter.numfmt import shown_date, shown_number
from obhijatra_converter.read import read_workbook
from obhijatra_converter.report import Report
from obhijatra_converter.source import composed
from obhijatra_converter.vocabulary import FUNCTIONS, nearest
from samples.sample import Sample, spreadsheet

from . import ROOT

_SPELLING = ROOT.parent / "contracts" / "vectors" / "spelling.json"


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


class Spelling(unittest.TestCase):
    """The last letter of "হয়" can be typed as one sign, U+09DF, or as two that look the same."""

    ONE = "হ\u09df"
    TWO = "হ\u09af\u09bc"

    def test_text_is_kept_as_every_program_keeps_it(self) -> None:
        for example in json.loads(_SPELLING.read_text("utf-8"))["text"]:
            with self.subTest(example["name"]):
                self.assertEqual(composed(example["typed"]), example["kept"])
                self.assertEqual(composed(example["kept"]), example["kept"])

    def test_every_letter_with_a_dot_that_has_a_sign_of_its_own_stays_one(self) -> None:
        for letter in map(chr, range(0x0900, 0x0E00)):
            with self.subTest(f"U+{ord(letter):04X}"):
                self.assertEqual(composed(letter), letter)

    def test_a_form_is_the_same_however_its_letters_were_typed(self) -> None:
        def form(word: str) -> dict[str, str]:
            return {
                "survey": f"""
type                  | name     | label
select_one {word}     | {word}   | {word}
image                 | picture  | Picture
note                  | n        | ${{{word}}}""",
                "choices": f"list_name | name | label::Bangla (bn) {word} | image\n{word} | {word} | {word} | {word}.png",
            }

        files = [f"{self.TWO}.png"]
        results = [_convert(form(word), f"{word}.xlsx", files) for word in (self.ONE, self.TWO)]
        self.assertTrue(results[0]["ok"], results[0]["problems"])
        self.assertEqual(results[0], results[1])
        self.assertNotIn(self.TWO, results[0]["xform"])
        self.assertEqual(results[0]["settings"]["formId"], self.ONE)
        self.assertNotIn("media_file_missing", [w["code"] for w in results[0]["warnings"]])

    def test_a_range_of_letters_in_a_pattern_stays(self) -> None:
        for dda, yya in (("\u09dc", "\u09df"), ("\u09a1\u09bc", "\u09af\u09bc")):
            survey = f"type | name | label | constraint\ntext | a | A | regex(., '^[ক-হ{dda}-{yya}]+$')"
            result = _convert({"survey": survey})
            self.assertTrue(result["ok"], result["problems"])
            self.assertIn("^[ক-হ\u09dc-\u09df]+$", result["xform"])

    def test_a_question_is_found_whichever_way_its_name_was_typed(self) -> None:
        survey = f"type | name | label | relevant\ntext | {self.ONE} | A |\ntext | b | B | ${{{self.TWO}}} = 'x'"
        result = _convert({"survey": survey})
        self.assertTrue(result["ok"], result["problems"])

    def test_choices_that_only_look_different_to_a_program_are_the_same(self) -> None:
        survey = "type | name | label\nselect_one a | q | Q"
        choices = f"list_name | name | label\na | {self.ONE} | One\na | {self.TWO} | Two"
        result = _convert({"survey": survey, "choices": choices})
        self.assertIn("choice_duplicate", [p["code"] for p in result["problems"]])

    def test_the_workbook_and_a_file_keep_what_was_typed(self) -> None:
        survey = f"type | name | label\ntext | a | {self.ONE}"
        workbook = read_workbook(spreadsheet(Sample("typed", {"survey": survey})), f"{self.ONE}.xlsx")
        before = copy.deepcopy(workbook)
        convert(workbook, {"files": [f"{self.ONE}.png"]})
        self.assertEqual(workbook, before)
        self.assertIn(self.ONE, json.dumps(workbook, ensure_ascii=False))


def _convert(sheets: dict[str, str], name: str = "form.xlsx", files: list[str] | None = None) -> dict[str, Any]:
    workbook = read_workbook(spreadsheet(Sample("form", sheets), sheets), name)
    return convert(workbook, {"today": "2026-12-26", "files": files or []})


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
        self.assertEqual(tidy_name(" গ্রামের জরিপ (১) - নতুন "), "গ্রামের_জরিপ_১_-_নতুন")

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
