# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Every sample form gives what plain pyxform gives, or exactly the problems it was written for."""

import unittest
from typing import Any
from xml.etree.ElementTree import canonicalize

from obhijatra_converter import vocabulary
from obhijatra_converter.convert import convert
from obhijatra_converter.limits import MAX_GROUP_DEPTH
from obhijatra_converter.read import read_workbook
from samples import BROKEN, GOLDEN, GOOD, Sample, spreadsheet
from samples.sample import table

from .test_wording import PLACEHOLDER, wording

_ENGLISH = wording("en")


def _converted(sample: Sample) -> dict[str, Any]:
    options: dict[str, Any] = {"today": "2026-12-26"}
    if sample.files:
        options["files"] = list(sample.files)
    return convert(read_workbook(spreadsheet(sample), f"{sample.name}.xlsx"), options)


def _names(messages: list[dict[str, Any]]) -> list[str]:
    """The messages the way the samples write them: "code@sheet!cell"."""
    names = []
    for message in messages:
        at = message.get("at", {})
        sheet = f"@{at['sheet']}" if at else ""
        names.append(message["code"] + sheet + (f"!{at['cell']}" if "cell" in at else ""))
    return names


def _is(name: str, expected: str) -> bool:
    """A sample may leave out the cell, or the sheet and the cell."""
    return expected in (name, name.split("!")[0], name.split("@")[0])


class Samples(unittest.TestCase):
    maxDiff = 3000

    def test_good_forms_give_the_golden_xform(self) -> None:
        for sample in GOOD:
            with self.subTest(sample.name):
                result = _converted(sample)
                self.assertTrue(result["ok"], result["problems"])
                self.assertEqual(result["dialect"], sample.dialect)
                golden = (GOLDEN / f"{sample.name}.xml").read_text("utf-8")
                self.assertEqual(_lines(result["xform"]), _lines(golden))
                itemsets = GOLDEN / f"{sample.name}.itemsets.csv"
                expected = itemsets.read_bytes().decode() if itemsets.exists() else None
                self.assertEqual(result.get("itemsets"), expected)

    def test_messages_of_good_forms(self) -> None:
        for sample in GOOD:
            result = _converted(sample)
            for expected, messages in ((sample.warnings, result["warnings"]), (sample.changes, result["changes"])):
                names = _names(messages)
                for name in expected:
                    with self.subTest(sample.name, message=name):
                        self.assertTrue(any(_is(found, name) for found in names), names)

    def test_broken_forms_give_exactly_their_problems(self) -> None:
        for sample in BROKEN:
            with self.subTest(sample.name):
                result = _converted(sample)
                self.assertFalse(result["ok"])
                self.assertIsNone(result["xform"])
                found = _names(result["problems"])
                left = list(found)
                for expected in sample.problems:
                    match = next((name for name in left if _is(name, expected)), None)
                    self.assertIsNotNone(match, f"{expected} is not in {found}")
                    left.remove(match)
                self.assertEqual(left, [], "problems the sample does not expect")

    def test_every_message_can_be_said(self) -> None:
        for sample in (*GOOD, *BROKEN):
            result = _converted(sample)
            groups = (("problem", result["problems"]), ("problem", result["warnings"]), ("change", result["changes"]))
            for kind, messages in groups:
                for message in messages:
                    key = f"{kind}_{message['code']}"
                    with self.subTest(sample.name, message=key):
                        text = _ENGLISH[key] + _ENGLISH.get(f"{key}_fix", "")
                        self.assertLessEqual(set(PLACEHOLDER.findall(text)), set(message["args"]))

    def test_conversion_is_the_same_every_time(self) -> None:
        sample = next(s for s in GOOD if s.name == "all_settings")
        self.assertEqual(_converted(sample), _converted(sample))


    def test_groups_inside_groups(self) -> None:
        for depth, problems in ((MAX_GROUP_DEPTH, []), (MAX_GROUP_DEPTH + 1, ["nested_too_deep"])):
            begin = [f"begin_group | g{n} | Group {n}" for n in range(depth)]
            lines = ["type | name | label", *begin, "text | a | One", *["end_group"] * depth]
            result = _converted(Sample("deep", {"survey": "\n".join(lines)}))
            self.assertEqual([p["code"] for p in result["problems"]], problems)
            self.assertEqual(result["ok"], not problems)


class Coverage(unittest.TestCase):
    """The samples use everything the converter says it knows."""

    def test_types_appearances_and_functions(self) -> None:
        types: set[str] = set()
        appearances: set[str] = set()
        text = ""
        for sample in GOOD:
            survey = next(t for name, t in sample.sheets.items() if name.lower() == "survey")
            header, *rows = table(survey)
            for row in rows:
                for column, cell in zip(header, row, strict=False):
                    if cell and column == "type":
                        types |= {cell, cell.split()[0]}
                    elif cell and column == "appearance":
                        appearances |= set(cell.split())
                    text += f" {cell or ''}"
        self.assertEqual(set(vocabulary.COMMON_TYPES) - types, set())
        self.assertEqual(vocabulary.APPEARANCES - appearances, set())
        self.assertEqual({f for f in vocabulary.FUNCTIONS if f"{f}(" not in text}, set())


def _lines(xform: str) -> list[str]:
    """The form in its canonical spelling, one element a line, so that a difference can be read."""
    return canonicalize(xform).replace("><", ">\n<").split("\n")


if __name__ == "__main__":
    unittest.main()
