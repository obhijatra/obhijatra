#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""ScanCode licence scan of Obhijatra's own files (spike S-15-4; ADR-15 D11 item 5).

Plain English: ScanCode Toolkit knows the texts and notices of thousands of licences. This script
1. "prepare": copies the files a pull request adds or changes (every file on a manual run) into a
   scan folder, skipping the same exempt files as notice_check.py, and adds copies of some of the
   seeded traps and controls from tools/snippetcheck/traps under made-up app paths;
2. "judge": reads ScanCode's JSON results and FAILS if one of our files holds an SPDX licence tag,
   or a licence text, licence notice or licence label of at least MIN_WORDS words, for a licence
   that licensing/policy.yaml refuses (the deny list, the licences that need the owner's approval
   such as MPL-2.0, and any licence ScanCode classes as copyleft, source-available, commercial,
   proprietary or restricted, for example non-commercial). It also fails if a trap is not caught,
   a control is caught, or ScanCode could not read a file.

Mere mentions of a licence's name (ScanCode calls them "references"), and shorter matches such as
"GPL 2" in a sentence that explains the rules, are counted but do not fail: Obhijatra's documents and
tools name the refused licences all the time. notice_check.py covers short notices in code.
Obhijatra's own licence (PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial) is allowed.

ScanCode runs on GitHub's machines only, as a build-only tool approved by the owner on 16 December
2026 (licensing/policy.yaml, build_only_approvals). Nothing is sent anywhere.
"""

import argparse
import fnmatch
import json
import os
import pathlib
import re
import shutil
import sys

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))

import notice_check  # noqa: E402

TRAPS = HERE / "traps"
CHANGED, TRAP_DIR = "changed", "traps"
KOTLIN = "android/app/src/main/kotlin/io/github/obhijatra/app/trap/"

# (what it proves, fixture in tools/snippetcheck/traps, path it pretends to have, expected outcome,
#  SPDX identifier that must be among the findings of a trap)
# Not here, because ScanCode 33.0.0 does not report a single sentence or paragraph taken from a long
# licence text as licence text (run 49869128318, 16 December 2026): nothing at all for agpl-fragment and
# gpl2-preamble, and only a 9-word mention of the licence's name for cc-by-sa. notice_check.py's phrase
# rules catch those three (tools/snippetcheck/traps.py).
CASES = [
    ("Pasted GPL-3.0 licence header", "gpl3-header.kt.txt", KOTLIN + "Gpl3Header.kt", "fail", "GPL-3.0"),
    ("GPL licence tag (SPDX identifier)", "spdx-gpl.kt.txt", KOTLIN + "SpdxGpl.kt", "fail", "GPL-"),
    ("Pasted MPL-2.0 notice", "mpl2-notice.kt.txt", KOTLIN + "Mpl2Notice.kt", "fail", "MPL-2.0"),
    ("LGPL-2.1 notice split over comment lines", "lgpl-notice.java.txt", KOTLIN + "LgplNotice.java", "fail",
     "LGPL-2.1"),
    ("Control: Obhijatra file that mentions licences by abbreviation", "own-file.kt.txt", KOTLIN + "Clean.kt",
     "pass", None),
    ("Control: document that names licences in plain words", "docs-prose.md.txt", "docs/licences.md", "pass",
     None),
    ("Control: document that uses short licence names in prose", "short-forms-prose.md.txt", "docs/rules.md",
     "pass", None),
    ("Control: Obhijatra's own header inside quoted strings in code", "own-header-in-strings.mjs.txt",
     "design-tokens/header.mjs", "pass", None),
]

# Obhijatra's own licence: allowed in its own files, also when ScanCode reads only part of the tag.
OWN_LICENCES = {"PolyForm-Noncommercial-1.0.0", "LicenseRef-Obhijatra-Commercial"}
# ScanCode licence categories that fall under the policy's deny list or deny categories
# (copyleft, source-available, noncommercial and other restricted, commercial, proprietary).
REFUSED_CATEGORIES = {"Copyleft", "Copyleft Limited", "Source-available", "Free Restricted", "Commercial",
                      "Proprietary Free"}
FAILING_KINDS = ("licence text", "licence notice", "licence label")
# Texts, notices and labels shorter than this many words (ScanCode "tokens") only count as mentions.
# Real notices are longer (the GPL-3.0 "How to Apply" notice is about 45 words, the MPL-2.0 one about
# 35); the short ones ("licenses (LGPL", "GPL 2/") appear in Obhijatra's own prose and tools.
MIN_WORDS = 15
# ScanCode never scans version-control files with these names (commoncode.ignore.ignores_VCS).
VCS_NAMES = {".bzr", ".bzrignore", ".git", ".gitignore", ".gitattributes", ".hg", ".hgignore", ".repo", ".svn",
             ".svnignore", ".tfignore", "vssver.scc", "CVS", ".cvsignore", "_MTN", "_darcs"}
SPDX_ID = re.compile(r"[A-Za-z0-9.+_-]+")
MAX_MENTIONS_SHOWN = 60


class Finding:
    def __init__(self, path, line, licence, kind, reason, text="", words=0):
        self.path, self.line, self.licence, self.kind, self.reason, self.text, self.words = (
            path, line, licence, kind, reason, text, words)

    def __str__(self):
        return f"{self.path}:{self.line}: {self.kind} of {self.licence}: {self.reason}"


# ---------------------------------------------------------------------------------------------------
# prepare
# ---------------------------------------------------------------------------------------------------
def skip_reason(root, path):
    """Returns why a changed file is not copied into the scan folder, or None."""
    reason = notice_check.exemption(path)
    if reason is not None:
        return reason
    if VCS_NAMES & set(path.split("/")):
        return "a version-control file that ScanCode never scans (notice_check.py still checks it)"
    full = root / path
    if full.is_symlink():
        return "symbolic link (it holds only the name of another file)"
    if full.is_dir():
        return "a folder or submodule (notice_check.py fails it unless PROVENANCE.csv lists it)"
    if not full.is_file():
        return "not in the working copy (deleted)"
    if full.stat().st_size > notice_check.MAX_BYTES:
        return "too large (notice_check.py fails it unless PROVENANCE.csv lists it)"
    if notice_check.decode(full.read_bytes()) is None:
        return "binary file"
    return None


def prepare(root, paths, out):
    """Copies the files to scan into out/changed/ and the traps into out/traps/. Returns the manifest."""
    if out.exists():
        raise SystemExit(f"{out} already exists; give an empty place for the scan folder")
    changed, skipped = [], []
    for path in sorted(set(item.replace(os.sep, "/") for item in paths)):
        reason = skip_reason(root, path)
        if reason is not None:
            skipped.append([path, reason])
            continue
        target = out / CHANGED / path
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(root / path, target)
        changed.append(path)
    for _, fixture, pretend, _, _ in CASES:
        target = out / TRAP_DIR / pretend
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(TRAPS / fixture, target)
    out.mkdir(parents=True, exist_ok=True)
    return {"changed": changed, "skipped": skipped, "traps": [case[2] for case in CASES]}


# ---------------------------------------------------------------------------------------------------
# judge
# ---------------------------------------------------------------------------------------------------
def licence_ids(spdx_expression):
    return [token for token in SPDX_ID.findall(spdx_expression or "") if token not in ("AND", "OR", "WITH")]


def refusal(policy, spdx, category, suffix):
    """Returns why a licence may not appear in one of Obhijatra's files with this suffix, or None.
    Licences that are allowed, unknown, or permissive but not on the allow list return None."""
    bare = spdx[:-1] if spdx.endswith("+") else spdx
    if bare in OWN_LICENCES or bare in policy.allowed:
        return None
    if bare in policy.documents_only:
        return None if suffix in notice_check.DOCUMENT_SUFFIXES else f"{bare} is for documents, images and data only"
    if bare in policy.fonts_only:
        return None if suffix in notice_check.FONT_SUFFIXES else f"{bare} is for bundled fonts only"
    if any(fnmatch.fnmatchcase(bare, pattern) for pattern in policy.deny):
        return f"{bare} is refused (licensing/policy.yaml, deny list)"
    if bare in policy.review_b:
        return f"{bare} needs the owner's approval (review_b) and is never pasted into Obhijatra files"
    if category in REFUSED_CATEGORIES:
        return f"ScanCode classes {bare} as '{category}', a refused kind (licensing/policy.yaml, deny categories)"
    return None


def kind_of(match, rule):
    if match.get("matcher") == "1-spdx-id":
        return "SPDX licence tag"
    if rule.get("is_license_text") or rule.get("is_from_license"):
        return "licence text"
    if rule.get("is_license_notice"):
        return "licence notice"
    if rule.get("is_license_tag"):
        return "licence label"
    if rule.get("is_license_reference"):
        return "reference"
    if rule.get("is_license_intro") or rule.get("is_license_clue"):
        return "clue"
    return "other"


def fails(match, kind):
    if kind == "SPDX licence tag":
        return True
    return kind in FAILING_KINDS and (match.get("matched_length") or 0) >= MIN_WORDS


def judge_file(entry, real_path, policy, licences, rules):
    """Returns (findings, mentions) for one file of ScanCode's results. A mention is a refused licence
    that the file only names (a reference, a clue, or a match shorter than MIN_WORDS): counted, not
    failed."""
    findings, mentions = [], []
    suffix = pathlib.PurePosixPath(real_path).suffix.lower()
    matches = []
    for detection in entry.get("license_detections") or []:
        matches += detection.get("matches") or []
    matches += entry.get("license_clues") or []
    for match in matches:
        rule = rules.get(match.get("rule_identifier"), {})
        kind = kind_of(match, rule)
        for spdx in licence_ids(match.get("license_expression_spdx")):
            reason = refusal(policy, spdx, licences.get(spdx, {}).get("category"), suffix)
            if reason is None:
                continue
            text = " ".join(str(match.get("matched_text") or "").split())[:100]
            words = match.get("matched_length") or 0
            item = Finding(real_path, match.get("start_line", 0), spdx, kind,
                           f"{reason} (ScanCode rule {match.get('rule_identifier')}, {words} words, "
                           f"score {match.get('score')}, coverage {match.get('match_coverage')}%)", text, words)
            (findings if fails(match, kind) else mentions).append(item)
    return findings, mentions


def judge(results, manifest, policy):
    """Returns (findings, mentions, trap_lines, problems). Any finding or problem fails the job."""
    licences = {}
    for item in results.get("license_references") or []:
        if item.get("spdx_license_key"):
            licences[item["spdx_license_key"]] = item
        licences.setdefault(f"LicenseRef-scancode-{item.get('key')}", item)
    rules = {item.get("identifier"): item for item in results.get("license_rule_references") or []}
    files = {entry["path"]: entry for entry in results.get("files") or [] if entry.get("type") == "file"}
    problems = []
    for header in results.get("headers") or []:
        for error in header.get("errors") or []:
            problems.append(f"ScanCode reported an error: {error}")
    for path, entry in files.items():
        for error in entry.get("scan_errors") or []:
            problems.append(f"ScanCode could not fully scan {path}: {error}")

    findings, mentions = [], []
    for path in manifest["changed"]:
        entry = files.get(f"{CHANGED}/{path}")
        if entry is None:
            problems.append(f"{path} is missing from ScanCode's results")
            continue
        found, named = judge_file(entry, path, policy, licences, rules)
        findings += found
        mentions += named

    trap_lines = []
    for proves, _, pretend, expected, licence in CASES:
        entry = files.get(f"{TRAP_DIR}/{pretend}")
        if entry is None:
            problems.append(f"trap {pretend} is missing from ScanCode's results")
            continue
        found, named = judge_file(entry, pretend, policy, licences, rules)
        outcome = "fail" if found else "pass"
        ids = sorted({item.licence for item in found})
        ok = outcome == expected and (licence is None or any(licence in spdx for spdx in ids))
        trap_lines.append(("OK  " if ok else "BAD ") + f"{proves}: expected {expected}"
                          + (f" naming {licence}" if licence else "") + f", got {outcome} {ids}")
        for item in found + named:
            trap_lines.append(f"       {'counts' if item in found else 'mention'}: line {item.line}, {item.kind} "
                              f"of {item.licence}, {item.words} words")
        if not ok:
            problems.append(f"trap check failed: {proves}")
    return findings, mentions, trap_lines, problems


def summary_markdown(manifest, findings, mentions, trap_lines, problems):
    lines = ["### Licence scan of changed files (ScanCode Toolkit 33.0.0, offline)", "",
             f"Scanned {len(manifest['changed'])} files; skipped {len(manifest['skipped'])}. "
             + ("**No refused licence text, notice or tag found.**" if not findings
                else f"**{len(findings)} refused licence texts, notices or tags found.**"), ""]
    if findings:
        lines += ["| File | Line | Licence | Kind | Why |", "|---|---|---|---|---|"]
        for item in findings:
            lines.append(f"| `{item.path}` | {item.line} | {item.licence} | {item.kind} | "
                         + item.reason.replace("|", "\\|") + " |")
        lines.append("")
    if problems:
        lines += ["**Problems:**", ""] + [f"- {problem}" for problem in problems] + [""]
    results = [line for line in trap_lines if line.startswith(("OK", "BAD"))]
    lines += [f"Seeded traps and controls: {sum(line.startswith('OK') for line in results)} of "
              f"{len(results)} as expected.", "",
              f"Mentions of refused licences by name only (listed, not failed): {len(mentions)}.", ""]
    return "\n".join(lines) + "\n"


def main(argv=None):
    parser = argparse.ArgumentParser(description="ScanCode licence scan of Obhijatra's own files")
    sub = parser.add_subparsers(dest="command", required=True)
    prep = sub.add_parser("prepare", help="copy the files to scan, and the traps, into a scan folder")
    prep.add_argument("--files-from", required=True, help="file with one path per line, or NUL-separated")
    prep.add_argument("--root", default=".", help="repository root (default: current folder)")
    prep.add_argument("--out", required=True, help="scan folder to create")
    prep.add_argument("--manifest", required=True, help="where to write the list of copied files (JSON)")
    jud = sub.add_parser("judge", help="judge ScanCode's JSON results")
    jud.add_argument("results", help="ScanCode JSON output (made with --license --license-references)")
    jud.add_argument("--manifest", required=True)
    jud.add_argument("--policy", default="licensing/policy.yaml")
    jud.add_argument("--summary", help="append a Markdown report here (for example $GITHUB_STEP_SUMMARY)")
    args = parser.parse_args(argv)

    if args.command == "prepare":
        manifest = prepare(pathlib.Path(args.root), notice_check.read_list(args.files_from), pathlib.Path(args.out))
        pathlib.Path(args.manifest).write_text(json.dumps(manifest, indent=1), encoding="utf-8")
        for path, reason in manifest["skipped"]:
            print(f"skipped {path}: {reason}")
        print(f"Copied {len(manifest['changed'])} files and {len(manifest['traps'])} traps and controls; "
              f"skipped {len(manifest['skipped'])}.")
        return 0

    results = json.loads(pathlib.Path(args.results).read_text(encoding="utf-8"))
    manifest = json.loads(pathlib.Path(args.manifest).read_text(encoding="utf-8"))
    findings, mentions, trap_lines, problems = judge(results, manifest, notice_check.Policy.load(args.policy))
    for line in trap_lines:
        print(line)
    for item in mentions[:MAX_MENTIONS_SHOWN]:
        print(f"mention (not failed): {item}")
    if len(mentions) > MAX_MENTIONS_SHOWN:
        print(f"... and {len(mentions) - MAX_MENTIONS_SHOWN} more mentions (not failed)")
    # The mentions closest to failing show how much room the MIN_WORDS threshold leaves.
    for item in sorted(mentions, key=lambda item: -item.words)[:5]:
        print(f"longest mention ({item.words} words, limit {MIN_WORDS}): {item}")
    for item in findings:
        print(f"REFUSED {item}" + (f" | text: {item.text}" if item.text else ""))
    for problem in problems:
        print(f"PROBLEM {problem}")
    print(f"Scanned {len(manifest['changed'])} files: {len(findings)} refused licence texts, notices or tags; "
          f"{len(mentions)} mentions by name only; {len(problems)} problems.")
    if args.summary:
        with open(args.summary, "a", encoding="utf-8") as handle:
            handle.write(summary_markdown(manifest, findings, mentions, trap_lines, problems))
    return 1 if findings or problems else 0


if __name__ == "__main__":
    sys.exit(main())
