# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Sample forms with random damage, compared with what plain pyxform makes of the same file.

The converter may refuse more than pyxform does, always with a message of its own. It must never
accept a form that pyxform refuses, and never make another form out of the same spreadsheet.

RANDOM_FORMS and RANDOM_SEED in the environment try more forms, or others.
"""

import copy
import io
import os
import random
import unittest
from typing import Any
from xml.etree.ElementTree import ParseError, canonicalize

from obhijatra_converter.convert import convert
from obhijatra_converter.read import read_workbook
from obhijatra_converter.write import write_workbook
from pyxform.xls2xform import convert as plain_pyxform
from samples import BROKEN, GOOD, spreadsheet

_COUNT = int(os.environ.get("RANDOM_FORMS", "60"))
_SEED = int(os.environ.get("RANDOM_SEED", "1"))
_ODD_TEXTS = ("", " ", "x", "}", "$", "(", "'", '"', "<", "&", "::", ".", "\n", "ক", "ৎ", "😀", "0")
# Repairs of cells that pyxform drops or fails over, and values it does not fill in. The person is told.
_REPAIRS = {"single_colon", "line_break"}
_ADDITIONS = {"form_id", "version"}
_NOT_SAID_BY_US = {"converter_message", "converter_failed"}


class Damage:
    """Makes a few small mistakes in a workbook, as a hurried person might."""

    def __init__(self, seed: int, texts: list[str]) -> None:
        self.random = random.Random(seed)
        self.texts = texts

    def __call__(self, workbook: dict[str, Any]) -> dict[str, Any]:
        workbook = copy.deepcopy(workbook)
        for _ in range(self.random.randint(1, 3)):
            sheet = self.random.choice(workbook["sheets"])
            if sheet["rows"] and self.random.random() < 0.85:
                self._rows(sheet["rows"])
            elif sheet["columns"]:
                self._header(self.random.choice(sheet["columns"]))
        return workbook

    def _rows(self, rows: list[dict[str, Any]]) -> None:
        row = self.random.choice(rows)
        cells = row["cells"]
        kind = self.random.randrange(6)
        if kind == 0:
            rows.remove(row)
        elif kind == 1:
            rows.insert(self.random.randrange(len(rows)), copy.deepcopy(row))
        elif kind == 2:
            self.random.shuffle(rows)
        elif cells:
            index = self.random.randrange(len(cells))
            if kind == 3:
                cells[index] = None
            elif kind == 4:
                cells[index] = self.random.choice(self.texts)
            elif isinstance(cells[index], str):
                cells[index] = self._misspelt(cells[index])

    def _misspelt(self, text: str) -> str:
        at = self.random.randrange(len(text) + 1)
        return text[:at] + self.random.choice(_ODD_TEXTS) + text[at + self.random.randrange(2) :]

    def _header(self, column: dict[str, Any]) -> None:
        header = column.get("header")
        if isinstance(header, str):
            column["header"] = self.random.choice(
                (None, header.upper(), f"{header} ", header[:-1], f"{header}::French", self.random.choice(self.texts))
            )


class RandomForms(unittest.TestCase):
    def test_like_pyxform(self) -> None:
        forms = [read_workbook(spreadsheet(s)) for s in (*GOOD, *BROKEN)]
        cells = (c for f in forms for sheet in f["sheets"] for row in sheet["rows"] for c in row["cells"])
        damage = Damage(_SEED, [cell for cell in cells if isinstance(cell, str)])
        for number in range(_COUNT):
            data = write_workbook(damage(damage.random.choice(forms)))
            with self.subTest(number=number):
                self._compare(data)

    def _compare(self, data: bytes) -> None:
        result = convert(read_workbook(data), {"today": "2026-12-26"})
        codes = {problem["code"] for problem in result["problems"]}
        self.assertEqual(codes & _NOT_SAID_BY_US, set(), result["problems"])
        if not result["ok"]:
            self.assertNotEqual(codes, set())
            return
        changes = {change["code"] for change in result["changes"]}
        if result["dialect"] != "odk" or changes & _REPAIRS:
            return
        plain = plain_pyxform(io.BytesIO(data), file_type=".xlsx").xform
        if not changes & _ADDITIONS:
            self.assertEqual(_canonical(result["xform"]), _canonical(plain))


def _canonical(xform: str) -> str:
    try:
        return canonicalize(xform)
    except ParseError as failure:
        return str(failure)


if __name__ == "__main__":
    unittest.main()
