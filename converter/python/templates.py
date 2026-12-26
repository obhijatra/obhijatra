# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Used by converter/build.mjs only: makes the spreadsheets that beginners start from.

blank-form.<language>.xlsx has the sheets of an XLSForm without questions, a guide, a list of types
to pick from and a note at every column. household-visit.xlsx is a worked example in two languages;
the household in it is invented. The other two files are explained in examples.py.
"""

import re
import zipfile
from io import BytesIO
from typing import Any

import examples
from obhijatra_converter.write import pack
from openpyxl import Workbook
from openpyxl.styles import Alignment, Font, PatternFill
from openpyxl.utils import get_column_letter
from openpyxl.worksheet.datavalidation import DataValidation
from openpyxl.worksheet.properties import PageSetupProperties
from openpyxl.worksheet.worksheet import Worksheet

Wording = dict[str, str]

_LAST_ROW = 1000
_BOLD = Font(name="Calibri", size=11, bold=True)
_TITLE = Font(name="Calibri", size=16, bold=True)
_CODE = Font(name="Consolas", size=11)
_HEADER_FILL = PatternFill("solid", fgColor="E7EEF5")
_WRAP = Alignment(wrap_text=True, vertical="top")

# The columns of the blank form, with an example that the guide shows.
_SHEETS: dict[str, dict[str, str]] = {
    "survey": {
        "type": "select_one yes_no",
        "name": "has_children",
        "label": "Are there children in the house?",
        "hint": "Ask about everyone who sleeps here.",
        "required": "yes",
        "relevant": "${age} >= 18",
        "constraint": ". >= 0 and . <= 120",
        "constraint_message": "The age must be between 0 and 120.",
        "calculation": "${boys} + ${girls}",
        "default": "1",
        "choice_filter": "district = ${district}",
        "parameters": "max-pixels=1024",
        "appearance": "multiline",
        "repeat_count": "${member_count}",
    },
    "choices": {"list_name": "yes_no", "name": "yes", "label": "Yes"},
    "settings": {"form_title": "Household visit", "form_id": "household_visit", "version": "2026122601"},
}
# The wording of a column when its name means something else on this sheet.
_WORDED_AS = {("choices", "name"): "choice_name", ("choices", "label"): "choice_label"}
_TYPES = {
    "text": "text",
    "integer": "integer",
    "decimal": "decimal",
    "date": "date",
    "time": "time",
    "select_one": "select_one list_name",
    "select_multiple": "select_multiple list_name",
    "note": "note",
    "calculate": "calculate",
    "geopoint": "geopoint",
    "image": "image",
    "audio": "audio",
    "video": "video",
    "file": "file",
    "barcode": "barcode",
    "range": "range",
    "rank": "rank list_name",
    "group": "begin_group … end_group",
    "repeat": "begin_repeat … end_repeat",
    "start": "start",
    "end": "end",
    "today": "today",
}


def build(wording: dict[str, Wording]) -> dict[str, bytes]:
    """The files by name. wording has the texts of strings/converter.<language>.json by language."""
    files = {f"blank-form.{language}.xlsx": _blank_form(texts) for language, texts in wording.items()}
    more = {"question-types.xlsx": _question_types(), "examples.json": examples.as_json()}
    return {**files, "household-visit.xlsx": _household_visit(), **more}


def _blank_form(wording: Wording) -> bytes:
    book = Workbook()
    guide = book.active
    guide.title = wording["guide_sheet"]
    types = _write_guide(guide, wording)
    for name, columns in _SHEETS.items():
        sheet = book.create_sheet(name)
        _write_table(sheet, [list(columns)])
        for number, column in enumerate(columns, 1):
            _add_note(sheet, number, column, wording[_column_key(name, column)])
    survey = book["survey"]
    _add_choices(survey, "A", f"'{guide.title}'!{types}")
    _add_choices(survey, get_column_letter(list(_SHEETS["survey"]).index("required") + 1), '"yes,no"')
    return _saved(book)


def _column_key(sheet: str, column: str) -> str:
    return f"guide_column_{_WORDED_AS.get((sheet, column), column)}"


def _write_guide(sheet: Worksheet, wording: Wording) -> str:
    """Write the guide and return the range that lists the question types."""
    sheet.sheet_view.showGridLines = False
    sheet.sheet_properties.pageSetUpPr = PageSetupProperties(fitToPage=True)
    sheet.page_setup.fitToHeight = 0
    for letter, width in (("A", 28), ("B", 60), ("C", 38), ("D", 24)):
        sheet.column_dimensions[letter].width = width
    sheet.append([wording["guide_title"]])
    sheet["A1"].font = _TITLE
    steps = [wording[f"guide_step_{number}"] for number in range(1, 7)]
    for step in [*steps, wording["guide_step_languages"]]:
        sheet.append([step])
        row = sheet.max_row
        sheet.merge_cells(start_row=row, end_row=row, start_column=1, end_column=3)
        sheet.cell(row, 1).alignment = _WRAP
        # A merged cell does not grow with its text by itself.
        sheet.row_dimensions[row].height = 32
    for name, columns in _SHEETS.items():
        rows = [[c, wording[_column_key(name, c)], example] for c, example in columns.items()]
        heading = f"{wording['guide_columns']}: {name}"
        _write_guide_table(sheet, [heading, wording["guide_meaning"], wording["guide_example"]], rows)
    heading = [wording["guide_types"], wording["guide_meaning"], ""]
    _write_guide_table(sheet, heading, [[_TYPES[key], wording[f"guide_type_{key}"], ""] for key in _TYPES])
    # The list to pick from has every word that can stand in a cell, in a column of its own.
    words = [word for text in _TYPES.values() for word in text.split(" … ")]
    for row, word in enumerate(words, 1):
        sheet.cell(row, 5, word)
    sheet.column_dimensions["E"].hidden = True
    return f"$E$1:$E${len(words)}"


def _write_guide_table(sheet: Worksheet, heading: list[str], rows: list[list[str]]) -> None:
    sheet.append([])
    sheet.append(heading)
    for cell in sheet[sheet.max_row]:
        cell.font, cell.fill = _BOLD, _HEADER_FILL
    for values in rows:
        sheet.append(values)
        for cell in sheet[sheet.max_row]:
            cell.alignment = _WRAP
        for column in (1, 3):
            sheet.cell(sheet.max_row, column).font = _CODE


def _add_note(sheet: Worksheet, number: int, title: str, text: str) -> None:
    """The text appears beside a cell of the column when the person clicks it."""
    letter = get_column_letter(number)
    note = DataValidation(showInputMessage=True, promptTitle=title[:32], prompt=text[:255])
    note.add(f"{letter}2:{letter}{_LAST_ROW}")
    sheet.add_data_validation(note)


def _add_choices(sheet: Worksheet, letter: str, source: str) -> None:
    """Let the person pick from a list, but accept other text too: "select_one yes_no" is not in it."""
    for rule in sheet.data_validations.dataValidation:
        if str(rule.sqref).startswith(f"{letter}2:"):
            rule.type, rule.formula1, rule.showErrorMessage, rule.allowBlank = "list", source, False, True


def _write_table(sheet: Worksheet, rows: list[list[str]]) -> None:
    for values in rows:
        sheet.append([value or None for value in values])
    for cell in sheet[1]:
        cell.font, cell.fill = _BOLD, _HEADER_FILL
    for number in range(1, sheet.max_column + 1):
        longest = max(len(str(row[number - 1] or "")) for row in rows)
        sheet.column_dimensions[get_column_letter(number)].width = min(max(longest + 3, 14), 48)
    for row in sheet.iter_rows(min_row=2):
        for cell in row:
            cell.alignment, cell.number_format = _WRAP, "@"
    sheet.freeze_panes = "A2"


def _saved(book: Workbook) -> bytes:
    """The file without the time it was made, so that the same sources give the same bytes."""
    target = BytesIO()
    book.properties.creator = "Obhijatra"
    book.save(target)
    with zipfile.ZipFile(target) as archive:
        files = {name: archive.read(name) for name in archive.namelist()}
    about = "docProps/core.xml"
    files[about] = re.sub(rb"(<dcterms:\w+[^>]*>)[^<]*", rb"\g<1>2026-01-01T00:00:00Z", files[about])
    return pack(files)


# The worked example

_EN, _BN = "English (en)", "Bangla (bn)"
_SURVEY_COLUMNS = [
    "type",
    "name",
    f"label::{_EN}",
    f"label::{_BN}",
    f"hint::{_EN}",
    f"hint::{_BN}",
    "required",
    "relevant",
    "constraint",
    f"constraint_message::{_EN}",
    f"constraint_message::{_BN}",
    "calculation",
    "choice_filter",
    "repeat_count",
    "parameters",
]


def _question(type_: str, name: str = "", english: str = "", bangla: str = "", **more: Any) -> list[str]:
    hint, message = more.get("hint", ("", "")), more.get("message", ("", ""))
    return [
        type_,
        name,
        english,
        bangla,
        *hint,
        more.get("required", ""),
        more.get("relevant", ""),
        more.get("constraint", ""),
        *message,
        more.get("calculation", ""),
        more.get("choice_filter", ""),
        more.get("repeat_count", ""),
        more.get("parameters", ""),
    ]


_HOUSEHOLD = [
    _question("start", "start"),
    _question("end", "end"),
    _question("today", "today"),
    _question(
        "note",
        "welcome",
        "This is an example form. Change it as you like.",
        "এটি একটি নমুনা ফর্ম। ইচ্ছেমতো বদলে নিন।",
    ),
    _question("select_one union", "union", "Which union is it in?", "কোন ইউনিয়নে?", required="yes"),
    _question(
        "select_one village",
        "village",
        "Which village is it in?",
        "কোন গ্রামে?",
        required="yes",
        choice_filter="union = ${union}",
    ),
    _question(
        "select_one yes_no",
        "agrees",
        "Do you agree to answer some questions?",
        "আপনি কি কয়েকটি প্রশ্নের উত্তর দিতে রাজি?",
        hint=("Explain first what the answers are for.", "উত্তর কী কাজে লাগবে তা আগে বুঝিয়ে বলুন।"),
        required="yes",
    ),
    _question("begin_group", "household", "The household", "পরিবার", relevant="${agrees} = 'yes'"),
    _question(
        "integer",
        "member_count",
        "How many people live here?",
        "এখানে কতজন থাকেন?",
        hint=("Count everyone who eats from the same pot.", "যাঁরা এক হাঁড়িতে খান তাঁদের সবাইকে গুনুন।"),
        required="yes",
        constraint=". >= 1 and . <= 30",
        message=("Write a number from 1 to 30.", "১ থেকে ৩০-এর মধ্যে একটি সংখ্যা লিখুন।"),
    ),
    _question("begin_repeat", "member", "Person", "সদস্য", repeat_count="${member_count}"),
    _question("text", "member_name", "Name", "নাম", required="yes"),
    _question(
        "integer",
        "member_age",
        "Age in years",
        "বয়স (বছর)",
        required="yes",
        constraint=". >= 0 and . <= 120",
        message=("Write an age from 0 to 120.", "০ থেকে ১২০-এর মধ্যে বয়স লিখুন।"),
    ),
    _question("calculate", "is_child", calculation="if(${member_age} < 18, 1, 0)"),
    _question(
        "select_one yes_no",
        "in_school",
        "Does ${member_name} go to school?",
        "${member_name} কি স্কুলে যায়?",
        relevant="${member_age} >= 5 and ${member_age} < 18",
    ),
    _question("end_repeat"),
    _question("calculate", "child_count", calculation="sum(${is_child})"),
    _question(
        "note", "summary", "Children in this household: ${child_count}", "এই পরিবারে শিশুর সংখ্যা: ${child_count}"
    ),
    _question(
        "select_multiple income",
        "income",
        "How does the household earn money?",
        "পরিবার কীভাবে আয় করে?",
        hint=("Choose everything that applies.", "যা যা মেলে সব বেছে নিন।"),
        constraint="not(selected(., 'none') and count-selected(.) > 1)",
        message=("“No income” cannot go with another answer.", "“আয় নেই”-এর সঙ্গে অন্য উত্তর হয় না।"),
    ),
    _question(
        "text", "income_other", "Which other work?", "অন্য কোন কাজ?", relevant="selected(${income}, 'other')"
    ),
    _question("image", "house_photo", "Take a photo of the house", "বাড়ির ছবি তুলুন", parameters="max-pixels=1024"),
    _question("geopoint", "house_place", "Where is the house?", "বাড়িটি কোথায়?"),
    _question("end_group"),
    _question(
        "date",
        "next_visit",
        "When is the next visit?",
        "পরের সাক্ষাৎ কবে?",
        constraint=". > today()",
        message=("Choose a day after today.", "আজকের পরের একটি দিন বেছে নিন।"),
    ),
]
_CHOICES = [
    ["list_name", "name", f"label::{_EN}", f"label::{_BN}", "union"],
    ["yes_no", "yes", "Yes", "হ্যাঁ", ""],
    ["yes_no", "no", "No", "না", ""],
    ["union", "east", "East union", "পূর্ব ইউনিয়ন", ""],
    ["union", "west", "West union", "পশ্চিম ইউনিয়ন", ""],
    ["village", "east_1", "East village 1", "পূর্ব গ্রাম ১", "east"],
    ["village", "east_2", "East village 2", "পূর্ব গ্রাম ২", "east"],
    ["village", "west_1", "West village 1", "পশ্চিম গ্রাম ১", "west"],
    ["village", "west_2", "West village 2", "পশ্চিম গ্রাম ২", "west"],
    ["income", "farming", "Farming", "কৃষিকাজ", ""],
    ["income", "day_labour", "Day labour", "দিনমজুরি", ""],
    ["income", "business", "A shop or business", "দোকান বা ব্যবসা", ""],
    ["income", "other", "Other work", "অন্য কাজ", ""],
    ["income", "none", "No income", "আয় নেই", ""],
]
_SETTINGS = [
    ["form_title", "form_id", "version", "default_language", "instance_name"],
    ["Household visit (example)", "household_visit_example", "2026122601", _EN, "concat(${village}, ' ', ${today})"],
]


def _household_visit() -> bytes:
    book = Workbook()
    survey = book.active
    survey.title = "survey"
    _write_table(survey, [_SURVEY_COLUMNS, *_HOUSEHOLD])
    _write_table(book.create_sheet("choices"), _CHOICES)
    _write_table(book.create_sheet("settings"), _SETTINGS)
    return _saved(book)


def _question_types() -> bytes:
    book = Workbook()
    survey = book.active
    survey.title = "survey"
    questions, choices = examples.all_rows()
    _write_table(survey, questions)
    _write_table(book.create_sheet("choices"), choices)
    _write_table(book.create_sheet("settings"), examples.SETTINGS)
    return _saved(book)
