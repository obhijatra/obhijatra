# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Tests and seeded traps for the Test Lab result parser.

Fixtures (fixtures/):
- s-18-0/: the real files from the S-18-0 Test Lab run 49817973164 (16 December 2026).
  outcomes.json is unchanged; testlab.log has the results-bucket name, project, history,
  matrix and execution identifiers replaced by REDACTED; models.json keeps 4 fields of 2 phones.
- junit-pass/, junit-fail/: MADE-UP JUnit files (no real Test Lab JUnit file exists yet).
Every trap must make the parser exit non-zero.
"""

import contextlib
import io
import json
import pathlib
import re
import subprocess
import sys
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))

import parse_results  # noqa: E402

FIXTURES = HERE / "fixtures"
REPO = HERE.parent.parent
RUN = FIXTURES / "s-18-0"

# Anything that could identify the owner, his Google Cloud project or a run, or let someone in.
IDENTIFYING = {
    "e-mail address": re.compile(r"[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}"),
    "long number (project number or numeric ID)": re.compile(r"(?<![\d.])\d{10,}"),
    "Google access token": re.compile(r"ya29\.[\w-]+"),
    "GitHub token": re.compile(r"\b(gh[pousr]_[A-Za-z0-9]{20,}|github_pat_\w{20,})"),
    "Google API key": re.compile(r"AIza[\w-]{30,}"),
    "JSON web token": re.compile(r"eyJ[\w-]{8,}\.[\w-]{8,}"),
    "private key": re.compile(r"-----BEGIN [A-Z ]*PRIVATE KEY-----"),
    "bearer token": re.compile(r"(?i)\bbearer\s+[\w.~+/-]{20,}"),
    "signed URL": re.compile(r"(?i)(X-Goog-(Signature|Credential|Algorithm)|GoogleAccessId=|[?&]Signature=)"),
    "URL with a token": re.compile(r"(?i)[?&](access_token|token|sig|key)="),
    "Test Lab results bucket": re.compile(r"test-lab-(?!REDACTED)[a-z0-9]{6,}"),
    "Test Lab history ID": re.compile(r"\bbh\.[0-9a-f]{8,}"),
    "Test Lab matrix ID": re.compile(r"matrix-(?!REDACTED)[a-z0-9]{8,}"),
    "service account": re.compile(r"gserviceaccount\.com"),
}


def identifying(text):
    return [name for name, pattern in IDENTIFYING.items() if pattern.search(text)]


def run(*argv):
    """Run the parser; return (exit status, printed text)."""
    out = io.StringIO()
    err = io.StringIO()
    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
        status = parse_results.main([str(item) for item in argv])
    return status, out.getvalue() + err.getvalue()


def summary(*argv):
    status, text = run(*argv, "--json", "-")
    return status, json.loads(text)


class Workspace(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.dir = pathlib.Path(self.temp.name)

    def tearDown(self):
        self.temp.cleanup()

    def write(self, name, text):
        path = self.dir / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")
        return path

    def outcomes(self, a10_outcome="Passed", a10_details="--"):
        data = json.loads((RUN / "outcomes.json").read_text(encoding="utf-8"))
        for entry in data:
            if entry["axis_value"].startswith("a10-"):
                entry["outcome"], entry["test_details"] = a10_outcome, a10_details
        return self.write("outcomes.json", json.dumps(data))

    def log(self, change):
        return self.write("testlab.log", change((RUN / "testlab.log").read_text(encoding="utf-8")))


class RealRunTests(Workspace):
    def test_s18_0_run_passes_with_both_phones(self):
        status, result = summary("--outcomes", RUN / "outcomes.json", "--log", RUN / "testlab.log",
                                 "--models", RUN / "models.json",
                                 "--expect", "model=a03su,version=33,locale=en,orientation=portrait",
                                 "--expect", "a10-29-en-portrait")
        self.assertEqual(status, 0, result["problems"])
        self.assertEqual(result["verdict"], "pass")
        phones = {device["model"]: device for device in result["devices"]}
        self.assertEqual(sorted(phones), ["a03su", "a10"])
        self.assertEqual(phones["a03su"]["api_level"], 33)
        self.assertEqual(phones["a10"]["api_level"], 29)
        self.assertEqual(phones["a03su"]["model_name"], "Samsung Galaxy A03s")
        self.assertEqual(phones["a03su"]["outcome"], "Passed")
        self.assertEqual(phones["a03su"]["crashes"], 0)
        self.assertIsNone(phones["a03su"]["anrs"])  # the outcome list does not report ANRs
        # The S-18-0 note: about 60 s waiting for phones and about 110 s running.
        self.assertEqual(result["matrix"]["waiting_seconds"], 60)
        self.assertEqual(result["matrix"]["running_seconds"], 109)
        self.assertEqual(result["matrix"]["total_seconds"], 169)
        self.assertEqual(result["matrix"]["final_states"], {"Finished": 2})

    def test_plain_table_and_markdown(self):
        report = self.dir / "summary.md"
        status, text = run("--outcomes", RUN / "outcomes.json", "--log", RUN / "testlab.log",
                           "--summary", report)
        self.assertEqual(status, 0)
        self.assertRegex(text, r"a03su\s+33\s+Passed")
        self.assertIn("waited 60 s for phones, ran 109 s", text)
        self.assertIn("Result: every phone passed.", text)
        markdown = report.read_text(encoding="utf-8")
        self.assertIn("### Test Lab results (parsed)", markdown)
        self.assertIn("| a10 | 29 | Passed |", markdown)

    def test_json_file_output(self):
        target = self.dir / "summary.json"
        status, _ = run("--outcomes", RUN / "outcomes.json", "--json", target)
        self.assertEqual(status, 0)
        written = json.loads(target.read_text(encoding="utf-8"))
        self.assertEqual(written["schema"], "obhijatra.testlab-summary/1")
        self.assertEqual(written["exit_code"], 0)

    def test_script_runs_isolated(self):
        done = subprocess.run([sys.executable, "-I", str(HERE / "parse_results.py"),
                               "--outcomes", str(RUN / "outcomes.json")],
                              capture_output=True, text=True, check=False)
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertIn("a10", done.stdout)


class ParsingTests(Workspace):
    def test_axis_values(self):
        self.assertEqual(parse_results.parse_axis("dm1q-SM-S911U-34-en-portrait")["model"], "dm1q-SM-S911U")
        self.assertEqual(parse_results.parse_axis("TECNO-KI5k-33-en_US-landscape")["locale"], "en_US")
        self.assertIsNone(parse_results.parse_axis("a03su-?-en-portrait")["api_level"])
        self.assertIsNone(parse_results.parse_axis("not-a-phone"))
        self.assertEqual(parse_results.parse_axis("a10-29-en-portrait_rerun_1", allow_suffix=True)["axis"],
                         "a10-29-en-portrait")

    def test_junit_time_and_counts(self):
        status, result = summary("--outcomes", RUN / "outcomes.json", "--junit", FIXTURES / "junit-pass")
        self.assertEqual(status, 0, result["problems"])
        phones = {device["model"]: device for device in result["devices"]}
        self.assertEqual(phones["a03su"]["duration_seconds"], 7.412)
        self.assertEqual(phones["a03su"]["tests"]["total"], 3)
        self.assertEqual(phones["a10"]["tests"]["skipped"], 1)
        self.assertEqual(phones["a10"]["anrs"], 0)

    def test_testsuites_root_and_suite_name(self):
        path = self.write("results.xml", (
            '<testsuites><testsuite name="a12-31-en-portrait" tests="1" time="2.5">'
            '<testcase name="t" classname="c" time="2.5"/></testsuite></testsuites>'))
        status, result = summary("--junit", path)
        self.assertEqual(status, 0, result["problems"])
        self.assertEqual(result["devices"][0]["model"], "a12")
        self.assertEqual(result["devices"][0]["duration_seconds"], 2.5)

    def test_duplicate_phone_entries_that_pass(self):
        data = [{"axis_value": "a10-29-en-portrait", "outcome": outcome, "test_details": "--"}
                for outcome in ("Passed", "Flaky", "Passed")]
        status, result = summary("--outcomes", self.write("twice.json", json.dumps(data)))
        self.assertEqual(status, 0, result["problems"])
        self.assertEqual([device["outcome"] for device in result["devices"]], ["Flaky"])

    def test_single_phone_log(self):
        log = self.write("single.log", "14:00:00 Test is Pending\n14:00:30 Test is Running\n"
                                       "14:02:00 Test is Finished\n\nInstrumentation testing complete.\n")
        result = parse_results.read_log(log)
        self.assertEqual((result["waiting_seconds"], result["running_seconds"]), (30, 90))

    def test_log_past_midnight(self):
        log = self.write("midnight.log", "\r23:59:50 Test matrix status: Pending:1 \r00:00:10 Test matrix "
                                         "status: Running:1 \r00:01:00 Test matrix status: Finished:1 \n"
                                         "Robo testing complete.\n")
        result = parse_results.read_log(log)
        self.assertEqual((result["waiting_seconds"], result["running_seconds"]), (20, 50))


class SeededTraps(Workspace):
    """Each of these must NOT pass."""

    def assertFails(self, *argv, status=1):
        got, text = run(*argv)
        self.assertEqual(got, status, text)
        return text

    def test_trap_failed_phone(self):
        text = self.assertFails("--outcomes", self.outcomes("Failed", "Application crashed"))
        self.assertIn("a10-29-en-portrait: the app crashed", text)

    def test_trap_inconclusive_phone(self):
        self.assertFails("--outcomes", self.outcomes("Inconclusive", "Infrastructure failure"))

    def test_trap_skipped_phone(self):
        self.assertFails("--outcomes", self.outcomes("Skipped", "Incompatible device/OS combination"))

    def test_trap_unknown_outcome(self):
        self.assertFails("--outcomes", self.outcomes("Unknown", "Unknown outcome"))

    def test_trap_no_results(self):
        self.assertFails("--outcomes", self.write("empty.json", "[]"))

    def test_trap_missing_phone(self):
        text = self.assertFails("--outcomes", RUN / "outcomes.json", "--expect", "model=a12,version=31")
        self.assertIn("no result came back", text)

    def test_trap_junit_crash_and_anr(self):
        status, result = summary("--junit", FIXTURES / "junit-fail")
        self.assertEqual(status, 1)
        phone = result["devices"][0]
        self.assertEqual((phone["outcome"], phone["crashes"], phone["anrs"]), ("Failed", 1, 1))

    def test_trap_junit_disagrees_with_passed(self):
        text = self.assertFails("--outcomes", RUN / "outcomes.json", "--junit", FIXTURES / "junit-fail")
        self.assertIn("although Test Lab said Passed", text)

    def test_trap_junit_for_unknown_phone(self):
        self.write("a12-31-en-portrait/test_result_1.xml",
                   (FIXTURES / "junit-pass/a03su-33-en-portrait/test_result_1.xml").read_text(encoding="utf-8"))
        self.assertFails("--outcomes", RUN / "outcomes.json", "--junit", self.dir)

    def test_trap_junit_nothing_ran(self):
        self.assertFails("--junit", self.write("a10-29-en-portrait/test_result_1.xml",
                                               '<testsuite name="" tests="0" time="0"/>'))

    def test_trap_log_incomplete(self):
        log = self.log(lambda text: text.split("Robo testing complete.")[0])
        self.assertFails("--outcomes", RUN / "outcomes.json", "--log", log)

    def test_trap_log_error_state(self):
        log = self.log(lambda text: text.replace("Finished:2", "Error:1 Finished:1"))
        self.assertFails("--outcomes", RUN / "outcomes.json", "--log", log)

    def test_trap_log_unsupported_phone(self):
        log = self.log(lambda text: text + "Some device dimensions are not compatible and will be "
                                           "skipped:\n  [OS-version 31 on a12]\n")
        self.assertIn("could not run on a12 (API 31)",
                      self.assertFails("--outcomes", RUN / "outcomes.json", "--log", log))

    def test_trap_doctype_refused(self):
        path = self.write("a10-29-en-portrait/bad.xml", '<?xml version="1.0"?><!DOCTYPE x [<!ENTITY a "b">]>'
                                                        '<testsuite tests="1"><testcase name="t"/></testsuite>')
        self.assertIn("refused", self.assertFails("--junit", path, status=2))

    def test_trap_doctype_in_utf16_refused(self):
        # A byte search for "<!DOCTYPE" cannot see it in UTF-16; the XML parser itself must.
        path = self.dir / "a10-29-en-portrait" / "test_result_1.xml"
        path.parent.mkdir(parents=True)
        path.write_bytes(('<?xml version="1.0" encoding="UTF-16"?><!DOCTYPE t [<!ENTITY a "crash">]>'
                          '<testsuite tests="1"><testcase name="t"/></testsuite>').encode("utf-16"))
        self.assertIn("refused", self.assertFails("--junit", path, status=2))

    def test_trap_duplicate_phone_worst_counts(self):
        # gcloud's per-step fallback can list a phone twice, sorted Failed before Passed.
        for order in (("Failed", "Passed"), ("Passed", "Failed")):
            with self.subTest(order=order):
                data = [{"axis_value": "a10-29-en-portrait", "outcome": outcome,
                         "test_details": "Application crashed" if outcome == "Failed" else "--"}
                        for outcome in order]
                text = self.assertFails("--outcomes", self.write("twice.json", json.dumps(data)))
                self.assertIn("a10-29-en-portrait: failed", text)
                self.assertIn("a10-29-en-portrait: the app crashed", text)

    def test_trap_passed_but_junit_nothing_ran(self):
        self.write("a10-29-en-portrait/test_result_1.xml", '<testsuite name="" tests="0" time="0"/>')
        text = self.assertFails("--outcomes", RUN / "outcomes.json", "--junit", self.dir)
        self.assertIn("a10-29-en-portrait: no test ran", text)

    def test_trap_expect_misspelt_or_empty(self):
        # Each of these once matched every phone silently; now each is refused.
        for spec in ("Model=a12,Version=31", "device=a12", "model=", "version=31",
                     "model=a10,version=x", "model=a10,model=a12", "model=a10,,version=29"):
            with self.subTest(spec=spec):
                self.assertFails("--outcomes", RUN / "outcomes.json", "--expect", spec, status=2)

    def test_trap_bad_inputs(self):
        self.assertFails("--outcomes", self.write("bad.json", "{not json"), status=2)
        self.assertFails("--outcomes", self.write("object.json", '{"axis_value": "a10-29-en-portrait"}'), status=2)
        self.assertFails("--outcomes", self.write("fields.json", '[{"outcome": "Passed"}]'), status=2)
        self.assertFails("--junit", self.write("other.xml", "<html/>"), status=2)
        self.assertFails("--junit", self.dir / "missing.xml", status=2)


class FixtureHygiene(unittest.TestCase):
    def test_fixtures_hold_no_identifying_data(self):
        files = [path for path in FIXTURES.rglob("*") if path.is_file()]
        self.assertGreaterEqual(len(files), 6)
        for path in files:
            with self.subTest(path=path.relative_to(FIXTURES)):
                self.assertEqual(identifying(path.read_text(encoding="utf-8")), [])

    def test_hygiene_check_bites(self):
        # Seeds are assembled here at run time, so no token-like text is stored in the repository.
        at, dot = "@", "."
        seeds = {
            "e-mail address": "someone" + at + "example" + dot + "org",
            "long number (project number or numeric ID)": "projects/" + "9" * 12 + "/locations",
            "Google access token": "ya29" + dot + "a0" + "Xy" * 20,
            "GitHub token": "gh" + "p_" + "A1b2" * 9,
            "Google API key": "AI" + "za" + "Sy" + "x" * 33,
            "JSON web token": "ey" + "J" + "h" * 12 + dot + "ey" + "J" + "p" * 12 + dot + "s" * 10,
            "private key": "-----BEGIN " + "RSA PRIVATE KEY-----",
            "bearer token": "Authorization: " + "Bearer " + "t" * 30,
            "signed URL": "https://storage.example/o?X-Goog-" + "Signature=abc",
            "URL with a token": "https://example/x?access_" + "token=abc",
            "Test Lab results bucket": "test-lab-" + "abc123def456",
            "Test Lab history ID": "bh" + dot + "0123456789abcdef",
            "Test Lab matrix ID": "matrix-" + "ucyvkw2eku",
            "service account": "robot" + at + "example.iam.gservice" + "account.com",
        }
        self.assertEqual(sorted(seeds), sorted(IDENTIFYING))
        for name, text in seeds.items():
            with self.subTest(name=name):
                self.assertIn(name, identifying(text))


def github_glob(pattern):
    """A GitHub Actions path filter as a regular expression (only * and ** are needed here)."""
    if re.search(r"[?+\[\]!]", pattern):
        raise ValueError(f"path filter '{pattern}' uses a character this check does not handle")
    parts = re.split(r"(\*\*|\*)", pattern)
    return re.compile("".join(".*" if part == "**" else "[^/]*" if part == "*" else re.escape(part)
                              for part in parts) + "$")


def testlab_push_paths():
    """The path filters under testlab.yml's triggers (it starts a real Test Lab run on main)."""
    text = (REPO / ".github" / "workflows" / "testlab.yml").read_text(encoding="utf-8")
    patterns = []
    for block in re.finditer(r"^( *)paths: *\n((?:\1 +- *.+\n)+)", text, re.MULTILINE):
        patterns += [line.split("-", 1)[1].strip().strip("'\"") for line in block.group(2).splitlines()]
    return patterns


class TriggerGuard(unittest.TestCase):
    """Changing this tool must never start a real Test Lab run (which uses the daily free runs)."""

    def test_this_tool_is_outside_the_test_lab_trigger(self):
        patterns = testlab_push_paths()
        self.assertIn("tools/testlab/**", patterns)  # proves the filters were read
        ours = [path.relative_to(REPO).as_posix() for path in HERE.rglob("*") if path.is_file()]
        ours.append(".github/workflows/testlab-parser.yml")
        self.assertTrue((REPO / ours[-1]).is_file())
        for path in ours:
            with self.subTest(path=path):
                self.assertEqual([p for p in patterns if github_glob(p).match(path)], [])

    def test_guard_bites(self):
        patterns = testlab_push_paths()
        for path in ("tools/testlab/content_check.sh", "tools/testlab/x/y.json",
                     ".github/workflows/testlab.yml"):
            with self.subTest(path=path):
                self.assertTrue(any(github_glob(p).match(path) for p in patterns))


if __name__ == "__main__":
    unittest.main()
