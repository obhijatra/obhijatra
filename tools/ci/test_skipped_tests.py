# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import contextlib
import io
import pathlib
import tempfile
import unittest

import skipped_tests

RAN = '<testcase name="works" classname="org.example.RealServerTest" time="0.1"/>'
SKIPPED = """<testcase name="the whole way" classname="org.example.RealServerTest" time="0.0">
  <skipped message="org.junit.AssumptionViolatedException: OBHIJATRA_BIN names no server program" type="x">at ...</skipped>
</testcase>"""
OFF = '<testcase name="how fast" classname="org.example.SpeedTest" time="0.0"><skipped/></testcase>'


class SkippedTestsTests(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.folder = pathlib.Path(folder.name)

    def report(self, module, *cases):
        path = self.folder / module / "build/test-results/test"
        path.mkdir(parents=True)
        (path / "TEST-org.example.xml").write_text(f"<testsuite>{''.join(cases)}</testsuite>", encoding="utf-8")

    def run_it(self, *options):
        said = io.StringIO()
        with contextlib.redirect_stdout(said):
            code = skipped_tests.main([str(self.folder), *options])
        return code, said.getvalue()

    def test_every_skipped_test_is_named_with_its_reason(self):
        self.report("sync/device", RAN, SKIPPED)
        self.report("engine", OFF)
        summary = self.folder / "summary.md"
        code, said = self.run_it("--summary", str(summary))
        self.assertEqual(code, 0)
        for text in (said, summary.read_text(encoding="utf-8")):
            self.assertIn("1 tests ran, 2 were skipped.", text)
            self.assertIn("- RealServerTest: the whole way (OBHIJATRA_BIN names no server program)", text)
            self.assertIn("- SpeedTest: how fast (switched off)", text)

    def test_where_everything_was_promised_a_skipped_test_fails(self):
        self.report("engine", RAN, OFF)
        self.assertEqual(self.run_it("--none")[0], 1)
        self.assertEqual(self.run_it("--none", "--but", "SpeedTest")[0], 0)
        self.report("sync/device", SKIPPED)
        self.assertEqual(self.run_it("--none", "--but", "SpeedTest")[0], 1)

    def test_no_reports_are_no_success(self):
        self.assertEqual(self.run_it()[0], 1)


if __name__ == "__main__":
    unittest.main()
