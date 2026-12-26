#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Workflow rules for .github/workflows (build plan section 2.3, supply-chain rules).

Plain English: fails if a GitHub Actions workflow
- uses a third-party action that is not pinned to a full 40-character commit ID;
- uses a privileged trigger (pull_request_target, workflow_run, issue_comment);
- has no top-level `permissions:` block, or asks for `write-all`;
- puts a `${{ ... }}` expression inside a `run:` script (values must pass through `env:`);
- pipes a command into `tee` or `cat`, into a loop or a group (`while`, `if`, `(`, `{`), or into a command
  whose output goes to a file, without `set -o pipefail` before it, or switches that option off again: the shell
  then looks only at the last command of the pipe, so a check that fails would still show as passed. Signs in
  comments and quotes are not pipes, unless a second shell runs them (`bash -c "..."`). Other pipes are not
  judged (`check | sort`, `check | sort -o out`);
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
# A text that a script hands to a command: cat <<END ... END.
HERE_TEXT = re.compile(r"""^([^\n]*(?<!<)<<-?\s*(["']?)(\w+)\2[^\n]*)\n(.*?)^\s*\3$""", re.DOTALL | re.MULTILINE)
# A text in quotes that a second shell runs: bash -c '...'.
SHELL_TEXT = re.compile(r"""(?:(?:sh|su)\b(?:\\\n|[^|;&\n])*\s-\w*c|\beval)\s+(?:'([^']*)'|"((?:\\.|[^"\\])*)")""", re.DOTALL)
# What a shell reads as one piece: in a script, and between double quotes, where only "$(" and "`" begin a script.
IN_SCRIPT = re.compile(r"""\\.|\$'(?:\\.|[^'\\])*'|'[^']*'|(?<![^\s;&|()])#[^\n]*|\$?\(|.""", re.DOTALL)
IN_QUOTES = re.compile(r"\\.|\$\(|.", re.DOTALL)
OPENS = {"(": ")", "$(": ")", "`": "`", '"': '"'}
# One pipe (or two: "check || tee out" loses a result as well) and the command after it, also on the next line.
PIPE = re.compile(r"(\|\|?)&?[\s\\]*((?:\\\n|&(?!&)|[^|;&\n])*)")
TEE = re.compile(r"(?:^|[\s/\"'(])tee\b")
CAT = re.compile(r"(?:^|[\s/\"'(])cat\b")
SEVERAL = re.compile(r"[({]|(?:while|until|for|if|case|select)(?![\w-])")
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


def without_quoted_signs(script):
    """The script without comments and here-texts, and with "_" for each sign or line end that stands in quotes."""
    result, place, ends = "", 0, [""]  # ends: what closes each script or quoted text that we are in
    script = HERE_TEXT.sub(r"\1", script)
    while place < len(script):
        quoted = ends[-1] == '"'
        piece = (IN_QUOTES if quoted else IN_SCRIPT).match(script, place)[0]
        place += len(piece)
        if piece == ends[-1]:
            ends.pop()
        elif piece in OPENS and not (quoted and piece == "("):
            ends.append(OPENS[piece])
        elif piece[0] == "#" and len(piece) > 1:
            continue
        elif quoted or len(piece) > 1 and piece != "\\\n":
            piece = re.sub(r"[|;&<>\n]", "_", piece)
        result += piece
    return result if ends == [""] else script  # brackets or quotes that we cannot follow: judge all of it


def loses_a_result(script):
    second = [one or other for one, other in SHELL_TEXT.findall(script)]
    second += [text for line, _, _, text in HERE_TEXT.findall(script) if re.search(r"sh\b", line)]
    if any(loses_a_result(text) for text in second):
        return True
    script = without_quoted_signs(script)
    pipefail = PIPEFAIL.search(script)
    unsafe = script[:pipefail.start()] if pipefail else script
    return bool(PIPEFAIL_OFF.search(script)) or any(
        TEE.search(command)
        or pipe == "|" and (CAT.search(command) or SEVERAL.match(command) or TO_FILE.search(command))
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
            problems.append(f"{name}: job '{job_name}' pipes into tee, cat, a loop, a group or a file without 'set -o "
                            "pipefail' before it, or switches pipefail off, so a failure would be lost")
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
