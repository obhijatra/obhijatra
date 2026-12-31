# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
import re
import unittest

import release


class Notes(unittest.TestCase):
    TEXT = "# What is new\n\n## 1.2.0, 5 March 2027\n\nMaps.\n\n### For you to do\n\nNothing.\n\n## 1.1.0, 1 March 2027\n\nCharts.\n"

    def test_only_the_newest_version_is_released(self):
        self.assertEqual(release.newest(self.TEXT), ("1.2.0", "5 March 2027", "Maps.\n\n### For you to do\n\nNothing."))
        release.check("1.2.0", self.TEXT)
        for version, text in (("1.1.0", self.TEXT), ("1.2", self.TEXT), ("1.2.0", self.TEXT.replace(", 5 March 2027", "")),
                              ("1.2.0", "## 1.2.0, 5 March 2027\n\n## 1.1.0, 1 March 2027\n\nCharts.\n"), ("1.2.0", "")):
            with self.assertRaises(SystemExit):
                release.check(version, text)
        release.newest()  # the file as it is now
        # An entry that nobody can read must not be passed over for the one below it.
        for line in "## 1.3, 6 March 2027", "## 1.3.0 (6 March 2027)", "## 1.3.0, March 2027", "## Next":
            with self.assertRaises(SystemExit) as why:
                release.newest(self.TEXT.replace("## 1.2.0", f"{line}\n\nMore.\n\n## 1.2.0", 1))
            self.assertIn(line, str(why.exception))

    def test_every_release_says_that_nobody_from_outside_has_checked_it(self):
        files = {c: {"name": f"obhijatra-1.2.0-{c}", "bytes": 45_000_000} for c in release.COMPUTERS}
        text = release.notes("1.2.0", "Maps.", files)
        self.assertTrue(text.startswith("**Not yet independently audited.**"))
        for wanted in ("Maps.", "45 MB", release.verify("<file>"), *(f["name"] for f in files.values()), "chmod +x obhijatra-1.2.0-linux-amd64\n",
                       "sudo ./obhijatra-1.2.0-linux-amd64 install\n"):
            self.assertIn(wanted, text)
        self.assertIn("`" + release.verify("<file>") + "`", (release.ROOT / "docs/releasing.md").read_text("utf-8"))
        for place, title in re.findall(r"blob/server-v1\.2\.0/([^)#]+)(?:#([^)]+))?\)", text):
            page = (release.ROOT / place).read_text("utf-8")
            self.assertIn(title, [re.sub(r"[^a-z0-9 -]", "", h.lower()).replace(" ", "-") for h in re.findall(r"^#+ (.+)$", page, re.MULTILINE)] + [""])
        self.assertEqual(set(re.findall(r"blob/([^/]+)/", text)), {"server-v1.2.0"})

    def test_the_programs_are_those_that_are_really_installed_in_a_test(self):
        workflow = (release.ROOT / ".github/workflows/server-web.yml").read_text("utf-8")
        self.assertIn("computer: [ubuntu-24.04, ubuntu-24.04-arm, windows-latest, macos-latest]", workflow)
        self.assertEqual(sorted(release.COMPUTERS), ["darwin-arm64", "linux-amd64", "linux-arm64", "windows-amd64"])


if __name__ == "__main__":
    unittest.main()
