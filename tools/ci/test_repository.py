# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Promises that files of this repository make to each other."""

import pathlib
import re
import subprocess
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent.parent


def read(path):
    return (ROOT / path).read_text(encoding="utf-8")


class RepositoryTests(unittest.TestCase):
    def test_files_that_decide_the_build_or_a_check_are_protected(self):
        """A change to these files needs a separate review (CLAUDE.md, "How changes reach main")."""
        protected = read(".github/CODEOWNERS").split("---- Protected paths")[1]
        lines = [line for line in protected.splitlines()[1:] if line.strip() and not line.startswith("#")]
        rules = [line.split()[0] for line in lines]
        for path in ("web/.npmrc", "web/package.json", "web/package-lock.json", "web/size-budgets.json",
                     "web/scripts/size.ts", "tracker/check.py", "tracker/test_check.py", "licensing/policy.yaml",
                     "licensing/exceptions.yaml", "licensing/reviewed-libraries.yaml", "THIRD-PARTY-NOTICES.txt", "PROVENANCE.csv", "server/go.mod",
                     "tools/ci/check_workflows.py", ".github/workflows/server-web.yml"):
            self.assertTrue((ROOT / path).is_file(), path)
            covered = any(f"/{path}" == rule or rule.endswith("/") and f"/{path}".startswith(rule)
                          or rule.endswith("*") and f"/{path}".startswith(rule[:-1]) for rule in rules)
            self.assertTrue(covered, f"{path} has no line under the protected paths of .github/CODEOWNERS")

    def test_the_servers_data_and_keys_are_never_committed(self):
        folder = re.search(r'env\("OBHIJATRA_DATA", "([^"]+)"\)', read("server/cmd/obhijatra/main.go")).group(1)
        for path in (f"server/{folder}/obhijatra.db", f"{folder}/certificates/acme_account+key", "server/keys.json",
                     "server/obhijatra"):
            found = subprocess.run(["git", "check-ignore", "-q", path], cwd=ROOT, check=False)
            self.assertEqual(found.returncode, 0, f"Git does not ignore {path}")

    def test_test_vectors_named_in_the_contracts_exist(self):
        for file in (ROOT / "contracts").glob("*.md"):
            for sentence in re.split(r"(?<=\.)\s", file.read_text(encoding="utf-8")):
                for name in re.findall(r"vectors/\w+\.json", sentence):
                    there = (ROOT / "contracts" / name).is_file()
                    self.assertNotEqual(there, "not written yet" in sentence, f"{file.name} and {name} do not agree")


if __name__ == "__main__":
    unittest.main()
