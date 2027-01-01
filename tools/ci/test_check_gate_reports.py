# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import contextlib
import io
import pathlib
import tempfile
import unittest

import check_gate_reports

REPOSITORY = pathlib.Path(__file__).resolve().parents[2]


class GateReportsTests(unittest.TestCase):
    """A made-up build with an app and a plain module, in which everything has passed; each trap changes one thing."""

    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.android = pathlib.Path(folder.name)
        self.write("settings.gradle.kts", 'includeBuild("build-logic")\ninclude(":app")\ninclude(":core:text", ":x")\n')
        self.write("app/build.gradle.kts", "plugins {\n    alias(libs.plugins.android.application)\n}\n")
        self.gate("app", "forbiddenApiGate", "forbidden-api", "debug", "release", "shrunk")
        self.gate("app", "manifestRules", "manifest-rules", "debug", "release", "shrunk")
        self.gate("core/text", "forbiddenApiGate", "forbidden-api", "main")
        self.gate("x", "forbiddenApiGate", "forbidden-api", "debug", "release")

    def write(self, path, text):
        file = self.android / path
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_text(text, encoding="utf-8")
        return file

    def gate(self, module, name, report, *variants):
        folder = f"{module}/build/reports/obhijatra"
        self.write(f"{folder}/{name}.txt", f"{name} passed in :{module}\nChecked: {', '.join(variants)}\n")
        for variant in variants:
            text = f"{report} passed in android/{module}: made up\nFindings (0):\nClasses read:\n  org.example.A\n"
            self.write(f"{folder}/{report}-{variant}.txt", text)

    def run_it(self):
        said = io.StringIO()
        with contextlib.redirect_stdout(said):
            code = check_gate_reports.main([str(self.android)])
        return code, said.getvalue()

    def assert_problem(self, words):
        code, said = self.run_it()
        self.assertEqual(code, 1, said)
        self.assertIn(words, said)
        self.assertEqual(said.count("::error::"), 1, said)

    def test_everything_passed(self):
        self.assertEqual(
            self.run_it(), (0, "3 modules: 6 scans of their code and 3 merged manifests passed.\n")
        )

    def test_a_check_that_was_switched_off(self):
        (self.android / "app/build/reports/obhijatra/manifest-rules-shrunk.txt").unlink()
        self.assert_problem("manifest-rules-shrunk.txt is not there: its check did not run")

    def test_a_module_whose_gate_was_switched_off(self):
        (self.android / "core/text/build/reports/obhijatra/forbiddenApiGate.txt").unlink()
        self.assert_problem("core/text/build/reports/obhijatra/forbiddenApiGate.txt is not there")

    def test_a_new_module_without_any_report(self):
        self.write("settings.gradle.kts", 'include(":app", ":core:text", ":x", ":feature:new")\n')
        self.assert_problem("feature/new/build/reports/obhijatra/forbiddenApiGate.txt is not there")

    def test_a_report_that_says_failed(self):
        self.write("x/build/reports/obhijatra/forbidden-api-debug.txt", "forbiddenApiDebug FAILED in android/x: 1\n")
        self.assert_problem("forbidden-api-debug.txt does not say in its first line that the check passed")

    def test_a_scan_that_read_nothing(self):
        text = "forbiddenApiMain passed in android/core/text: 0 classes\nFindings (0):\nClasses read:\n"
        self.write("core/text/build/reports/obhijatra/forbidden-api-main.txt", text)
        self.assert_problem("forbidden-api-main.txt has not read a single class")

    def test_a_gate_that_knows_too_few_variants(self):
        self.gate("x", "forbiddenApiGate", "forbidden-api", "debug")
        self.assert_problem("names neither main nor both debug and release: ['debug']")

    def test_a_build_without_an_app_is_no_success(self):
        self.write("app/build.gradle.kts", "plugins {\n}\n")
        self.assert_problem("3 modules, 6 scans and 0 manifests: something was not found")

    def test_the_real_modules_are_found(self):
        android = REPOSITORY / "android"
        modules = check_gate_reports.modules_of(android)
        self.assertEqual([android / "app"], [folder for folder, is_app in modules.items() if is_app])
        self.assertIn(android / "core/network", modules)
        # Whoever adds a module in another way has to teach the script to read it.
        built = {file.parent for file in android.rglob("build.gradle.kts") if "build" not in file.parts}
        self.assertEqual(built - {android, android / "build-logic"}, set(modules))


if __name__ == "__main__":
    unittest.main()
