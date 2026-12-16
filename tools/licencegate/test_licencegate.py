# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Unit tests for the licence gate's rules (the seeded traps are in traps.py)."""

import json
import os
import pathlib
import sys
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))

import licencegate  # noqa: E402
import yaml  # noqa: E402

ROOT = HERE.parent.parent


def load_policy():
    with open(ROOT / "licensing" / "policy.yaml", encoding="utf-8") as handle:
        policy = yaml.safe_load(handle)
    with open(ROOT / "licensing" / "exceptions.yaml", encoding="utf-8") as handle:
        exceptions = yaml.safe_load(handle)
    return policy, exceptions


class AliasTests(unittest.TestCase):
    def setUp(self):
        with open(HERE / "licence_aliases.json", encoding="utf-8") as handle:
            self.aliases = licencegate.Aliases(json.load(handle))

    def test_common_apache_spellings(self):
        for name in ("The Apache Software License, Version 2.0", "Apache License, Version 2.0", "Apache-2.0"):
            self.assertEqual(self.aliases.to_spdx(name, None), "Apache-2.0", name)

    def test_address_only(self):
        self.assertEqual(self.aliases.to_spdx(None, "http://www.apache.org/licenses/LICENSE-2.0.txt"), "Apache-2.0")
        self.assertEqual(self.aliases.to_spdx(None, "https://www.gnu.org/licenses/agpl-3.0.html"), "AGPL-3.0-only")

    def test_name_and_address_that_disagree_are_unknown(self):
        self.assertIsNone(self.aliases.to_spdx("MIT", "https://www.gnu.org/licenses/gpl-3.0.html"))

    def test_unrecognised_name_is_unknown(self):
        self.assertIsNone(self.aliases.to_spdx("Public Domain", None))


class PolicyTests(unittest.TestCase):
    def setUp(self):
        policy, exceptions = load_policy()
        self.policy = licencegate.Policy(policy, exceptions)

    def test_lists(self):
        self.assertEqual(self.policy.classify("MIT"), "ALLOW")
        self.assertEqual(self.policy.classify("Zlib"), "OWNER-APPROVED")
        self.assertEqual(self.policy.classify("MPL-2.0"), "NEEDS-OWNER")
        self.assertEqual(self.policy.classify("OFL-1.1"), "NOT-FOR-CODE")
        self.assertEqual(self.policy.classify("CC-BY-4.0"), "NOT-FOR-CODE")
        for denied in ("GPL-2.0-only", "AGPL-3.0-only", "LGPL-2.1-only", "SSPL-1.0", "BUSL-1.1", "FSL-1.1-MIT"):
            self.assertEqual(self.policy.classify(denied), "DENY", denied)
        self.assertEqual(self.policy.classify("WTFPL"), "UNKNOWN")
        self.assertEqual(self.policy.classify(None), "UNKNOWN")

    def test_with_exception_needs_review(self):
        self.assertEqual(self.policy.classify("Apache-2.0 WITH LLVM-exception"), "UNKNOWN")
        self.assertEqual(self.policy.classify("GPL-2.0-only WITH Classpath-exception-2.0"), "DENY")

    def test_named_bans_only_take_maven_patterns(self):
        patterns = [pattern for pattern, _, _ in self.policy.named_bans]
        self.assertIn("io.tus.android.client:*", patterns)
        self.assertIn("com.google.firebase:*", patterns)
        self.assertNotIn("npm:openpgp", patterns)

    def test_exception_must_exist_in_policy(self):
        policy, _ = load_policy()
        with self.assertRaises(licencegate.GateError):
            licencegate.Policy(policy, {"exceptions": [{"policy_id": "RX-99"}]})


class RunTests(unittest.TestCase):
    def test_empty_component_list_is_refused(self):
        with tempfile.TemporaryDirectory() as workdir:
            components = os.path.join(workdir, "components.json")
            with open(components, "w", encoding="utf-8") as handle:
                json.dump({"configurations": {"releaseRuntimeClasspath": []}}, handle)
            status = licencegate.main([
                "--components", components,
                "--policy", str(ROOT / "licensing" / "policy.yaml"),
                "--exceptions", str(ROOT / "licensing" / "exceptions.yaml"),
                "--repo", ".*=" + (HERE / "fixtures" / "repo").as_uri(),
                "--min-components", "1"])
            self.assertEqual(status, 2)


if __name__ == "__main__":
    unittest.main()
