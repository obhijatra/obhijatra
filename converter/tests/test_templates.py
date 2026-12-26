# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""The spreadsheets that beginners start from."""

import io
import json
import unittest

import examples
import templates
from obhijatra_converter import vocabulary
from obhijatra_converter.convert import convert
from obhijatra_converter.model import sheet_with_role
from obhijatra_converter.read import read_workbook
from openpyxl import load_workbook

from .test_wording import wording

_FILES = templates.build({language: wording(language) for language in ("en", "bn")})


class Templates(unittest.TestCase):
    def test_same_files_every_time(self) -> None:
        self.assertEqual(templates.build({language: wording(language) for language in ("en", "bn")}), _FILES)
        names = ["blank-form.bn.xlsx", "blank-form.en.xlsx", "examples.json"]
        self.assertEqual(sorted(_FILES), [*names, "household-visit.xlsx", "question-types.xlsx"])

    def test_the_examples_have_nothing_to_correct(self) -> None:
        for name in ("household-visit.xlsx", "question-types.xlsx"):
            result = convert(read_workbook(_FILES[name]), {"files": []})
            self.assertTrue(result["ok"], result["problems"])
            self.assertEqual(result["warnings"], [])
            self.assertEqual([language["code"] for language in result["languages"]], ["en", "bn"])

    def test_every_type_is_explained_and_has_an_example(self) -> None:
        made = json.loads(_FILES["examples.json"])
        for example in made["examples"]:
            self.assertIn("<h:html", example["xform"])
            for row in example["rows"]:
                self.assertEqual(len(row), len(made["columns"]))
        # What the form notes by itself has nothing to try out.
        silent = {"start", "end", "today"}
        rules = {"required", "relevant", "constraint"}
        self.assertEqual(set(templates._TYPES) - silent, set(examples.EXAMPLES) - rules)
        for language in ("en", "bn"):
            texts = wording(language)
            for key in templates._TYPES:
                self.assertIn(f"guide_type_{key}", texts)

    def test_the_blank_form_only_lacks_questions(self) -> None:
        for language in ("en", "bn"):
            workbook = read_workbook(_FILES[f"blank-form.{language}.xlsx"])
            self.assertEqual([p["code"] for p in convert(workbook)["problems"]], ["survey_sheet_empty"])
            survey = sheet_with_role(workbook, "survey")
            survey["rows"] = [{"cells": ["text", "first_question", "What is your name?"]}]
            result = convert(workbook, {"fileName": "My first form.xlsx"})
            self.assertTrue(result["ok"], result["problems"])
            self.assertEqual(result["settings"]["formId"], "My_first_form")
            self.assertEqual({w["code"] for w in result["warnings"]}, {"form_title_missing"})

    def test_every_type_in_the_list_can_be_used(self) -> None:
        book = load_workbook(io.BytesIO(_FILES["blank-form.en.xlsx"]))
        rules = {str(rule.sqref).split(":")[0]: rule for rule in book["survey"].data_validations.dataValidation}
        self.assertEqual(rules["A2"].type, "list")
        self.assertFalse(rules["A2"].showErrorMessage)
        guide, cells = rules["A2"].formula1.split("!")
        types = [cell.value for (cell,) in book[guide.strip("'")][cells.replace("$", "")]]
        self.assertGreater(len(types), 20)
        for type_ in types:
            self.assertIn(type_.split()[0], vocabulary.COMMON_TYPES)


if __name__ == "__main__":
    unittest.main()
