# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Unit tests for the licence gate's rules (the seeded traps are in traps.py)."""

import contextlib
import email.message
import io
import json
import os
import pathlib
import sys
import tempfile
import unittest
import urllib.error
from datetime import datetime, timedelta, timezone
from unittest import mock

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


# ---- Polite retries on HTTP 429 and 5xx (no real network: a stand-in server answers) ----

APACHE_POM = (HERE / "fixtures" / "repo" / "fixture" / "apache-lib" / "1.0" / "apache-lib-1.0.pom").read_bytes()
FAKE_REPO = "https://repo.example.invalid/maven2"  # .invalid never resolves (RFC 2606)
NOW = datetime(2026, 12, 16, 18, 0, 0, tzinfo=timezone.utc)


class FakeResponse:
    def __init__(self, data):
        self.data = data

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        return False

    def read(self):
        return self.data


class FakeServer:
    """Answers each request with the next scripted answer; the last answer repeats for ever.

    An answer is POM bytes (success), an HTTP status code, or (status code, Retry-After value).
    """

    def __init__(self, *answers):
        self.answers = list(answers)
        self.urls = []

    def __call__(self, request, timeout):
        self.urls.append(request.full_url)
        answer = self.answers.pop(0) if len(self.answers) > 1 else self.answers[0]
        if isinstance(answer, bytes):
            return FakeResponse(answer)
        code, retry_after = answer if isinstance(answer, tuple) else (answer, None)
        headers = email.message.Message()
        if retry_after is not None:
            headers["Retry-After"] = retry_after
        raise urllib.error.HTTPError(request.full_url, code, "simulated", headers, None)


class RetryTests(unittest.TestCase):
    def reader(self, server, routes=((".*", FAKE_REPO),)):
        self.sleeps = []
        reader = licencegate.PomReader(list(routes), opener=server, sleep=self.sleeps.append, clock=lambda: NOW)
        return reader

    def fetch(self, reader, name="apache-lib"):
        with contextlib.redirect_stderr(io.StringIO()):
            return reader.fetch("fixture", name, "1.0")

    def test_429_then_success_is_read(self):
        server = FakeServer(429, APACHE_POM)
        root = self.fetch(self.reader(server))
        self.assertEqual(licencegate.pom_licences(root)[0]["name"], "The Apache Software License, Version 2.0")
        self.assertEqual(len(server.urls), 2)
        self.assertEqual(self.sleeps, [5.0])

    def test_429_every_time_still_fails(self):
        server = FakeServer(429)
        with self.assertRaises(licencegate.GateError) as caught:
            self.fetch(self.reader(server))
        self.assertIn("HTTP 429 on try 5 of 5", str(caught.exception))
        self.assertEqual(len(server.urls), 5)
        self.assertEqual(self.sleeps, [5.0, 10.0, 20.0, 40.0])

    def test_server_errors_are_retried(self):
        server = FakeServer(503, 502, 500, APACHE_POM)
        self.assertIsNotNone(self.fetch(self.reader(server)))
        self.assertEqual(self.sleeps, [5.0, 10.0, 20.0])

    def test_retry_after_seconds_are_honoured(self):
        server = FakeServer((429, "30"), APACHE_POM)
        self.fetch(self.reader(server))
        self.assertEqual(self.sleeps, [30.0])

    def test_retry_after_date_is_honoured(self):
        when = (NOW + timedelta(seconds=12)).strftime("%a, %d %b %Y %H:%M:%S GMT")
        server = FakeServer((503, when), APACHE_POM)
        self.fetch(self.reader(server))
        self.assertEqual(self.sleeps, [12.0])

    def test_shorter_retry_after_does_not_shorten_the_back_off(self):
        server = FakeServer(429, (429, "1"), APACHE_POM)
        self.fetch(self.reader(server))
        self.assertEqual(self.sleeps, [5.0, 10.0])

    def test_retry_after_longer_than_the_limit_fails_without_waiting(self):
        server = FakeServer((429, "3600"), APACHE_POM)
        with self.assertRaises(licencegate.GateError) as caught:
            self.fetch(self.reader(server))
        self.assertIn("3600 s wait", str(caught.exception))
        self.assertEqual(len(server.urls), 1)
        self.assertEqual(self.sleeps, [])

    def test_total_waiting_is_capped_for_the_whole_run(self):
        server = FakeServer(429)
        reader = self.reader(server)
        reader.MAX_TOTAL_WAIT = 20.0
        with self.assertRaises(licencegate.GateError) as caught:
            self.fetch(reader)
        self.assertIn("waiting limit", str(caught.exception))
        self.assertEqual(self.sleeps, [5.0, 10.0])  # the next wait (20 s) would pass the 20 s limit
        self.assertEqual(len(server.urls), 3)

    def test_after_giving_up_the_gate_stops_asking_that_server(self):
        other = "https://other.example.invalid/maven2"
        server = FakeServer(429, 429, 429, 429, 429, APACHE_POM)
        reader = self.reader(server, routes=(("fixture", FAKE_REPO), ("elsewhere", other)))
        with self.assertRaises(licencegate.GateError):
            self.fetch(reader)
        with self.assertRaises(licencegate.GateError) as caught:
            self.fetch(reader, name="child-lib")
        self.assertIn("did not try", str(caught.exception))
        self.assertEqual(len(server.urls), 5)  # no request for child-lib
        with contextlib.redirect_stderr(io.StringIO()):
            self.assertIsNotNone(reader.fetch("elsewhere", "apache-lib", "1.0"))  # another server is still asked
        self.assertTrue(server.urls[-1].startswith(other))

    def test_not_found_and_other_errors_are_not_retried(self):
        server = FakeServer(404)
        reader = self.reader(server)
        self.assertIsNone(self.fetch(reader))
        server = FakeServer(403, APACHE_POM)
        with self.assertRaises(licencegate.GateError) as caught:
            self.fetch(self.reader(server))
        self.assertIn("HTTP 403", str(caught.exception))
        self.assertEqual(len(server.urls), 1)
        self.assertEqual(self.sleeps, [])

    def test_retry_after_values(self):
        parse = licencegate.retry_after_seconds
        self.assertEqual(parse("120", NOW), 120.0)
        self.assertEqual(parse(" 7 ", NOW), 7.0)
        self.assertEqual(parse("Wed, 16 Dec 2026 18:01:00 GMT", NOW), 60.0)
        self.assertEqual(parse("Wed, 16 Dec 2026 17:00:00 GMT", NOW), 0.0)  # in the past: no wait
        self.assertEqual(parse("9" * 400, NOW), float("inf"))
        for unreadable in (None, "", "-5", "1.5", "soon"):
            self.assertIsNone(parse(unreadable, NOW), unreadable)


class RetryRunTests(unittest.TestCase):
    """The whole gate, with the network and the wait replaced: a retry must never become a pass."""

    def run_gate(self, server):
        sleeps = []
        with tempfile.TemporaryDirectory() as workdir:
            components = os.path.join(workdir, "components.json")
            verdicts = os.path.join(workdir, "verdicts.json")
            with open(components, "w", encoding="utf-8") as handle:
                json.dump({"configurations": {"releaseRuntimeClasspath": ["fixture:apache-lib:1.0"]}}, handle)
            with mock.patch.object(licencegate.urllib.request, "urlopen", server), \
                    mock.patch.object(licencegate.time, "sleep", sleeps.append), \
                    contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
                status = licencegate.main([
                    "--components", components,
                    "--policy", str(ROOT / "licensing" / "policy.yaml"),
                    "--exceptions", str(ROOT / "licensing" / "exceptions.yaml"),
                    "--repo", ".*=" + FAKE_REPO,
                    "--json", verdicts])
            with open(verdicts, encoding="utf-8") as handle:
                verdict = json.load(handle)[0]["verdict"]
        return status, verdict, sleeps

    def test_429_then_success_passes(self):
        self.assertEqual(self.run_gate(FakeServer(429, APACHE_POM)), (0, "ALLOW", [5.0]))

    def test_429_every_time_fails_the_gate(self):
        status, verdict, sleeps = self.run_gate(FakeServer(429))
        self.assertEqual((status, verdict), (1, "FETCH-FAILED"))
        self.assertEqual(sleeps, [5.0, 10.0, 20.0, 40.0])


if __name__ == "__main__":
    unittest.main()
