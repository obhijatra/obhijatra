# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Promises that files of this repository make to each other."""

import csv
import os
import pathlib
import re
import subprocess
import unittest

import yaml

ROOT = pathlib.Path(__file__).resolve().parent.parent.parent
SERVER_WEB = ".github/workflows/server-web.yml"

# Fonts, pictures, sounds, films and packed files. Every other file that is no text counts as well.
WORK = re.compile(r"\.(ttf|otf|woff2?|eot|svg|png|jpe?g|gif|webp|avif|heic|ico|bmp|tiff?|eps|ai|psd|mp3|m4a|aac|ogg|oga"
                  r"|opus|wav|flac|mid|mp4|m4v|webm|mov|avi|mkv|3gp|pdf|docx?|xlsx?|pptx?|od[tsp]|zip|jar|aar|wasm)$", re.IGNORECASE)
# Works of our own, with the script that draws them.
OUR_WORKS = dict.fromkeys(("web/public/collect/icons/icon.svg", "web/public/collect/icons/icon-180.png",
                           "web/public/collect/icons/icon-192.png", "web/public/collect/icons/icon-512.png",
                           "web/public/collect/icons/maskable-512.png"), "web/scripts/build-app-icons.mjs")


def read(path):
    return (ROOT / path).read_text(encoding="utf-8")


def tracked(*folders):
    """The files that are here and that Git knows."""
    names = subprocess.run(["git", "ls-files", "-z", *folders], cwd=ROOT, check=True, capture_output=True, text=True).stdout
    return [name for name in names.split("\0") if (ROOT / name).is_file()]


def is_binary(path):
    """As tools/snippetcheck/notice_check.py sees it, which cannot read a licence in such a file."""
    with open(ROOT / path, "rb") as file:
        return b"\0" in file.read(8192)


def without_origin(files, binary):
    """Works among these files that neither PROVENANCE.csv nor OUR_WORKS names."""
    with open(ROOT / "PROVENANCE.csv", encoding="utf-8", newline="") as table:
        named = {row["path"] for row in csv.DictReader(table)} | set(OUR_WORKS)
    return sorted(file for file in files if (file in binary or WORK.search(file)) and file not in named)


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

    def test_every_font_and_picture_says_where_it_comes_from(self):
        files = tracked()
        self.assertEqual(without_origin(files, set(filter(is_binary, files))), [], "each needs a row in PROVENANCE.csv")
        for file, script in OUR_WORKS.items():
            self.assertIn(file, files)
            self.assertTrue(pathlib.PurePosixPath(file).name in read(script), f"{script} does not draw {file}")

    def test_trap_a_work_without_a_row_is_refused(self):
        added = ["web/src/ui/scratch/photo.jpg", "web/src/ui/fonts/other-font.woff2", "web/public/collect/icons/Star.SVG",
                 "web/src/console/hello.mp3", "web/tests/fill/film.webm", "web/src/ui/model.bin"]
        files = ["web/src/ui/fonts/noto-sans-latin-400.woff2", "web/src/main.ts", *added]
        self.assertEqual(without_origin(files, {"web/src/ui/model.bin"}), sorted(added))

    def test_the_architecture_page_tells_what_exists_from_what_is_planned(self):
        server = read("docs/architecture.md").split("\n## Server\n")[1].split("\n## ")[0]
        built, planned = (re.findall(r"^internal/(\w+)", block, re.MULTILINE) for block in server.split("```")[1::2])
        self.assertGreater(len(built), 10)
        self.assertGreater(len(planned), 0)
        for name in built + planned:
            there = (ROOT / "server/internal" / name).is_dir()
            self.assertEqual(there, name in built, f"internal/{name} stands in the wrong list")

    def test_the_documents_name_only_commands_that_the_server_has(self):
        cases = re.findall(r'^\tcase ("[\w-]+"(?:, "[\w-]+")*):', read("server/cmd/obhijatra/main.go"), re.MULTILINE)
        commands = set(re.findall(r"[\w-]+", " ".join(cases)))
        self.assertIn("serve", commands)
        for page in ("server/README.md", "docs/architecture.md", "docs/security/limits.md", "docs/releasing.md"):
            named = set(re.findall(r"(?:cmd/obhijatra|`obhijatra) ([a-z][\w-]+)", read(page)))
            self.assertLessEqual(named, commands, page)
        says_none = "There is no backup command yet" in read("docs/security/limits.md")
        self.assertNotEqual(says_none, "backup" in commands, "docs/security/limits.md, about backups")


class ServerAndWebsiteTests(unittest.TestCase):
    """The workflow for the server and the website counts everything it should."""

    def setUp(self):
        self.jobs = yaml.safe_load(read(SERVER_WEB))["jobs"]

    def test_the_last_job_passes_only_when_every_other_one_has_passed(self):
        others = [name for name, job in self.jobs.items() if job["name"] != "Server and website: everything passed"]
        self.assertEqual(len(others), len(self.jobs) - 1)
        last = next(job for name, job in self.jobs.items() if name not in others)
        self.assertEqual(sorted(last["needs"]), sorted(others))
        # GitHub counts a job that is left out as passed, so this one also runs when others fail or are cancelled.
        self.assertEqual(last["if"], "always()")
        step = last["steps"][0]
        self.assertEqual(step["env"], {"RESULTS": "${{ join(needs.*.result, ' ') }}"})

        def passes(results):
            env = {**os.environ, "RESULTS": " ".join(results)}
            return subprocess.run(["bash", "-ec", step["run"]], env=env, check=False, capture_output=True).returncode == 0

        good = ["success"] * len(others)
        self.assertTrue(passes(good))
        for place in range(len(others)):
            for result in ("failure", "cancelled", "skipped"):
                self.assertFalse(passes([*good[:place], result, *good[place + 1:]]), (others[place], result))
        self.assertFalse(passes([]))

    def test_no_failure_is_waved_through(self):
        """A job or step with this setting counts as passed when it has failed."""
        self.assertNotIn("continue-on-error", read(SERVER_WEB))

    def test_what_the_race_detector_leaves_out_runs_without_it(self):
        for name in ("server", "large"):
            self.assertEqual(self.jobs[name]["env"]["OBHIJATRA_TEST_POSTGRES_REQUIRED"], "1")
        runs = [line for step in self.jobs["large"]["steps"] for line in step.get("run", "").splitlines()
                if re.match(r"go test (?!-race)", line)]
        left_out = 0
        for file in sorted((ROOT / "server").rglob("*_test.go")):
            text = file.read_text(encoding="utf-8")
            if not re.search(r"^//go:build .*!race\b", text, re.MULTILINE):
                continue
            package = "./" + file.parent.relative_to(ROOT / "server").as_posix()
            for test in re.findall(r"^func (Test\w+)", text, re.MULTILINE):
                left_out += 1
                self.assertTrue(any(package in run.split() and re.search(rf"\b{test}\b", run) for run in runs),
                                f"{test} in {file.name} runs nowhere")
        self.assertGreater(left_out, 0)

    def test_one_forgotten_only_cannot_hide_the_other_browser_tests(self):
        settings = [path for path in tracked("web") if path.endswith("playwright.config.ts")]
        self.assertGreater(len(settings), 5)
        for path in settings:
            self.assertTrue(re.search(r"^    forbidOnly: (true|!!process\.env\.CI),$", read(path), re.MULTILINE), path)
        started = re.findall(r"playwright test\b.*", read("tools/ci/browsers.sh"))
        self.assertEqual([command.split()[2] for command in started], ["--forbid-only"])

    def test_the_tests_of_the_converter_refuse_a_browser_that_they_do_not_use(self):
        """They used to run in Chromium whatever was asked for, and to say that they had passed."""
        for browser in ("firefox", "webkit"):
            ran = subprocess.run([ROOT / "tools/ci/browsers.sh", "test", "converter", browser], check=False,
                                 capture_output=True, text=True)
            self.assertEqual(ran.returncode, 2, browser)
            self.assertIn("Chromium only", ran.stderr)


if __name__ == "__main__":
    unittest.main()
