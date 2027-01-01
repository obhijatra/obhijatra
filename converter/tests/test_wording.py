# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Every message has a sentence in both languages, and the sentence asks only for values it gets."""

import ast
import json
import re
import unittest
from collections.abc import Iterator
from itertools import chain

from obhijatra_converter import pyxform_messages

from . import ROOT

PLACEHOLDER = re.compile(r"\{(\w+)\}")
_REPORTERS = {"error", "warning", "hint", "change", "ConverterError", "Mistake", "_converted"}
# Reported by web/src/converter/converter.ts, when the converter itself cannot answer, and by the form builder
# (checks.ts and tables.ts in web/src/console/areas/builder), which looks at formulas and tables as well.
_FROM_THE_BROWSER = {
    "problem_converter_too_slow": {"seconds"},
    "problem_converter_out_of_memory": set(),
    "problem_converter_crashed": set(),
    "problem_inside": {"name"},
    "problem_later": {"name"},
    "problem_other_repeat": {"name", "example"},
    "problem_brackets_in_repeat": {"name", "example"},
    "problem_brackets_two_answers": {"name", "example", "other"},
    "problem_brackets_with_itself": {"name", "example"},
    "problem_brackets_with_itself_unclear": {"name", "other"},
    "problem_answers_calculated": {"function", "example"},
    "problem_answers_compared": {"function", "example"},
    "problem_not_in_repeat": {"name", "example"},
    "problem_selected_number": {"function", "example"},
    "problem_selected_number_answer": {"name", "example"},
    "problem_never_begins": {"example"},
    "problem_choice_gone": {"name", "choice"},
    "problem_file_columns_missing": {"file"},
    "problem_file_headers_missing": {"file"},
    "problem_values_joined": {"example"},
    "problem_text_counted": {"name", "example"},
    "problem_function_values_missing": {"function", "given", "needed"},
    "problem_function_values_extra": {"function", "given", "needed"},
}


def wording(language: str) -> dict[str, str]:
    path = ROOT.parent / "strings" / f"converter.{language}.json"
    return json.loads(path.read_text(encoding="utf-8"))


def _calls() -> Iterator[tuple[str, set[str]]]:
    """Every message the source code can report, with the names of the values it always gives."""
    for path in sorted((ROOT / "python/obhijatra_converter").glob("*.py")):
        for node in ast.walk(ast.parse(path.read_text(encoding="utf-8"))):
            if not isinstance(node, ast.Call):
                continue
            name = getattr(node.func, "attr", getattr(node.func, "id", ""))
            if name not in _REPORTERS:
                continue
            texts = [text for argument in node.args for text in _texts(argument)]
            # A suggestion is a sentence of its own ("did_you_mean"), because there is not always one.
            values = {k.arg for k in node.keywords if k.arg} - {"original", "also", "at", "suggestion"}
            if name == "change" and len(texts) == 2:
                yield f"change_{texts[1]}", values
            elif name == "_converted" and texts:
                yield f"change_{texts[0]}", {"name"}
            elif name == "Mistake" and texts:
                yield f"problem_{texts[0]}", {"found"}
            elif name != "change":
                for code in texts[:2]:
                    yield f"problem_{code}", values


def _texts(argument: ast.expr) -> list[str]:
    """The text an argument holds; two for "a" if … else "b"."""
    if isinstance(argument, ast.IfExp):
        return _texts(argument.body) + _texts(argument.orelse)
    return [argument.value] if isinstance(argument, ast.Constant) and isinstance(argument.value, str) else []


def _from_pyxform() -> Iterator[tuple[str, set[str]]]:
    """The messages that stand for pyxform's own, with the values their tables name."""
    extra = {code: {name} for code, (name, _) in pyxform_messages._FROM_ROW.items()}
    for number, (code, _, _, values) in pyxform_messages._BY_CODE.items():
        parameter = {"parameter"} if number in pyxform_messages._PARAMETER_OF else set()
        yield code, set(values) | parameter | extra.get(code, set())
    for pattern, code, _ in pyxform_messages._BY_TEXT:
        yield code, set(pattern.groupindex) | extra.get(code, set())
    for pattern, code, _, _ in pyxform_messages._WARNINGS:
        yield code, set(pattern.groupindex)
    yield "converter_message", {"message"}


def _reported() -> dict[str, set[str]]:
    found: dict[str, set[str]] = {}
    pyxform = ((f"problem_{code}", values) for code, values in _from_pyxform())
    for key, values in chain(_calls(), _FROM_THE_BROWSER.items(), pyxform):
        found[key] = found[key] & values if key in found else set(values)
    return found


class Wording(unittest.TestCase):
    def test_every_message_has_a_sentence(self) -> None:
        reported = _reported()
        for language in ("en", "bn"):
            texts = wording(language)
            keys = {k for k in texts if k.startswith(("problem_", "change_")) and not k.endswith("_fix")}
            self.assertEqual(sorted(set(reported) - keys), [], f"no sentence in {language}")
            self.assertEqual(sorted(keys - set(reported)), [], f"nobody reports these in {language}")
            fixes = {k.removesuffix("_fix") for k in texts if k.endswith("_fix")}
            self.assertEqual({k for k in keys if k.startswith("problem_")}, fixes)

    def test_sentences_ask_only_for_values_they_get(self) -> None:
        english, bangla = wording("en"), wording("bn")
        reported = _reported()
        gaps = {}
        for key, text in english.items():
            asked = set(PLACEHOLDER.findall(text))
            self.assertEqual(asked, set(PLACEHOLDER.findall(bangla[key])), key)
            message = key.removesuffix("_fix")
            if not asked <= reported.get(message, asked):
                gaps[key] = asked - reported[message]
        self.assertEqual(gaps, {})

    def test_no_loose_braces(self) -> None:
        for language in ("en", "bn"):
            for key, text in wording(language).items():
                self.assertNotRegex(PLACEHOLDER.sub("", text), r"[{}]", key)


if __name__ == "__main__":
    unittest.main()
