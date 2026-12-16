#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Unit tests for scancode_gate.py. They use made-up ScanCode results, so ScanCode itself is not
needed; the real ScanCode run, with the seeded traps, happens in the workflow job."""

import json
import pathlib
import sys
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))

import notice_check  # noqa: E402
import scancode_gate  # noqa: E402

POLICY = notice_check.Policy({
    "lists": {
        "allow": {"licences": ["MIT", "Apache-2.0"], "fonts_only": ["OFL-1.1"]},
        "owner_list": {"licences": ["Zlib"], "documents_images_data_only": ["CC-BY-4.0"]},
        "review_b": {"licences": [{"id": "MPL-2.0"}]},
        "deny": {"licences": ["GPL-*", "AGPL-*", "LGPL-*", "CC-BY-SA-*"]},
    }
})
RULES = {
    "notice.RULE": {"identifier": "notice.RULE", "is_license_notice": True},
    "text.LICENSE": {"identifier": "text.LICENSE", "is_license_text": True, "is_from_license": True},
    "reference.RULE": {"identifier": "reference.RULE", "is_license_reference": True},
    "tag.RULE": {"identifier": "tag.RULE", "is_license_tag": True},
    "clue.RULE": {"identifier": "clue.RULE", "is_license_clue": True},
}
LICENCES = [
    {"key": "gpl-3.0-plus", "spdx_license_key": "GPL-3.0-or-later", "category": "Copyleft"},
    {"key": "mpl-2.0", "spdx_license_key": "MPL-2.0", "category": "Copyleft Limited"},
    {"key": "polyform-noncommercial-1.0.0", "spdx_license_key": "PolyForm-Noncommercial-1.0.0",
     "category": "Free Restricted"},
    {"key": "unknown-spdx", "spdx_license_key": "LicenseRef-scancode-unknown-spdx", "category": "Unstated License"},
    {"key": "some-source-available", "spdx_license_key": "LicenseRef-scancode-some-source-available",
     "category": "Source-available"},
    {"key": "bsd-simplified-darwin", "spdx_license_key": "LicenseRef-scancode-bsd-simplified-darwin",
     "category": "Permissive"},
    {"key": "cc-by-4.0", "spdx_license_key": "CC-BY-4.0", "category": "Permissive"},
]


# A licence that each trap's expected identifier stands for, for the made-up results.
TRAP_LICENCE = {"GPL-3.0": "GPL-3.0-or-later", "GPL-": "GPL-2.0-only", "MPL-2.0": "MPL-2.0",
                "AGPL-3.0": "AGPL-3.0-only", "LGPL-2.1": "LGPL-2.1-or-later", "GPL-2.0": "GPL-2.0-only",
                "CC-BY-SA": "CC-BY-SA-4.0"}


def match(spdx, rule="notice.RULE", matcher="2-aho", line=1, words=40):
    return {"license_expression_spdx": spdx, "rule_identifier": rule, "matcher": matcher, "start_line": line,
            "score": 100.0, "match_coverage": 100.0, "matched_length": words, "matched_text": "made-up text"}


def results(entries, clues=None):
    files = []
    for path, matches in entries.items():
        files.append({"path": f"changed/{path}", "type": "file", "scan_errors": [],
                      "license_detections": [{"matches": matches}] if matches else [],
                      "license_clues": (clues or {}).get(path, [])})
    for case in scancode_gate.CASES:
        expected, licence = case[3], case[4]
        matches = [match(TRAP_LICENCE[licence])] if expected == "fail" else []
        files.append({"path": f"traps/{case[2]}", "type": "file", "license_detections": [{"matches": matches}]})
    files.append({"path": "changed", "type": "directory"})
    return {"files": files, "license_references": LICENCES, "license_rule_references": list(RULES.values()),
            "headers": [{"errors": []}]}


def run(entries, clues=None):
    manifest = {"changed": sorted(entries), "skipped": [], "traps": [case[2] for case in scancode_gate.CASES]}
    return scancode_gate.judge(results(entries, clues), manifest, POLICY)


class JudgeTests(unittest.TestCase):
    def test_refused_notice_text_and_tag_fail(self):
        findings, _, _, problems = run({
            "a.kt": [match("GPL-3.0-or-later")],
            "b.kt": [match("GPL-3.0-or-later", rule="text.LICENSE")],
            "c.kt": [match("GPL-3.0-or-later", rule="synthetic", matcher="1-spdx-id")],
            "d.kt": [match("GPL-3.0-or-later", rule="tag.RULE")],
        })
        self.assertEqual(problems, [])
        self.assertEqual(sorted(item.path for item in findings), ["a.kt", "b.kt", "c.kt", "d.kt"])

    def test_mentions_by_name_do_not_fail(self):
        findings, mentions, _, problems = run({
            "docs/rules.md": [match("GPL-3.0-or-later", rule="reference.RULE")],
            "tools/x.py": [match("MPL-2.0", rule="clue.RULE")],
        })
        self.assertEqual((findings, problems), ([], []))
        self.assertEqual(len(mentions), 2)

    def test_short_notices_and_labels_only_count_as_mentions(self):
        findings, mentions, _, _ = run({
            "docs/a.md": [match("GPL-2.0-only", rule="tag.RULE", words=2)],
            "b.kt": [match("LGPL-2.0-or-later", words=scancode_gate.MIN_WORDS - 1)],
            "c.kt": [match("GPL-3.0-or-later", rule="synthetic", matcher="1-spdx-id", words=1)],
        })
        self.assertEqual([item.path for item in findings], ["c.kt"])
        self.assertEqual(len(mentions), 2)

    def test_mpl_notice_fails_as_review_b(self):
        findings, _, _, _ = run({"a.kt": [match("MPL-2.0")]})
        self.assertEqual(len(findings), 1)
        self.assertIn("review_b", findings[0].reason)

    def test_own_licence_and_unknown_pass(self):
        own = "PolyForm-Noncommercial-1.0.0 OR LicenseRef-scancode-unknown-spdx"
        findings, _, _, _ = run({"a.kt": [match(own, rule="synthetic", matcher="1-spdx-id")],
                                 "README.md": [match("PolyForm-Noncommercial-1.0.0", rule="reference.RULE")]})
        self.assertEqual(findings, [])

    def test_documents_only_licence(self):
        findings, _, _, _ = run({"docs/a.md": [match("CC-BY-4.0", rule="tag.RULE")],
                                 "a.kt": [match("CC-BY-4.0", rule="tag.RULE")]})
        self.assertEqual([item.path for item in findings], ["a.kt"])

    def test_category_decides_for_licences_outside_the_lists(self):
        findings, _, _, _ = run({"a.kt": [match("LicenseRef-scancode-some-source-available")],
                                 "b.kt": [match("LicenseRef-scancode-bsd-simplified-darwin")]})
        self.assertEqual([item.path for item in findings], ["a.kt"])

    def test_piece_of_licence_text_reported_as_clue_fails(self):
        clue = dict(match("AGPL-3.0-or-later", rule="text.LICENSE"), match_coverage=12.0)
        findings, _, _, _ = run({"a.kt": []}, clues={"a.kt": [clue]})
        self.assertEqual(len(findings), 1)

    def test_scan_errors_and_missing_files_are_problems(self):
        data = results({"a.kt": []})
        data["files"][0]["scan_errors"] = ["timeout"]
        manifest = {"changed": ["a.kt", "gone.kt"], "skipped": [], "traps": []}
        _, _, _, problems = scancode_gate.judge(data, manifest, POLICY)
        self.assertEqual(len(problems), 2)

    def test_trap_not_caught_is_a_problem(self):
        data = results({})
        first_trap = next(entry for entry in data["files"] if entry["path"].startswith("traps/"))
        first_trap["license_detections"] = []
        manifest = {"changed": [], "skipped": [], "traps": []}
        _, _, trap_lines, problems = scancode_gate.judge(data, manifest, POLICY)
        self.assertTrue(trap_lines[0].startswith("BAD"))
        self.assertEqual(len(problems), 1)

    def test_control_caught_is_a_problem(self):
        data = results({})
        control = next(case for case in scancode_gate.CASES if case[3] == "pass")
        entry = next(item for item in data["files"] if item["path"] == f"traps/{control[2]}")
        entry["license_detections"] = [{"matches": [match("GPL-3.0-or-later")]}]
        _, _, _, problems = scancode_gate.judge(data, {"changed": [], "skipped": [], "traps": []}, POLICY)
        self.assertEqual(problems, [f"trap check failed: {control[0]}"])


class PrepareTests(unittest.TestCase):
    def test_copies_files_and_traps_and_skips_exempt_ones(self):
        with tempfile.TemporaryDirectory() as temp:
            root = pathlib.Path(temp) / "repo"
            (root / "docs").mkdir(parents=True)
            (root / "docs" / "a.md").write_text("hello\n", encoding="utf-8")
            (root / "LICENSE.md").write_text("licence\n", encoding="utf-8")
            (root / ".gitignore").write_text("build/\n", encoding="utf-8")
            (root / "image.png").write_bytes(b"\x89PNG\0\0\0binary")
            out = pathlib.Path(temp) / "scan"
            manifest = scancode_gate.prepare(root, ["docs/a.md", "LICENSE.md", ".gitignore", "image.png", "gone.kt"],
                                             out)
            self.assertEqual(manifest["changed"], ["docs/a.md"])
            self.assertEqual(sorted(path for path, _ in manifest["skipped"]),
                             [".gitignore", "LICENSE.md", "gone.kt", "image.png"])
            self.assertTrue((out / "changed" / "docs" / "a.md").is_file())
            for case in scancode_gate.CASES:
                self.assertTrue((out / "traps" / case[2]).is_file(), case[2])
            json.dumps(manifest)

    def test_every_fixture_exists(self):
        for case in scancode_gate.CASES:
            self.assertTrue((scancode_gate.TRAPS / case[1]).is_file(), case[1])


if __name__ == "__main__":
    unittest.main()
