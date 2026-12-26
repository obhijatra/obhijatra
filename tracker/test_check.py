# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
import pathlib
import sys
import tempfile
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).parent))
import check  # noqa: E402

ROW = {"kid": "KES-0001", "feature": "Text", "tier": "Core", "surface": "collect", "kind": "logic", "android": {"status": "Full"}}


class CheckTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.root = pathlib.Path(folder.name)
        (self.root / "a.test.ts").write_text("it('takes text')", encoding="utf-8")
        self.entry = check.new_entry(ROW)

    def problems(self, features=None):
        return check.check(self.root, {"rows": [ROW]}, {"KES-0001": self.entry} if features is None else features)

    def test_new_entries_are_failing_where_they_apply(self):
        self.assertEqual([self.entry[p] for p in check.PLATFORMS], ["not-applicable", "failing", "failing", "failing"])
        self.assertEqual(self.problems(), [])

    def test_missing_and_unknown_features(self):
        self.assertEqual(self.problems({}), ["KES-0001: missing"])
        self.assertEqual(self.problems({"KES-0001": self.entry, "KES-9999": {}}), ["KES-9999: not in the register"])

    def test_passing_needs_a_test_that_exists(self):
        self.entry["web"] = "passing"
        self.assertEqual(len(self.problems()), 1)
        for evidence, good in (("a.test.ts::takes text", True), ("a.test.ts::other", False), ("b.test.ts::takes text", False),
                               ("a.test.ts", False), ("a.test.ts:: ", False), ("../../etc/passwd::root", False)):
            self.entry["evidence"] = {"web": [evidence]}
            self.assertEqual(self.problems() == [], good, evidence)

    def test_reason_and_status(self):
        self.entry["reasons"] = {}
        self.assertEqual(self.problems(), ["KES-0001: server is not-applicable without a reason"])
        self.entry = check.new_entry(ROW) | {"web": "done"}
        self.assertEqual(self.problems(), ["KES-0001: web has no valid status"])

    def test_renamed_feature(self):
        self.entry["name"] = "Other"
        self.assertEqual(self.problems(), ["KES-0001: name differs from the register"])


if __name__ == "__main__":
    unittest.main()
