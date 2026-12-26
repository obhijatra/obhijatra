# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""One small working example of every type of question, for the guide on the website.

question-types.xlsx holds all of them. examples.json has each one alone, with the form made of it, so
that the guide can let people try it without fetching the converter. Everything asked is invented.
"""

import json
from typing import Any

from obhijatra_converter.convert import convert

_EN, _BN = "English (en)", "Bangla (bn)"
Table = list[list[str]]

COLUMNS = [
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
    "appearance",
    "parameters",
    "repeat_count",
]
CHOICE_COLUMNS = ["list_name", "name", f"label::{_EN}", f"label::{_BN}"]


def _row(type_: str, name: str = "", english: str = "", bangla: str = "", **more: Any) -> list[str]:
    hint, message = more.get("hint", ("", "")), more.get("message", ("", ""))
    rest = ["calculation", "appearance", "parameters", "repeat_count"]
    before = [more.get(key, "") for key in ("required", "relevant", "constraint")]
    return [type_, name, english, bangla, *hint, *before, *message, *(more.get(key, "") for key in rest)]


_YES_NO = [["yes_no", "yes", "Yes", "হ্যাঁ"], ["yes_no", "no", "No", "না"]]

# By the name of the type, which is also the end of its key in the wording (guide_type_…).
EXAMPLES: dict[str, tuple[Table, Table]] = {
    "text": ([_row("text", "respondent", "What is your name?", "আপনার নাম কী?")], []),
    "integer": ([_row("integer", "cows", "How many cows do you have?", "আপনার কয়টি গরু আছে?")], []),
    "decimal": ([_row("decimal", "land", "How much land do you farm, in acres?", "কত একর জমি চাষ করেন?")], []),
    "date": ([_row("date", "birth_date", "When was the child born?", "শিশুটির জন্ম কবে?")], []),
    "time": ([_row("time", "market_time", "When does the market open?", "হাট কখন বসে?")], []),
    "select_one": (
        [_row("select_one water", "water_source", "Where does your water come from?", "খাবার পানি কোথা থেকে আনেন?")],
        [
            ["water", "tube_well", "Tube well", "নলকূপ"],
            ["water", "pond", "Pond", "পুকুর"],
            ["water", "tap", "Tap", "ট্যাপ"],
        ],
    ),
    "select_multiple": (
        [_row("select_multiple crops", "crops_grown", "Which crops do you grow?", "কী কী ফসল ফলান?")],
        [
            ["crops", "rice", "Rice", "ধান"],
            ["crops", "jute", "Jute", "পাট"],
            ["crops", "maize", "Maize", "ভুট্টা"],
            ["crops", "vegetables", "Vegetables", "শাকসবজি"],
        ],
    ),
    "rank": (
        [_row("rank needs", "needs_order", "What does the village need most?", "গ্রামে কোনটি আগে দরকার?")],
        [
            ["needs", "road", "A better road", "ভালো রাস্তা"],
            ["needs", "clinic", "A clinic", "একটি ক্লিনিক"],
            ["needs", "school", "A school", "একটি স্কুল"],
        ],
    ),
    "range": (
        [
            _row(
                "range",
                "road_score",
                "How good is the road, from 1 to 5?",
                "রাস্তা কেমন, ১ থেকে ৫-এর মধ্যে?",
                parameters="start=1 end=5 step=1",
            )
        ],
        [],
    ),
    "note": (
        [_row("note", "thanks", "Thank the family for their time.", "সময় দেওয়ার জন্য পরিবারটিকে ধন্যবাদ দিন।")],
        [],
    ),
    "calculate": (
        [
            _row("integer", "goats", "How many goats?", "কয়টি ছাগল?"),
            _row("integer", "sheep", "How many sheep?", "কয়টি ভেড়া?"),
            _row("calculate", "animals", calculation="coalesce(${goats}, 0) + coalesce(${sheep}, 0)"),
            _row("note", "animals_note", "Animals in all: ${animals}", "মোট পশু: ${animals}"),
        ],
        [],
    ),
    "geopoint": ([_row("geopoint", "well_place", "Where is the tube well?", "নলকূপটি কোথায়?")], []),
    "image": (
        [
            _row(
                "image",
                "well_photo",
                "Take a photo of the tube well.",
                "নলকূপটির ছবি তুলুন।",
                parameters="max-pixels=1024",
            )
        ],
        [],
    ),
    "audio": ([_row("audio", "opinion", "Record what the farmer says.", "কৃষকের কথা রেকর্ড করুন।")], []),
    "video": ([_row("video", "field_video", "Film the field.", "জমিটির ভিডিও করুন।")], []),
    "file": ([_row("file", "letter", "Attach the letter of the union.", "ইউনিয়নের চিঠিটি যুক্ত করুন।")], []),
    "barcode": ([_row("barcode", "card_code", "Scan the code on the card.", "কার্ডের কোডটি স্ক্যান করুন।")], []),
    "group": (
        [
            _row("begin_group", "house", "The house", "বাড়ি"),
            _row("integer", "rooms", "How many rooms?", "কয়টি ঘর?"),
            _row("select_one yes_no", "electricity", "Is there electricity?", "বিদ্যুৎ আছে?"),
            _row("end_group"),
        ],
        _YES_NO,
    ),
    "repeat": (
        [
            _row("begin_repeat", "child", "Child", "শিশু"),
            _row("text", "child_name", "Name of the child", "শিশুর নাম"),
            _row("integer", "child_age", "Age in years", "বয়স (বছর)"),
            _row("end_repeat"),
        ],
        [],
    ),
    # Not types, but what nearly every form needs next: a rule for each of the columns.
    "required": (
        [_row("text", "village_name", "Which village is this?", "এটি কোন গ্রাম?", required="yes")],
        [],
    ),
    "relevant": (
        [
            _row("select_one yes_no", "has_boat", "Do you have a boat?", "আপনার কি নৌকা আছে?"),
            _row(
                "integer",
                "boat_age",
                "How old is the boat, in years?",
                "নৌকাটির বয়স কত বছর?",
                relevant="${has_boat} = 'yes'",
            ),
        ],
        _YES_NO,
    ),
    "constraint": (
        [
            _row(
                "integer",
                "person_age",
                "How old are you?",
                "আপনার বয়স কত?",
                constraint=". >= 0 and . <= 120",
                message=("Write an age from 0 to 120.", "০ থেকে ১২০-এর মধ্যে বয়স লিখুন।"),
            )
        ],
        [],
    ),
}

SETTINGS = [
    ["form_title", "form_id", "version", "default_language"],
    ["Types of questions (example)", "question_types_example", "2026122601", _EN],
]


def all_rows() -> tuple[Table, Table]:
    """The rows of one form with every example, and the choices that they use."""
    survey = [COLUMNS, *(row for rows, _ in EXAMPLES.values() for row in rows)]
    choices: Table = [CHOICE_COLUMNS]
    for _, rows in EXAMPLES.values():
        choices += [row for row in rows if row not in choices]
    return survey, choices


def as_json() -> bytes:
    """Every example with the form made of it."""
    out = [
        {"id": key, "rows": rows, "choices": choices, "xform": _form(key, rows, choices)}
        for key, (rows, choices) in EXAMPLES.items()
    ]
    table = {"columns": COLUMNS, "choiceColumns": CHOICE_COLUMNS, "examples": out}
    return json.dumps(table, ensure_ascii=False, separators=(",", ":")).encode()


def _form(key: str, rows: Table, choices: Table) -> str:
    settings = [SETTINGS[0], [key, f"example_{key}", "1", _EN]]
    sheets = [_sheet("survey", [COLUMNS, *rows]), _sheet("settings", settings)]
    if choices:
        sheets.append(_sheet("choices", [CHOICE_COLUMNS, *choices]))
    result = convert({"schema": "obhijatra-workbook/1", "sheets": sheets})
    if not result["ok"]:
        raise ValueError(f"The example {key} is wrong: {result['problems']}")
    return str(result["xform"])


def _sheet(name: str, rows: Table) -> dict[str, Any]:
    head, *rest = rows
    return {
        "name": name,
        "role": name,
        "columns": [{"header": cell} for cell in head],
        "rows": [{"cells": [cell or None for cell in row]} for row in rest],
    }
