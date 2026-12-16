# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Unit tests for the design-token checks (contrast maths, name matching, licence expressions)."""

import pathlib
import tempfile
import unittest

import check_contrast
import check_reproducible
import npm_licences


class ContrastMaths(unittest.TestCase):
    def test_black_on_white_is_21(self):
        self.assertAlmostEqual(check_contrast.contrast("000000", "FFFFFF"), 21.0, places=6)

    def test_same_colour_is_1(self):
        self.assertAlmostEqual(check_contrast.contrast("146683", "146683"), 1.0, places=6)

    def test_order_does_not_matter(self):
        self.assertEqual(check_contrast.contrast("146683", "F6FAFE"), check_contrast.contrast("F6FAFE", "146683"))

    def test_known_ratio_from_the_mock_up_report(self):
        # The mock-up kit's report gives primary on surface (light) as 6.14:1.
        self.assertEqual(check_contrast.floor2(check_contrast.contrast("146683", "F6FAFE")), 6.14)

    def test_mid_grey_luminance(self):
        # sRGB 0x77 = 119/255; WCAG 2.2 linearisation gives about 0.1845.
        self.assertAlmostEqual(check_contrast.luminance("777777"), 0.18447, places=4)


class NameMatching(unittest.TestCase):
    def test_one_spelling_for_every_output(self):
        names = ["colorOnSurfaceVariant", "color-on-surface-variant", "color_on_surface_variant"]
        self.assertEqual({check_contrast.key(n) for n in names}, {"coloronsurfacevariant"})


class LicenceExpressions(unittest.TestCase):
    def test_simple_and_nested(self):
        self.assertEqual(npm_licences.parse("MIT"), ("ID", "MIT"))
        self.assertEqual(npm_licences.parse("(MIT OR CC0-1.0)"), ("OR", ("ID", "MIT"), ("ID", "CC0-1.0")))
        self.assertEqual(npm_licences.parse("A AND (B OR C)"),
                         ("AND", ("ID", "A"), ("OR", ("ID", "B"), ("ID", "C"))))
        self.assertEqual(npm_licences.parse("Apache-2.0 WITH LLVM-exception"),
                         ("ID", "Apache-2.0 WITH LLVM-exception"))

    def test_and_binds_tighter_than_or(self):
        self.assertEqual(npm_licences.parse("A OR B AND C"), ("OR", ("ID", "A"), ("AND", ("ID", "B"), ("ID", "C"))))

    def test_bad_expressions_are_refused(self):
        for text in ["", "(MIT", "MIT OR", "SEE LICENSE IN LICENSE.txt", "MIT WITH"]:
            with self.assertRaises(npm_licences.ExpressionError, msg=text):
                npm_licences.parse(text)

    def test_dual_licence_needs_a_recorded_election(self):
        class Lists:
            def classify(self, spdx):
                return "ALLOW" if spdx in ("MIT", "Apache-2.0") else "DENY"

        passed, why = npm_licences.judge(Lists(), npm_licences.parse("(MIT OR Apache-2.0)"))
        self.assertFalse(passed)
        self.assertIn("REVIEW-A", why)
        self.assertTrue(npm_licences.judge(Lists(), npm_licences.parse("MIT AND Apache-2.0"))[0])
        self.assertFalse(npm_licences.judge(Lists(), npm_licences.parse("MIT AND GPL-3.0-only"))[0])

    def test_declared_licence_forms(self):
        self.assertEqual(npm_licences.declared_licence({"license": "MIT"}), "MIT")
        self.assertEqual(npm_licences.declared_licence({"license": {"type": "ISC"}}), "ISC")
        self.assertEqual(npm_licences.declared_licence({"licenses": [{"type": "MIT"}, {"type": "Apache-2.0"}]}),
                         "(MIT) AND (Apache-2.0)")
        self.assertIsNone(npm_licences.declared_licence({}))


class Fingerprints(unittest.TestCase):
    def test_identical_and_different_folders(self):
        with tempfile.TemporaryDirectory() as temp:
            first, second = pathlib.Path(temp, "a"), pathlib.Path(temp, "b")
            for folder in (first, second):
                (folder / "x").mkdir(parents=True)
                (folder / "x" / "one.txt").write_text("same\n", encoding="utf-8")
            same = [("a", check_reproducible.fingerprints(first)), ("b", check_reproducible.fingerprints(second))]
            self.assertEqual(check_reproducible.compare(same), [])
            (second / "x" / "one.txt").write_text("changed\n", encoding="utf-8")
            changed = [("a", check_reproducible.fingerprints(first)), ("b", check_reproducible.fingerprints(second))]
            self.assertEqual(len(check_reproducible.compare(changed)), 1)


if __name__ == "__main__":
    unittest.main()
