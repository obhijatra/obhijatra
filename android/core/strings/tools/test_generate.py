# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Tests of generate.py: python3 -m unittest discover -s android/core/strings/tools"""

import json
import subprocess
import sys
import tempfile
import unittest
import xml.etree.ElementTree as ElementTree
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import generate  # noqa: E402

SCRIPT = Path(generate.__file__)


class Escaping(unittest.TestCase):
    def test_characters_that_mean_something_to_android(self):
        self.assertEqual(generate.escape("Don't"), "Don\\'t")
        self.assertEqual(generate.escape('say "yes"'), 'say \\"yes\\"')
        self.assertEqual(generate.escape("a\\b"), "a\\\\b")
        self.assertEqual(generate.escape("one\ntwo"), "one\\ntwo")
        self.assertEqual(generate.escape("@home"), "\\@home")
        self.assertEqual(generate.escape("?"), "\\?")

    def test_characters_that_mean_something_to_xml(self):
        self.assertEqual(generate.escape("a < b & c > d"), "a &lt; b &amp; c &gt; d")

    def test_spaces_that_android_would_drop(self):
        self.assertEqual(generate.escape(" a  b "), "\\u0020a \\u0020b\\u0020")

    def test_an_icu_message_stays_as_it_is(self):
        message = "{n, plural, =0 {None} one {# form} other {# forms}} · {name}…"
        self.assertEqual(generate.escape(message), message)


class Files(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.root = Path(folder.name)
        for name in ("strings", "more", "res"):
            (self.root / name).mkdir()

    def area(self, folder, name, en, bn):
        for language, texts in (("en", en), ("bn", bn)):
            text = texts if isinstance(texts, str) else json.dumps(texts, ensure_ascii=False)
            (self.root / folder / f"{name}.{language}.json").write_text(text, encoding="utf-8")

    def run_it(self, *more):
        folders = ["--strings", str(self.root / "strings"), "--res", str(self.root / "res")]
        command = [sys.executable, "-I", str(SCRIPT), *folders, *more]
        return subprocess.run(command, capture_output=True, text=True, check=False)

    def written(self, path):
        root = ElementTree.parse(self.root / "res" / path).getroot()
        return [(e.get("name"), e.text) for e in root]

    def test_keys_get_the_name_of_their_area_and_keep_their_order(self):
        self.area("strings", "common", {"save": "Save", "add": "Add"}, {"save": "রাখুন", "add": "যোগ করুন"})
        self.assertEqual(self.run_it().returncode, 0)
        self.assertEqual(self.written("values/common.xml"), [("common_save", "Save"), ("common_add", "Add")])
        self.assertEqual(self.written("values-bn/common.xml")[1], ("common_add", "যোগ করুন"))

    def test_the_app_may_say_it_differently(self):
        self.area("strings", "device", {"unexpected": "Load the page."}, {"unexpected": "পাতাটি খুলুন।"})
        own = {"device_unexpected": "Open the app.", "x": "X"}
        self.area("strings", "android", own, own | {"device_unexpected": "অ্যাপটি খুলুন।"})
        self.assertEqual(self.run_it().returncode, 0)
        self.assertEqual(self.written("values/device.xml"), [("device_unexpected", "Open the app.")])
        self.assertEqual(self.written("values/android.xml"), [("android_x", "X")])

    def test_it_cannot_take_the_place_of_a_text_that_is_not_there(self):
        self.area("strings", "device", {"locked": "Locked"}, {"locked": "বন্ধ"})
        self.area("strings", "android", {"device_gone": "Gone"}, {"device_gone": "নেই"})
        self.assertIn("device_gone", self.run_it().stderr)

    def test_an_area_can_come_from_another_folder(self):
        self.area("more", "common", {"save": "Old"}, {"save": "Old"})
        self.area("more", "fill", {"end": "End"}, {"end": "শেষ"})
        self.area("strings", "common", {"save": "Save"}, {"save": "রাখুন"})
        self.assertEqual(self.run_it("--from", str(self.root / "more")).returncode, 0)
        self.assertEqual(self.written("values/fill.xml"), [("fill_end", "End")])
        self.assertEqual(self.written("values/common.xml"), [("common_save", "Save")])

    def test_check_finds_a_file_that_is_out_of_date_and_names_what_it_cannot_compare(self):
        self.area("strings", "common", {"save": "Save"}, {"save": "রাখুন"})
        self.assertEqual(self.run_it("--check").returncode, 1)
        self.run_it()
        good = self.run_it("--check")
        self.assertEqual(good.returncode, 0)
        self.assertIn("errors, fill, device, collect", good.stdout)
        self.area("strings", "common", {"save": "Keep"}, {"save": "রাখুন"})
        bad = self.run_it("--check")
        self.assertEqual(bad.returncode, 1)
        self.assertIn("values/common.xml", bad.stderr)
        self.assertNotIn("values-bn", bad.stderr)

    def test_wording_that_cannot_be_right_is_refused(self):
        cases = {
            "only one": ({"a": "A", "b": "B"}, {"a": "A"}),
            "twice": ('{"a": "A", "a": "B"}', {"a": "A"}),
            "snake_case": ({"aB": "A"}, {"aB": "A"}),
            "empty": ({"a": " "}, {"a": "A"}),
        }
        for words, (en, bn) in cases.items():
            with self.subTest(words):
                self.area("strings", "common", en, bn)
                result = self.run_it()
                self.assertEqual(result.returncode, 1)
                self.assertIn(words, result.stderr)


if __name__ == "__main__":
    unittest.main()
