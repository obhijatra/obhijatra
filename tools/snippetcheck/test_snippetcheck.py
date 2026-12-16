# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Unit tests for the S-15-4 tools: the offline notice check, the matcher switch and the matcher report.

Texts that contain refused licence wording are read from tools/snippetcheck/traps, so that this file
never trips the check itself.
"""

import contextlib
import io
import json
import os
import pathlib
import subprocess
import sys
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parent.parent
sys.path.insert(0, str(HERE))

import matcher_files  # noqa: E402
import matcher_report  # noqa: E402
import matcher_switch  # noqa: E402
import notice_check  # noqa: E402

POLICY = notice_check.Policy.load(ROOT / "licensing" / "policy.yaml")
KT = "android/app/src/main/kotlin/io/github/obhijatra/app/Example.kt"


def trap(name):
    return (HERE / "traps" / name).read_text(encoding="utf-8")


def rules(path, text, provenance=()):
    return {item.rule for item in notice_check.check_text(path, text, POLICY, set(provenance))}


class PolicyTest(unittest.TestCase):
    def test_allowed_licences_pass(self):
        for licence in ("MIT", "Apache-2.0", "BSD-3-Clause", "ISC", "Zlib", "Unicode-3.0"):
            self.assertIsNone(POLICY.judge(licence, ".kt"), licence)

    def test_refused_and_review_licences_fail(self):
        self.assertIn("deny list", POLICY.judge("GPL-3.0-or-later", ".kt"))
        self.assertIn("deny list", POLICY.judge("AGPL-3.0-only", ".kt"))
        self.assertIn("deny list", POLICY.judge("LGPL-2.1+", ".kt"))
        self.assertIn("owner's approval", POLICY.judge("MPL-2.0", ".kt"))
        self.assertIn("not on the allow list", POLICY.judge("LicenseRef-Unknown", ".kt"))

    def test_documents_and_fonts_only(self):
        self.assertIsNone(POLICY.judge("CC-BY-4.0", ".md"))
        self.assertIn("documents", POLICY.judge("CC-BY-4.0", ".kt"))
        self.assertIsNone(POLICY.judge("OFL-1.1", ".ttf"))
        self.assertIn("fonts", POLICY.judge("OFL-1.1", ".kt"))


class NoticeCheckTest(unittest.TestCase):
    def test_own_header_passes(self):
        self.assertEqual(rules(KT, trap("own-file.kt.txt")), set())

    def test_own_expression_must_be_exact(self):
        text = "// SPDX-License-" "Identifier: PolyForm-Noncommercial-1.0.0\n"  # split: see module docstring
        self.assertEqual(rules(KT, text), {"spdx-own"})

    def test_spdx_tag_in_python_string_and_html_comment(self):
        tag = "SPDX-License-" "Identifier"
        self.assertEqual(rules("tools/x.py", f'HEADER = "{tag}: MIT"\n'), set())
        self.assertEqual(rules("docs/x.md", f"<!-- {tag}: CC0-1.0 -->\n"), set())
        self.assertEqual(rules("docs/x.md", f"<!-- {tag}: MPL-2.0 -->\n"), {"spdx-licence"})

    def test_notice_split_over_comment_lines_is_found_with_line_number(self):
        findings = notice_check.check_text(KT, trap("lgpl-notice.java.txt"), POLICY, set())
        lines = {item.rule: item.line for item in findings}
        self.assertEqual(lines["gnu-licence-name"], 3)
        self.assertEqual(lines["or-later-notice"], 5)

    def test_foreign_copyright_unless_in_provenance(self):
        text = trap("foreign-copyright.kt.txt")
        self.assertEqual(rules(KT, text), {"foreign-copyright"})
        self.assertEqual(rules(KT, text, provenance={KT}), set())

    def test_own_copyright_and_prose_pass(self):
        self.assertEqual(rules("docs/x.md", trap("docs-prose.md.txt")), set())
        self.assertEqual(rules(KT, "// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)\n"), set())
        self.assertEqual(rules("docs/x.md", "The copyright holder is the owner.\n"), set())

    def test_own_expression_inside_strings_in_code(self):
        self.assertEqual(rules("design-tokens/header.mjs", trap("own-header-in-strings.mjs.txt")), set())
        tag, own = "SPDX-License-" "Identifier", notice_check.OWN_EXPRESSION
        for line in (f"listOf(\"// {tag}: {own}\")", f"val h = \"{tag}: {own}\";",
                     f"<!-- {tag}: {own} -->", f"<header>{tag}: {own}</header>"):
            self.assertEqual(rules(KT, line + "\n"), set(), line)
        self.assertEqual(rules(KT, f"'{tag}: {own} AND MIT',\n"), {"spdx-own"})

    def test_spdx_tag_in_any_letter_case(self):
        self.assertEqual(rules(KT, trap("lowercase-spdx.kt.txt")), {"spdx-licence"})

    def test_short_notices_fail_in_code_but_not_in_documents(self):
        expected = {
            "short-gpl-notice.kt.txt": {"gpl-short-notice", "gnu-gpl-abbreviation", "bare-licence-line"},
            "jsdoc-licence.js.txt": {"licence-tag-refused", "bare-licence-line"},
            "lgpl-suffix.kt.txt": {"abbreviation-licensed"},
            "bare-mpl.kt.txt": {"bare-licence-line"},
            "copyleft-url.kt.txt": {"gnu-licence-url"},
        }
        for name, wanted in expected.items():
            self.assertEqual(rules("src/x" + pathlib.PurePosixPath(name[:-4]).suffix, trap(name)), wanted, name)
        self.assertEqual(rules("docs/x.md", trap("short-forms-prose.md.txt")), set())
        self.assertEqual(rules("docs/x.md", trap("lgpl-suffix.kt.txt")), set())

    def test_quoted_notice_split_over_lines(self):
        self.assertEqual(rules("docs/x.md", trap("quoted-notice.md.txt")), {"gnu-licence-name"})

    def test_copyright_without_year_or_with_extra_holder(self):
        for name in ("yearless-copyright.kt.txt", "year-after-copyright.kt.txt", "mixed-holder.kt.txt"):
            self.assertEqual(rules(KT, trap(name)), {"foreign-copyright"}, name)
        self.assertEqual(rules(KT, trap("author-tag.kt.txt")), {"foreign-author"})
        self.assertEqual(rules(KT, trap("yearless-copyright.kt.txt"), provenance={KT}), set())
        reserved = "// Example Corporation. All rights " "reserved.\n"
        self.assertEqual(rules(KT, reserved), {"foreign-copyright"})
        self.assertEqual(rules("docs/x.md", reserved), set())
        for prose in ("# Copyright Notice\n", "Copyright and licences\n", "## Copyright\n"):
            self.assertEqual(rules("docs/x.md", prose), set(), prose)

    def test_flatten_strips_comment_marks(self):
        flat, starts = notice_check.flatten("/* one\n * two\n// three\n# four -->\n")
        self.assertEqual(flat, "one two three four")
        self.assertEqual(starts, [0, 4, 8, 14])
        self.assertEqual(notice_check.line_of(starts, flat.index("three")), 3)
        self.assertEqual(notice_check.flatten("> one\n>> two\n")[0], "one two")

    def test_this_tool_does_not_trip_itself(self):
        for name in ("notice_check.py", "traps.py", "test_snippetcheck.py", "matcher_switch.py",
                     "matcher_report.py", "matcher_files.py", "requirements-scanoss.txt"):
            text = (HERE / name).read_text(encoding="utf-8")
            self.assertEqual(rules(f"tools/snippetcheck/{name}", text), set(), name)

    def test_exemptions(self):
        self.assertIsNotNone(notice_check.exemption("tools/snippetcheck/traps/gpl3-header.kt.txt"))
        self.assertIsNotNone(notice_check.exemption("THIRD-PARTY-NOTICES"))
        self.assertIsNotNone(notice_check.exemption("NOTICE.md"))
        self.assertIsNone(notice_check.exemption("NOTICE.kt"))
        self.assertIsNone(notice_check.exemption("THIRD-PARTY-NOTICES.py"))
        self.assertIsNone(notice_check.exemption("docs/NOTICE.md"))
        self.assertIsNone(notice_check.exemption(KT))

    def test_run_skips_binary_missing_and_exempt_files(self):
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            (root / "a.bin").write_bytes(b"\x00\x01GNU")
            (root / "ok.kt").write_text("fun ok() = Unit\n", encoding="utf-8")
            paths = ["a.bin", "gone.kt", "ok.kt", "tools/snippetcheck/traps/x.txt"]
            findings, skipped, checked = notice_check.run(root, paths, POLICY, set())
            self.assertEqual((findings, checked), ([], 1))
            self.assertEqual([path for path, _ in skipped], ["a.bin", "gone.kt", "tools/snippetcheck/traps/x.txt"])

    def test_utf16_and_utf32_text_is_read(self):
        text = trap("gpl3-header.kt.txt")
        for encoded in (text.encode("utf-16"), text.encode("utf-16-le"), text.encode("utf-16-be"),
                        text.encode("utf-32")):
            self.assertEqual(notice_check.decode(encoded), text.lstrip("\ufeff"))
        self.assertIsNone(notice_check.decode(b"PK\x03\x04\x00\x00\x08\x00binary\x00data\x01\x02"))

    def test_folders_and_huge_files_fail_unless_recorded(self):
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            (root / "vendor").mkdir()
            (root / "big.kt").write_text("fun big() = Unit\n" * 100, encoding="utf-8")
            (root / "utf16.kt").write_bytes(trap("spdx-gpl.kt.txt").encode("utf-16"))
            old = notice_check.MAX_BYTES
            notice_check.MAX_BYTES = 1000
            try:
                findings, skipped, checked = notice_check.run(root, ["vendor", "big.kt", "utf16.kt"], POLICY, set())
                self.assertEqual(sorted((item.path, item.rule) for item in findings),
                                 [("big.kt", "unreadable"), ("utf16.kt", "spdx-licence"), ("vendor", "unreadable")])
                findings, skipped, checked = notice_check.run(root, ["vendor", "big.kt"], POLICY, {"vendor", "big.kt"})
                self.assertEqual((findings, len(skipped), checked), ([], 2, 0))
            finally:
                notice_check.MAX_BYTES = old

    def test_read_list_handles_nul_and_newlines(self):
        with tempfile.TemporaryDirectory() as temp:
            nul = pathlib.Path(temp) / "nul"
            nul.write_bytes(b"a.kt\0b c.kt\0")
            lines = pathlib.Path(temp) / "lines"
            lines.write_text("a.kt\nb c.kt\n\n", encoding="utf-8")
            self.assertEqual(notice_check.read_list(nul), ["a.kt", "b c.kt"])
            self.assertEqual(notice_check.read_list(lines), ["a.kt", "b c.kt"])

    def test_cli_writes_summary_and_exit_status(self):
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp)
            (root / "licensing").mkdir()
            (root / "licensing" / "policy.yaml").write_bytes((ROOT / "licensing" / "policy.yaml").read_bytes())
            (root / "Bad.kt").write_text(trap("spdx-gpl.kt.txt"), encoding="utf-8")
            (root / "Good.kt").write_text(trap("own-file.kt.txt"), encoding="utf-8")
            summary = root / "summary.md"
            self.assertEqual(notice_check.main(["--root", temp, "--summary", str(summary), "Good.kt"]), 0)
            self.assertEqual(notice_check.main(["--root", temp, "--summary", str(summary), "Bad.kt"]), 1)
            self.assertIn("1 problems found", summary.read_text(encoding="utf-8"))


class SwitchTest(unittest.TestCase):
    # The switch tool's messages ("ON", "OFF") are kept out of the CI log here, so that the log
    # shows only the real switch, read by the "Online snippet matcher switch" job.
    def setUp(self):
        self._quiet = contextlib.redirect_stdout(io.StringIO())
        self._quiet.__enter__()

    def tearDown(self):
        self._quiet.__exit__(None, None, None)

    def test_only_exact_true_turns_it_on(self):
        self.assertTrue(matcher_switch.is_on("a: 1\nenabled: true\n"))
        self.assertTrue(matcher_switch.is_on("enabled: true  # owner said yes\n"))
        for text in ("enabled: false\n", "", "enabled: yes\n", "enabled: True\n", "enabled: on\n",
                     "  enabled: true\n", "enabled: true\nenabled: true\n", "enabled: true\nenabled: false\n"):
            self.assertFalse(matcher_switch.is_on(text), repr(text))

    def test_committed_switch_is_well_formed(self):
        # Checks the form only (one 'enabled:' line, true or false), so that the owner's yes later
        # is a change of that one line and does not also need this test changed.
        text = (ROOT / "licensing" / "snippet-matcher.yaml").read_text(encoding="utf-8")
        self.assertIn(matcher_switch.values(text), (["true"], ["false"]))

    def test_switch_is_read_from_the_target_branch(self):
        with tempfile.TemporaryDirectory() as temp:
            def git(*args):
                subprocess.run(["git", "-C", temp, "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
                                "-c", "commit.gpgsign=false", *args], check=True, capture_output=True)
            git("init", "-q")
            switch = pathlib.Path(temp) / "licensing" / "snippet-matcher.yaml"
            switch.parent.mkdir()
            (pathlib.Path(temp) / "README").write_text("x\n", encoding="utf-8")
            git("add", "README")
            git("commit", "-q", "-m", "base without the switch file")
            switch.write_text("enabled: false\n", encoding="utf-8")
            git("add", "licensing/snippet-matcher.yaml")
            git("commit", "-q", "-m", "switch off")
            switch.write_text("enabled: true\n", encoding="utf-8")
            git("commit", "-q", "-a", "-m", "pull request switches it on")
            old = os.getcwd()
            os.chdir(temp)
            try:
                path = "licensing/snippet-matcher.yaml"
                self.assertEqual(matcher_switch.main([path, "--require-on"]), 0)
                self.assertEqual(matcher_switch.main([path, "--git-rev", "HEAD^1", "--require-on"]), 1)
                self.assertEqual(matcher_switch.main([path, "--git-rev", "HEAD~2", "--require-on"]), 1)
                self.assertEqual(matcher_switch.main([path, "--git-rev", "HEAD", "--require-on"]), 0)
            finally:
                os.chdir(old)

    def test_outputs_and_require_on(self):
        with tempfile.TemporaryDirectory() as temp:
            switch = pathlib.Path(temp) / "switch.yaml"
            output = pathlib.Path(temp) / "output"
            switch.write_text("enabled: false\n", encoding="utf-8")
            old = os.environ.get("GITHUB_OUTPUT")
            os.environ["GITHUB_OUTPUT"] = str(output)
            try:
                self.assertEqual(matcher_switch.main([str(switch)]), 0)
                self.assertEqual(matcher_switch.main([str(switch), "--require-on"]), 1)
                self.assertEqual(matcher_switch.main([str(pathlib.Path(temp) / "missing.yaml"), "--require-on"]), 1)
            finally:
                if old is None:
                    del os.environ["GITHUB_OUTPUT"]
                else:
                    os.environ["GITHUB_OUTPUT"] = old
            self.assertEqual(output.read_text(encoding="utf-8"), "enabled=false\n" * 3)


class ReportTest(unittest.TestCase):
    RESULTS = {
        "1.kt": [{"id": "none"}],
        "2.kt": [{"id": "snippet", "lines": "10-40", "oss_lines": "100-130", "matched": "61%",
                  "purl": ["pkg:github/example/project"], "url": "https://github.com/example/project",
                  "licenses": [{"name": "GPL-2.0-only"}, {"name": "MIT"}]}],
        "3.kt": [{"id": "file", "lines": "all", "oss_lines": "all", "matched": "100%",
                  "purl": ["pkg:github/obhijatra/obhijatra"], "licenses": []}],
        "4.json": [{"id": "dependency"}],
    }

    def run_report(self, results):
        with tempfile.TemporaryDirectory() as temp:
            path = pathlib.Path(temp) / "results.json"
            path.write_text(json.dumps(results), encoding="utf-8")
            return matcher_report.main([str(path)])

    def test_matches_fail_and_own_repository_is_ignored(self):
        found = list(matcher_report.matches(self.RESULTS))
        self.assertEqual([path for path, _ in found], ["2.kt"])
        self.assertIn("GPL-2.0-only, MIT", matcher_report.describe(*found[0]))
        self.assertEqual(self.run_report(self.RESULTS), 1)

    def test_no_match_passes_and_bad_input_is_an_error(self):
        self.assertEqual(self.run_report({"1.kt": [{"id": "none"}]}), 0)
        self.assertEqual(self.run_report(["not", "a", "dict"]), 2)
        self.assertEqual(matcher_report.main(["/nonexistent/results.json"]), 2)

    def test_missing_answers_are_an_error(self):
        with tempfile.TemporaryDirectory() as temp:
            results = pathlib.Path(temp) / "results.json"
            results.write_text(json.dumps({"a.kt": [{"id": "none"}]}), encoding="utf-8")
            wfp = pathlib.Path(temp) / "sent.wfp"
            wfp.write_text("file=0,10,0.kt\n4=abc\nfile=1,20,1.kt\n", encoding="utf-8")
            self.assertEqual(matcher_report.main([str(results), "--wfp", str(wfp)]), 2)
            wfp.write_text("file=0,10,0.kt\n4=abc\n", encoding="utf-8")
            self.assertEqual(matcher_report.main([str(results), "--wfp", str(wfp)]), 0)
            self.assertEqual(matcher_report.main([str(results), "--wfp", str(pathlib.Path(temp) / "none.wfp")]), 2)


class MatcherFilesTest(unittest.TestCase):
    def test_recorded_and_exempt_files_are_left_out(self):
        paths = ["android/gradlew", "LICENSE.md", "tools/snippetcheck/traps/gpl3-header.kt.txt", KT, "docs/a.md"]
        kept, left_out = matcher_files.choose(paths, {"android/gradlew"})
        self.assertEqual(kept, [KT, "docs/a.md"])
        self.assertEqual([path for path, _ in left_out], paths[:3])

    def test_command_line(self):
        with tempfile.TemporaryDirectory() as temp:
            listed = pathlib.Path(temp) / "changed.txt"
            listed.write_text(f"LICENSE.md\n{KT}\n", encoding="utf-8")
            chosen = pathlib.Path(temp) / "files.txt"
            provenance = pathlib.Path(temp) / "PROVENANCE.csv"
            provenance.write_text("path,origin\n", encoding="utf-8")
            self.assertEqual(matcher_files.main([str(listed), str(chosen), "--provenance", str(provenance)]), 0)
            self.assertEqual(chosen.read_text(encoding="utf-8"), f"{KT}\n")


if __name__ == "__main__":
    unittest.main()
