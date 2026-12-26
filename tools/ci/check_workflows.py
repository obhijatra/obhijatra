#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Workflow rules for .github/workflows (build plan section 2.3, supply-chain rules).

Plain English: fails if a GitHub Actions workflow
- uses a third-party action that is not pinned to a full 40-character commit ID;
- uses a privileged trigger (pull_request_target, workflow_run, issue_comment);
- has no top-level `permissions:` block, or asks for `write-all`;
- puts a `${{ ... }}` expression inside a `run:` script (values must pass through `env:`);
- pipes a command into `tee` or `cat`, or through a pipe that writes to a file, without `set -o pipefail`
  before it, or switches that option off again: the shell then looks only at the last command of the pipe, so
  a check that fails would still show as passed. Other pipes are not judged (`check | sort`);
- reads any secret (S-18-0 has none; signing secrets come later only in the release workflow).
"""

import argparse
import pathlib
import re
import sys

import yaml

PINNED = re.compile(r"^[A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+@[0-9a-f]{40}$")
BANNED_TRIGGERS = ("pull_request_target", "workflow_run", "issue_comment")
EXPRESSION = re.compile(r"\$\{\{")
SECRET = re.compile(r"\bsecrets\.")
# One pipe (or two: "check || tee out" loses a result as well) and the command after it, also on the next line.
PIPE = re.compile(r"(\|\|?)&?[\s\\]*((?:\\\n|&(?!&)|[^|;&\n])*)")
TEE = re.compile(r"(?:^|[\s/\"'])tee\b")
CAT = re.compile(r"(?:^|[\s/\"'])cat\b")
# ">" or ">>" and a file; not 2>, >&2, >(...) or /dev/null.
TO_FILE = re.compile(r"(?<![2>])>>?(?![>&(]|\s*/dev/null)")
PIPEFAIL = re.compile(r"^\s*set -\w*o pipefail\b", re.MULTILINE)
PIPEFAIL_OFF = re.compile(r"\bset\s[^;&|\n]*\+\w*o\s+pipefail\b")


def triggers(document):
    # PyYAML reads the key `on` as the boolean True (YAML 1.1), so accept both.
    value = document.get("on", document.get(True))
    if isinstance(value, str):
        return {value}
    if isinstance(value, list):
        return set(value)
    if isinstance(value, dict):
        return set(value)
    return set()


def walk_steps(document):
    for job_name, job in (document.get("jobs") or {}).items():
        if not isinstance(job, dict):
            continue
        if isinstance(job.get("uses"), str):
            yield job_name, {"uses": job["uses"]}
        for step in job.get("steps") or []:
            if isinstance(step, dict):
                yield job_name, step


def loses_a_result(script):
    pipefail = PIPEFAIL.search(script)
    unsafe = script[:pipefail.start()] if pipefail else script
    return bool(PIPEFAIL_OFF.search(script)) or any(
        TEE.search(command) or pipe == "|" and (CAT.search(command) or TO_FILE.search(command))
        for pipe, command in PIPE.findall(unsafe))


def check_text(name, text):
    problems = []
    document = yaml.safe_load(text) or {}
    for trigger in sorted(triggers(document) & set(BANNED_TRIGGERS)):
        problems.append(f"{name}: the trigger '{trigger}' is not allowed")
    permissions = document.get("permissions")
    if permissions is None:
        problems.append(f"{name}: no top-level 'permissions:' block (least privilege)")
    elif permissions in ("write-all", "read-all"):
        problems.append(f"{name}: top-level permissions '{permissions}' are too broad; list each one")
    for job_name, job in (document.get("jobs") or {}).items():
        if isinstance(job, dict) and job.get("permissions") == "write-all":
            problems.append(f"{name}: job '{job_name}' asks for write-all permissions")
    for job_name, step in walk_steps(document):
        uses = step.get("uses")
        if isinstance(uses, str) and not uses.startswith("./") and not PINNED.match(uses):
            problems.append(f"{name}: job '{job_name}' uses '{uses}', which is not pinned to a full commit ID")
        run = step.get("run")
        if isinstance(run, str) and EXPRESSION.search(run):
            problems.append(f"{name}: job '{job_name}' has '${{{{' inside a run: script; pass it through env:")
        if isinstance(run, str) and loses_a_result(run):
            problems.append(f"{name}: job '{job_name}' pipes into tee, cat or a file without 'set -o pipefail' before "
                            "it, or switches pipefail off, so a failure would be lost")
    if SECRET.search(text):
        problems.append(f"{name}: reads a secret; no workflow may use secrets yet")
    return problems


def main(argv=None):
    parser = argparse.ArgumentParser(description="Check GitHub Actions workflows against the project's rules")
    parser.add_argument("paths", nargs="*", default=None)
    args = parser.parse_args(argv)
    paths = [pathlib.Path(item) for item in args.paths] if args.paths else sorted(
        pathlib.Path(".github/workflows").glob("*.y*ml"))
    if not paths:
        print("No workflow files found.", file=sys.stderr)
        return 2
    problems = []
    for path in paths:
        problems += check_text(str(path), path.read_text(encoding="utf-8"))
    for line in problems:
        print(line)
    print(f"Checked {len(paths)} workflow files: " + ("all follow the rules." if not problems
                                                      else f"{len(problems)} problems."))
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
