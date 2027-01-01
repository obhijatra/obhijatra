# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Reading and writing spreadsheet files, among them files made to do harm."""

import datetime
import io
import json
import unittest
import zipfile
from typing import Any
from unittest import mock

from obhijatra_converter import api, limits
from obhijatra_converter.convert import convert
from obhijatra_converter.model import SCHEMA
from obhijatra_converter.read import read_workbook
from obhijatra_converter.report import ConverterError
from obhijatra_converter.write import check_workbook, write_workbook
from openpyxl import Workbook
from openpyxl.worksheet.formula import ArrayFormula
from pyxform.errors import PyXFormError
from pyxform.xls2json_backends import xlsx_to_dict
from samples import BROKEN, GOOD, spreadsheet

_OLE = b"\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"
_BOMB = """<!DOCTYPE x [<!ENTITY a "aaaaaaaaaa"><!ENTITY b "&a;&a;&a;&a;&a;&a;&a;&a;&a;&a;">]>"""
_OUTSIDE = """<!DOCTYPE x [<!ENTITY b SYSTEM "file:///etc/passwd">]>"""


def _book() -> Workbook:
    book = Workbook()
    book.active.title = "survey"
    for row in (["type", "name", "label"], ["text", "a", "One"]):
        book.active.append(row)
    return book


def _bytes(book: Workbook) -> bytes:
    target = io.BytesIO()
    book.save(target)
    return target.getvalue()


def _small() -> bytes:
    """A small workbook from our own writer; unlike openpyxl's it has a table of shared texts."""
    return write_workbook(read_workbook(_bytes(_book())))


def _zip(files: dict[str, bytes | str]) -> bytes:
    target = io.BytesIO()
    with zipfile.ZipFile(target, "w", zipfile.ZIP_DEFLATED) as archive:
        for name, content in files.items():
            archive.writestr(name, content)
    return target.getvalue()


def _changed(data: bytes, name: str, old: str, new: str) -> bytes:
    """The same workbook with one of its parts altered."""
    with zipfile.ZipFile(io.BytesIO(data)) as archive:
        files: dict[str, bytes | str] = {n: archive.read(n) for n in archive.namelist()}
    part = files[name].decode() if isinstance(files[name], bytes) else ""
    assert old in part
    return _zip({**files, name: part.replace(old, new, 1)})


def _cells(data: bytes, sheet: int = 0) -> list[list[Any]]:
    return [row["cells"] for row in read_workbook(data)["sheets"][sheet]["rows"]]


class Reading(unittest.TestCase):
    def refused(self, code: str, data: bytes, name: str = "form.xlsx") -> ConverterError:
        with self.assertRaises(ConverterError) as caught:
            read_workbook(data, name)
        self.assertEqual(caught.exception.code, code)
        return caught.exception

    def test_other_kinds_of_file(self) -> None:
        self.refused("file_empty", b"")
        self.refused("file_is_csv", b"type,name,label\n", "form.CSV")
        self.refused("file_not_xlsx", b"%PDF-1.7", "form.pdf")
        self.refused("file_is_xls", _OLE + bytes(600))
        self.refused("file_password", _OLE + bytes(600) + "EncryptedPackage".encode("utf-16-le"))
        self.refused("file_is_ods", _zip({"mimetype": "x", "content.xml": "<x/>"}))
        self.refused("file_is_xlsb", _zip({"[Content_Types].xml": "<x/>", "xl/workbook.bin": "x"}))
        self.refused("file_not_xlsx", _zip({"photo.jpg": "x"}))
        self.refused("file_not_xlsx", _zip({"[Content_Types].xml": "<x/>", "word/document.xml": "<x/>"}))

    def test_damaged_files(self) -> None:
        good = _small()
        self.refused("file_damaged", good[: len(good) // 2])
        for name in ("xl/workbook.xml", "xl/worksheets/sheet1.xml", "xl/sharedStrings.xml", "xl/styles.xml"):
            with self.subTest(name):
                self.refused("file_damaged", _changed(good, name, "<", "<<"))
        middle = bytearray(good)
        for index in range(200, len(middle) - 1200, 97):
            middle[index] ^= 0xFF
        self.refused("file_damaged", bytes(middle))

    def test_entities_are_refused(self) -> None:
        good = _small()
        for declaration in (_BOMB, _OUTSIDE):
            for name in ("xl/workbook.xml", "xl/worksheets/sheet1.xml", "xl/sharedStrings.xml", "xl/styles.xml"):
                with self.subTest(name, declaration=declaration[:30]):
                    part = zipfile.ZipFile(io.BytesIO(good)).read(name).decode()
                    root = part.index("<", part.index("?>") if part.startswith("<?") else 0)
                    self.refused("file_damaged", _changed(good, name, part[root:], declaration + part[root:]))

    def test_a_workbook_with_macros_gives_the_same_form(self) -> None:
        plain = _bytes(_book())
        kind = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"
        with_macros = _changed(plain, "[Content_Types].xml", kind, "application/vnd.ms-excel.sheet.macroEnabled.main+xml")
        with zipfile.ZipFile(io.BytesIO(with_macros)) as archive:
            parts: dict[str, bytes | str] = {name: archive.read(name) for name in archive.namelist()}
        with_macros = _zip({**parts, "xl/vbaProject.bin": _OLE + bytes(600)})
        forms = [
            convert(read_workbook(data, name), {"today": "2026-12-26"})
            for data, name in ((plain, "visit.xlsx"), (with_macros, "visit.xlsm"))
        ]
        self.assertTrue(forms[0]["ok"])
        self.assertEqual(forms[1], forms[0])

    def test_sizes(self) -> None:
        good = _bytes(_book())
        with mock.patch.object(limits, "MAX_FILE_BYTES", 1000):
            self.refused("file_too_large", good)
        with mock.patch.object(limits, "MAX_UNPACKED_BYTES", 5000):
            self.refused("file_unpacks_too_large", good)
        with mock.patch.object(limits, "MAX_ENTRIES", 3):
            self.refused("file_unpacks_too_large", good)
        book = _book()
        book.create_sheet("two")
        book.create_sheet("three")
        with mock.patch.object(limits, "MAX_SHEETS", 2):
            self.refused("file_too_many_sheets", _bytes(book))
        book["two"]["A9"] = "far down"
        with mock.patch.object(limits, "MAX_ROWS", 7):
            self.assertEqual(self.refused("file_too_many_rows", _bytes(book)).at, {"sheet": "two"})
        with mock.patch.object(limits, "MAX_CELLS", 5):
            self.refused("file_too_many_rows", _bytes(book))
        book["three"]["Z1"] = "far right"
        with mock.patch.object(limits, "MAX_COLUMNS", 25):
            self.assertEqual(self.refused("file_too_many_columns", _bytes(book)).at, {"sheet": "three"})

    def test_a_zip_that_lies_about_its_size(self) -> None:
        book = _book()
        book.active["C3"] = "x" * 30_000
        data = bytearray(write_workbook(read_workbook(_bytes(book))))
        # The directory at the end of the file says that the sheet is 10 bytes long.
        with zipfile.ZipFile(io.BytesIO(data)) as archive:
            size = archive.getinfo("xl/sharedStrings.xml").file_size
        place = data.rindex(b"xl/sharedStrings.xml") - 46 + 24
        self.assertEqual(int.from_bytes(data[place : place + 4], "little"), size)
        data[place : place + 4] = (10).to_bytes(4, "little")
        self.refused("file_damaged", bytes(data))

    def test_cells_as_people_typed_them(self) -> None:
        book = _book()
        sheet = book.active
        values = ["1.0", 1.0, 1.5, True, " a\xa0b ", "‘smart’", "১২", datetime.datetime(2026, 12, 6)]
        for column, value in enumerate(values, 1):
            sheet.cell(3, column).value = value
        sheet["H3"].number_format = "d-mmm-yy"
        sheet["A4"], sheet["B4"], sheet["C4"] = 0.45, 1234.5, "#N/A"
        sheet["A4"].number_format, sheet["B4"].number_format = "0%", "#,##0.00"
        rows = _cells(_bytes(book))
        self.assertEqual(rows[1][0], "1.0")
        self.assertEqual(rows[1][1], {"t": "number", "v": "1"})
        self.assertEqual(rows[1][2], {"t": "number", "v": "1.5"})
        self.assertEqual(rows[1][3], {"t": "boolean", "v": "TRUE"})
        self.assertEqual(rows[1][4:7], [" a\xa0b ", "‘smart’", "১২"])
        date = {"t": "date", "v": "2026-12-06 00:00:00", "n": 46362, "shown": "6-Dec-26", "fmt": "d-mmm-yy"}
        self.assertEqual(rows[1][7], date)
        self.assertEqual(rows[2][0], {"t": "number", "v": "0.45", "shown": "45%", "fmt": "0%"})
        self.assertEqual(rows[2][1], {"t": "number", "v": "1234.5", "shown": "1,234.50", "fmt": "#,##0.00"})
        self.assertEqual(rows[2][2], {"t": "error", "v": "#N/A"})

    def test_formulas_keep_both_the_formula_and_its_result(self) -> None:
        book = _book()
        book.active["C3"] = '=UPPER("x")'
        book.active["C4"] = ArrayFormula("C4", "=SUM(A1:A2)")
        data = _bytes(book)
        self.assertEqual(_cells(data)[1][2], {"t": "text", "v": "", "f": '=UPPER("x")'})
        self.assertEqual(_cells(data)[2][2], {"t": "text", "v": "", "f": "=SUM(A1:A2)"})
        with_result = _changed(data, "xl/worksheets/sheet1.xml", "</f><v />", "</f><v>X</v>")
        with_result = _changed(with_result, "xl/worksheets/sheet1.xml", '<c r="C3"', '<c r="C3" t="str"')
        self.assertEqual(_cells(with_result)[1][2], {"t": "text", "v": "X", "f": '=UPPER("x")'})

    def test_same_cells_as_pyxform_reads(self) -> None:
        for sample in (*GOOD, *BROKEN):
            data = spreadsheet(sample)
            try:
                theirs = xlsx_to_dict(io.BytesIO(data))
            except PyXFormError:
                continue
            for sheet in read_workbook(data)["sheets"]:
                rows = theirs.get(sheet["role"])
                if rows is None or None in {c["header"] for c in sheet["columns"]}:
                    continue
                with self.subTest(sample.name, sheet=sheet["name"]):
                    self.assertEqual(_as_pyxform(sheet)[: len(rows)], rows)


def _as_pyxform(sheet: dict[str, Any]) -> list[dict[str, str]]:
    headers = [_value(column["header"]) for column in sheet["columns"]]
    return [
        {h: _value(c) for h, c in zip(headers, row["cells"], strict=False) if _value(c).strip()}
        for row in sheet["rows"]
    ]


def _value(cell: Any) -> str:
    # pyxform turns non-breaking spaces into plain ones as it reads; we do so later.
    return (cell["v"] if isinstance(cell, dict) else cell or "").replace("\xa0", " ")


class Writing(unittest.TestCase):
    def test_nothing_is_lost(self) -> None:
        book = _book()
        sheet = book.active
        sheet.append([None, "  x ", "a\r\nb <&> \" ' _x0041_", datetime.time(8, 30), datetime.timedelta(hours=30)])
        sheet.append([0.1 + 0.2, 1e21, -5, False, "#REF!", "=1+1"])
        sheet["A4"].number_format = "0.0 %"
        sheet["Z9"] = "far away"
        sheet.merge_cells("A6:B7")
        sheet.row_dimensions[2].hidden = True
        sheet.column_dimensions["B"].hidden = True
        notes = book.create_sheet("আমার নোট")
        notes["C3"] = "x"
        notes.sheet_state = "hidden"
        for data in (_bytes(book), *(spreadsheet(s) for s in (*GOOD, *BROKEN))):
            model = read_workbook(data, "form.xlsx")
            written = write_workbook(check_workbook(json.loads(json.dumps(model))))
            self.assertEqual(read_workbook(written, "form.xlsx"), model)
            self.assertEqual(write_workbook(model), written)

    def test_characters_that_no_spreadsheet_can_hold(self) -> None:
        model = {"schema": SCHEMA, "sheets": [{"name": "survey", "columns": [{"header": "a\x00\ud800b"}], "rows": []}]}
        read = read_workbook(write_workbook(check_workbook(model)))
        self.assertEqual(read["sheets"][0]["columns"], [{"header": "ab"}])

    def test_workbooks_that_break_the_rules(self) -> None:
        def sheet(**more: Any) -> dict[str, Any]:
            return {"name": "survey", "columns": [], "rows": [], **more}

        too_wide = [{"header": None}] * (limits.MAX_COLUMNS + 1)
        for code, sheets in {
            "workbook_invalid": [],
            "sheet_name_invalid": [sheet(name="a/b")],
            "sheet_name_duplicate": [sheet(), sheet(name="Survey")],
            "file_too_many_columns": [sheet(columns=too_wide)],
        }.items():
            self.wrong(code, {"schema": SCHEMA, "sheets": sheets})
        self.wrong("workbook_invalid", None)
        self.wrong("workbook_invalid", {"schema": "other/1", "sheets": [sheet()]})
        for rows in (None, [1], [{"cells": "ab"}], [{"cells": [1]}], [{"cells": [{"t": "odd", "v": ""}]}]):
            with self.subTest(rows=rows):
                self.wrong("workbook_invalid", {"schema": SCHEMA, "sheets": [sheet(rows=rows)]})

    def wrong(self, code: str, model: Any) -> None:
        problems, data = api.write_file(json.dumps(model))
        self.assertEqual([p["code"] for p in json.loads(problems)], [code])
        self.assertIsNone(data)
        answer = json.loads(api.convert_model(json.dumps(model), "{}"))
        self.assertEqual([p["code"] for p in answer["problems"]], [code])


if __name__ == "__main__":
    unittest.main()
