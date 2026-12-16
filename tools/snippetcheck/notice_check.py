#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Offline licence-notice check for Obhijatra's own files (spike S-15-4; ADR-15 D11 item 5).

Plain English: reads the files that a pull request adds or changes, and FAILS if one of them holds
- a licence tag (`SPDX-License-Identifier`) whose licence licensing/policy.yaml does not allow,
  for example a GPL, LGPL, AGPL or MPL identifier;
- a licence notice, or a piece of licence text, of a refused kind (the GPL family, MPL, EPL, EUPL,
  CDDL, OSL, CC BY-SA/NC/ND, SSPL, BUSL, FSL, RSAL, Elastic, JSON, Commons Clause, Sustainable Use,
  MS-RL). It looks for distinctive phrases, even when they run over several comment lines;
- a copyright line that names anyone other than Aninda Studio (GRU953), unless PROVENANCE.csv
  records where that file came from.

It runs on GitHub's machines only and sends nothing anywhere. It cannot see copied code that has
no notice at all: that needs a snippet matcher (see licensing/snippet-matcher.yaml).
"""

import argparse
import bisect
import csv
import fnmatch
import os
import pathlib
import re
import sys

import yaml

OWN_EXPRESSION = "PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial"
OWN_HOLDER = "aninda studio (gru953)"
MAX_BYTES = 1_000_000

# Files and folders the check skips, with the reason. Every entry is a protected path
# (.github/CODEOWNERS), so adding one needs the owner's written yes.
EXEMPT_FILES = {
    "LICENSE.md": "Obhijatra's own licence text; tools/ci/check_licence_text.py checks it byte for byte",
    "licensing/policy.yaml": "the licence policy itself names the refused licences",
    "tools/licencegate/licence_aliases.json": "the licence gate's table of licence names",
    "tools/licencegate/test_licencegate.py": "the licence gate's tests use licence names and links as test data",
}
EXEMPT_PREFIXES = {
    "tools/licencegate/fixtures/": "made-up libraries that the licence gate's seeded traps use",
    "tools/snippetcheck/traps/": "this check's own seeded traps",
}
# Licence and notice texts may be pasted only into these files (licensing/policy.yaml, section 6).
NOTICE_FILE = re.compile(r"^(NOTICE|THIRD-PARTY-NOTICES)(\.[A-Za-z]+)?$")

DOCUMENT_SUFFIXES = {".md", ".txt", ".csv", ".json", ".svg", ".png", ".webp", ".jpg", ".jpeg"}
FONT_SUFFIXES = {".ttf", ".otf", ".woff", ".woff2"}

# Distinctive phrases of refused licences. They are matched on "flattened" text: comment marks
# removed, lines joined, spaces collapsed, lower case. Each entry: (rule, kind, pattern). Words are
# joined with \s rather than a space so that this file never matches its own patterns.
GPL = "GPL family (GPL, LGPL, AGPL): refused"
TEXT_RULES = [
    ("gnu-licence-name", GPL, r"gnu\s(?:affero\s|lesser\s|library\s)?general\spublic\slicen[cs]e"),
    ("or-later-notice", GPL,
     r"version\s[123](?:\.[0-9])?\sof\sthe\slicen[cs]e,?\sor\s\(?at\syour\soption\)?\sany\slater\sversion"),
    ("free-software-notice", GPL,
     r"this\s(?:program|library|file)\sis\sfree\ssoftware[;:,]?\syou\scan\sredistribute\sit\sand/or\smodify\sit"),
    ("gpl-preamble", GPL, r"designed\sto\stake\saway\syour\sfreedom\sto\sshare\sand\schange"),
    ("agpl-network-clause", GPL, r"interacting\swith\sit\sremotely\sthrough\sa\scomputer\snetwork"),
    ("gnu-licence-url", GPL, r"gnu\.org/licenses/(?:old-licenses/)?(?:a|l)?gpl"),
    ("mpl-name", "MPL: needs the owner's approval and is never pasted into Obhijatra files",
     r"mozilla\spublic\slicen[cs]e"),
    ("mpl-notice", "MPL: needs the owner's approval and is never pasted into Obhijatra files",
     r"if\sa\scopy\sof\sthe\smpl\swas\snot\sdistributed\swith\sthis\sfile|mozilla\.org/mpl/"),
    ("epl", "EPL: refused", r"eclipse\spublic\slicen[cs]e|eclipse\.org/legal/epl"),
    ("eupl", "EUPL: refused", r"european\sunion\spublic\slicen[cs]e"),
    ("cddl", "CDDL: refused", r"common\sdevelopment\sand\sdistribution\slicen[cs]e"),
    ("osl", "OSL: refused", r"open\ssoftware\slicen[cs]e,?\s(?:version\s|v\.?\s?)?[123]\.[0-9]"),
    ("cc-by-sa-nc-nd", "Creative Commons BY-SA, BY-NC or BY-ND: refused",
     r"creative\s?commons\sattribution[-\s](?:non-?commercial|share-?alike|no-?derivatives|no-?derivs)"
     r"|creativecommons\.org/licenses/by-(?:nc|sa|nd)"),
    ("sspl", "SSPL: refused", r"server\sside\spublic\slicen[cs]e"),
    ("busl", "BUSL: refused", r"business\ssource\slicen[cs]e"),
    ("fsl", "FSL: refused", r"functional\ssource\slicen[cs]e"),
    ("rsal", "RSAL: refused", r"redis\ssource\savailable\slicen[cs]e"),
    ("elastic", "Elastic (source-available): refused", r"elastic\slicen[cs]e,?\s(?:version\s|v)?2"),
    ("json-licence", "JSON licence: refused", r"shall\sbe\sused\sfor\sgood,?\snot\sevil"),
    ("commons-clause", "Commons Clause: refused", r"commons\sclause\"?\slicen[cs]e\scondition"),
    ("sustainable-use", "Sustainable Use (source-available): refused", r"sustainable\suse\slicen[cs]e"),
    ("ms-rl", "MS-RL: refused unless the owner grants an exception", r"microsoft\sreciprocal\slicen[cs]e"),
]
COMPILED_RULES = [(rule, kind, re.compile(pattern)) for rule, kind, pattern in TEXT_RULES]

# The tag must be followed by a licence name (a letter or an opening bracket).
SPDX_TAG = re.compile(r"SPDX-License-Identifier:[ \t]*([A-Za-z(][^\r\n]*)")
SPDX_END = re.compile(r"\s*(?:\*/|-->|#\}|\"\"\"|'''|\"\s*,?|')\s*$")
SPDX_TOKEN = re.compile(r"[A-Za-z0-9.+:-]+")
SPDX_FILE_COPYRIGHT = re.compile(r"SPDX-FileCopyrightText:[ \t]*([A-Za-z0-9(©][^\r\n]*)")
COPYRIGHT_LINE = re.compile(r"(?i)(?:\bcopyright\b\s*(?:\(c\)|©)?|\(c\)|©)\s*(?:19|20)[0-9]{2}\b")
COMMENT_LEAD = re.compile(r"^(?:\s*(?://+|/\*+|\*+/?|#+|--+|;+|%+|<!--|\"\"\"|'''|!|\|))+")
COMMENT_TAIL = re.compile(r"(?:\*+/|-->)\s*$")


class Policy:
    """The parts of licensing/policy.yaml that apply to file headers."""

    def __init__(self, document):
        lists = document["lists"]
        self.allowed = set(lists["allow"]["licences"]) | set(lists["owner_list"]["licences"])
        self.fonts_only = set(lists["allow"].get("fonts_only") or [])
        self.documents_only = set(lists["owner_list"].get("documents_images_data_only") or [])
        self.review_b = {item["id"] for item in lists["review_b"]["licences"]}
        self.deny = list(lists["deny"]["licences"])

    @classmethod
    def load(cls, path):
        with open(path, encoding="utf-8") as handle:
            return cls(yaml.safe_load(handle))

    def judge(self, licence, suffix):
        """Returns None if the licence may appear in a file with this suffix, else the reason."""
        bare = licence[:-1] if licence.endswith("+") else licence
        if bare in self.allowed:
            return None
        if bare in self.documents_only:
            return None if suffix in DOCUMENT_SUFFIXES else f"{bare} is for documents, images and data only, never code"
        if bare in self.fonts_only:
            return None if suffix in FONT_SUFFIXES else f"{bare} is for bundled fonts only"
        if any(fnmatch.fnmatchcase(bare, pattern) for pattern in self.deny):
            return f"{bare} is refused (licensing/policy.yaml, deny list)"
        if bare in self.review_b:
            return f"{bare} needs the owner's approval (review_b) and is never pasted into Obhijatra files"
        return f"{bare} is not on the allow list in licensing/policy.yaml"


class Finding:
    def __init__(self, path, line, rule, message):
        self.path, self.line, self.rule, self.message = path, line, rule, message

    def __str__(self):
        return f"{self.path}:{self.line}: [{self.rule}] {self.message}"


def exemption(path):
    """Returns the reason a path is skipped, or None."""
    if path in EXEMPT_FILES:
        return EXEMPT_FILES[path]
    for prefix, reason in EXEMPT_PREFIXES.items():
        if path.startswith(prefix):
            return reason
    if NOTICE_FILE.match(path):
        return "licence and notice texts belong here (licensing/policy.yaml, section 6)"
    return None


def strip_comment(line):
    line = COMMENT_LEAD.sub("", line)
    return COMMENT_TAIL.sub("", line).strip()


def flatten(text):
    """Joins comment-stripped lines into one lower-case string; returns it with line start offsets."""
    parts, starts, offset = [], [], 0
    for line in text.splitlines():
        piece = " ".join(strip_comment(line).lower().split())
        starts.append(offset)
        parts.append(piece)
        offset += len(piece) + 1
    return " ".join(parts), starts


def line_of(starts, offset):
    return bisect.bisect_right(starts, offset)


def check_spdx(path, lineno, expression, policy):
    expression = SPDX_END.sub("", expression).strip()
    if " ".join(expression.split()) == OWN_EXPRESSION:
        return []
    tokens = SPDX_TOKEN.findall(expression)
    words = {token.upper() for token in tokens}
    if "WITH" in words:
        return [Finding(path, lineno, "spdx-with",
                        f"licence tag '{expression}' has a WITH exception, which needs a reviewed record (review_a)")]
    if "PolyForm-Noncommercial-1.0.0" in tokens or "LicenseRef-Obhijatra-Commercial" in tokens:
        return [Finding(path, lineno, "spdx-own",
                        f"Obhijatra's own files use exactly '{OWN_EXPRESSION}', not '{expression}'")]
    findings = []
    suffix = pathlib.PurePosixPath(path).suffix.lower()
    for token in tokens:
        if token.upper() in ("AND", "OR"):
            continue
        reason = policy.judge(token, suffix)
        if reason:
            findings.append(Finding(path, lineno, "spdx-licence", f"licence tag '{expression}': {reason}"))
    return findings


def check_text(path, text, policy, provenance):
    """All findings for one file. `path` is relative to the repository root, with '/' separators."""
    findings = []
    lines = text.splitlines()
    for number, line in enumerate(lines, start=1):
        for match in SPDX_TAG.finditer(line):
            findings += check_spdx(path, number, match.group(1), policy)
        if path in provenance:
            continue
        holder_text = None
        spdx_copyright = SPDX_FILE_COPYRIGHT.search(line)
        if spdx_copyright:
            holder_text = spdx_copyright.group(1)
        elif COPYRIGHT_LINE.search(line):
            holder_text = strip_comment(line)
        if holder_text is not None and OWN_HOLDER not in holder_text.lower():
            findings.append(Finding(
                path, number, "foreign-copyright",
                f"copyright line for someone else ('{holder_text.strip()[:80]}'); if this file really comes "
                "from elsewhere, record it in PROVENANCE.csv, otherwise remove the copied text"))
    flat, starts = flatten(text)
    for rule, kind, pattern in COMPILED_RULES:
        match = pattern.search(flat)
        if match:
            findings.append(Finding(path, line_of(starts, match.start()), rule,
                                    f"{kind}: found '{match.group(0)}'"))
    return findings


def read_provenance(path):
    if not path or not os.path.exists(path):
        return set()
    with open(path, encoding="utf-8", newline="") as handle:
        return {row["path"].strip() for row in csv.DictReader(handle) if row.get("path")}


def read_file(root, path):
    """Returns (text, None) or (None, reason it was skipped)."""
    full = root / path
    if full.is_symlink():
        return None, "symbolic link"
    if not full.is_file():
        return None, "not a regular file (deleted or a folder)"
    data = full.read_bytes()
    if len(data) > MAX_BYTES:
        return None, f"larger than {MAX_BYTES} bytes"
    if b"\0" in data[:8192]:
        return None, "binary file"
    return data.decode("utf-8", errors="replace"), None


def read_list(path):
    data = pathlib.Path(path).read_bytes().decode("utf-8")
    separator = "\0" if "\0" in data else "\n"
    return [item.strip() for item in data.split(separator) if item.strip()]


def run(root, paths, policy, provenance):
    findings, skipped, checked = [], [], 0
    for path in paths:
        path = path.replace(os.sep, "/")
        reason = exemption(path)
        if reason is None:
            text, reason = read_file(root, path)
        if reason is not None:
            skipped.append((path, reason))
            continue
        checked += 1
        findings += check_text(path, text, policy, provenance)
    return findings, skipped, checked


def summary_markdown(findings, skipped, checked):
    lines = ["### Licence notices in changed files (offline check, S-15-4)", "",
             f"Checked {checked} files; skipped {len(skipped)}. "
             + ("**No refused licence notice, licence text or foreign copyright line found.**" if not findings
                else f"**{len(findings)} problems found.**"), ""]
    if findings:
        lines += ["| File | Line | Rule | Problem |", "|---|---|---|---|"]
        for item in findings:
            message = item.message.replace("|", "\\|")
            lines.append(f"| `{item.path}` | {item.line} | {item.rule} | {message} |")
        lines.append("")
    lines.append("This check only sees text that names a licence or a copyright holder. "
                 "Copied code without any notice needs a snippet matcher (licensing/snippet-matcher.yaml).")
    return "\n".join(lines) + "\n"


def main(argv=None):
    parser = argparse.ArgumentParser(description="Offline licence-notice check for Obhijatra's own files")
    parser.add_argument("paths", nargs="*", help="files to check, relative to --root")
    parser.add_argument("--files-from", help="file with one path per line, or NUL-separated (git -z)")
    parser.add_argument("--root", default=".", help="repository root (default: current folder)")
    parser.add_argument("--policy", default=None, help="licence policy (default: <root>/licensing/policy.yaml)")
    parser.add_argument("--provenance", default=None, help="provenance list (default: <root>/PROVENANCE.csv)")
    parser.add_argument("--summary", help="append a Markdown report here (for example $GITHUB_STEP_SUMMARY)")
    args = parser.parse_args(argv)
    root = pathlib.Path(args.root)
    paths = list(args.paths)
    if args.files_from:
        paths += read_list(args.files_from)
    policy = Policy.load(args.policy or root / "licensing" / "policy.yaml")
    provenance = read_provenance(args.provenance or root / "PROVENANCE.csv")
    findings, skipped, checked = run(root, paths, policy, provenance)
    for path, reason in skipped:
        print(f"skipped {path}: {reason}")
    for item in findings:
        print(item)
    print(f"Checked {checked} files, skipped {len(skipped)}: "
          + ("no problems." if not findings else f"{len(findings)} problems."))
    if args.summary:
        with open(args.summary, "a", encoding="utf-8") as handle:
            handle.write(summary_markdown(findings, skipped, checked))
    return 1 if findings else 0


if __name__ == "__main__":
    sys.exit(main())
