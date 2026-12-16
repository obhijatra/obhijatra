#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Offline licence-notice check for Obhijatra's own files (spike S-15-4; ADR-15 D11 item 5).

Plain English: reads the files that a pull request adds or changes, and FAILS if one of them holds
- a licence tag (`SPDX-License-Identifier`, in any letter case) whose licence licensing/policy.yaml
  does not allow, for example a GPL, LGPL, AGPL or MPL identifier;
- a licence notice, or a piece of licence text, of a refused kind (the GPL family, MPL, EPL, EUPL,
  CDDL, OSL, CC BY-SA/NC/ND, SSPL, BUSL, FSL, RSAL, Elastic, JSON, Commons Clause, Sustainable Use,
  MS-RL). It looks for distinctive phrases, even when they run over several comment lines or are
  quoted with '>'. In code and configuration files (not documents) it also catches short notices
  that use a licence's abbreviation: "licensed under" or "GNU" followed by a GPL-family, MPL, EPL,
  EUPL, CDDL, SSPL or BUSL abbreviation, such an abbreviation followed by "licensed", a JSDoc
  licence tag naming one, or a comment line that holds nothing but one (with its version);
- a copyright line, or an author tag, that names anyone other than Aninda Studio (GRU953), with or
  without a year, unless PROVENANCE.csv records where that file came from;
- a file it cannot read: larger than 50 MB, or a folder or submodule, unless PROVENANCE.csv lists it.

It runs on GitHub's machines only and sends nothing anywhere. It cannot see copied code that has
no notice at all: that needs a snippet matcher (see licensing/snippet-matcher.yaml). Known gaps are
listed in docs/spikes/S-15-4.md.
"""

import argparse
import bisect
import codecs
import csv
import fnmatch
import os
import pathlib
import re
import sys

OWN_EXPRESSION = "PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial"
MAX_BYTES = 50_000_000

# Files and folders the check skips, with the reason. LICENSE.md is checked byte for byte by
# tools/ci/check_licence_text.py (a required check). licensing/policy.yaml and everything under
# tools/ are protected paths (.github/CODEOWNERS). Root NOTICE and THIRD-PARTY-NOTICES files are
# NOT protected paths yet; they are where licensing/policy.yaml (section 6) says notices belong.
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
NOTICE_FILE = re.compile(r"^(NOTICE|THIRD-PARTY-NOTICES)(\.md|\.txt)?$")

DOCUMENT_SUFFIXES = {".md", ".txt", ".csv", ".json", ".svg", ".png", ".webp", ".jpg", ".jpeg"}
FONT_SUFFIXES = {".ttf", ".otf", ".woff", ".woff2"}

# Distinctive phrases of refused licences. They are matched on "flattened" text: comment marks
# removed, lines joined, spaces collapsed, lower case. Each entry: (rule, kind, pattern, where),
# where "all" means every file and "code" means every file except documents (DOCUMENT_SUFFIXES),
# because the short forms (an abbreviation after "licensed under") also appear in prose about licences.
# Words are joined with \s rather than a space so that this file never matches its own patterns.
GPL = "GPL family (GPL, LGPL, AGPL): refused"
MPL = "MPL: needs the owner's approval and is never pasted into Obhijatra files"
GPL_ABBREV = r"(?:a|l)?gpl(?:v?[0-9]|\b)"
REFUSED_ABBREV = r"(?:(?:a|l)?gpl|mpl|epl|eupl|cddl|sspl|busl)(?:v?[0-9]|\b)"
UNDER = r"(?:licen[cs]ed|released|distributed|available|provided)\s(?:only\s)?under\s(?:the\s)?(?:terms\sof\s(?:the\s)?)?"
TEXT_RULES = [
    ("gnu-licence-name", GPL, r"gnu\s(?:affero\s|lesser\s|library\s)?general\spublic\slicen[cs]e", "all"),
    ("or-later-notice", GPL,
     r"version\s[123](?:\.[0-9])?\sof\sthe\slicen[cs]e,?\sor\s\(?at\syour\soption\)?\sany\slater\sversion", "all"),
    ("free-software-notice", GPL,
     r"this\s(?:program|library|file)\sis\sfree\ssoftware[;:,]?\syou\scan\sredistribute\sit\sand/or\smodify\sit",
     "all"),
    ("gpl-preamble", GPL, r"designed\sto\stake\saway\syour\sfreedom\sto\sshare\sand\schange", "all"),
    ("agpl-network-clause", GPL, r"interacting\swith\sit\sremotely\sthrough\sa\scomputer\snetwork", "all"),
    ("gnu-licence-url", GPL, r"gnu\.org/(?:licenses/(?:old-licenses/)?(?:a|l)?gpl|copyleft/(?:a|l)?gpl)", "all"),
    ("gpl-short-notice", GPL, UNDER + r"(?:gnu\s)?" + GPL_ABBREV, "code"),
    ("gnu-gpl-abbreviation", GPL, r"\bgnu\s" + GPL_ABBREV, "code"),
    ("abbreviation-licensed", GPL,
     r"\b(?:a|l)?gpl(?:[-\s]?v?[0-9](?:\.[0-9])*)?(?:[-\s]or[-\s]later|[-\s]only|\+)?[-\s]licen[cs]ed\b", "code"),
    ("licence-tag-refused", "refused or review licence named in a @license tag",
     r"@licen[cs]e\s(?:the\s)?(?:gnu\s)?" + REFUSED_ABBREV, "all"),
    ("mpl-name", MPL, r"mozilla\spublic\slicen[cs]e", "all"),
    ("mpl-notice", MPL, r"if\sa\scopy\sof\sthe\smpl\swas\snot\sdistributed\swith\sthis\sfile|mozilla\.org/mpl/", "all"),
    ("short-notice-other", "MPL, EPL, EUPL, CDDL, SSPL or BUSL: refused or needs the owner's approval",
     UNDER + r"(?:mpl|epl|eupl|cddl|sspl|busl)(?:v?[0-9]|\b)", "code"),
    ("epl", "EPL: refused", r"eclipse\spublic\slicen[cs]e|eclipse\.org/legal/epl", "all"),
    ("eupl", "EUPL: refused", r"european\sunion\spublic\slicen[cs]e", "all"),
    ("cddl", "CDDL: refused", r"common\sdevelopment\sand\sdistribution\slicen[cs]e", "all"),
    ("osl", "OSL: refused", r"open\ssoftware\slicen[cs]e,?\s(?:version\s|v\.?\s?)?[123]\.[0-9]", "all"),
    ("cc-by-sa-nc-nd", "Creative Commons BY-SA, BY-NC or BY-ND: refused",
     r"creative\s?commons\sattribution[-\s](?:non-?commercial|share-?alike|no-?derivatives|no-?derivs)"
     r"|creativecommons\.org/licenses/by-(?:nc|sa|nd)", "all"),
    ("sspl", "SSPL: refused", r"server\sside\spublic\slicen[cs]e", "all"),
    ("busl", "BUSL: refused", r"business\ssource\slicen[cs]e", "all"),
    ("fsl", "FSL: refused", r"functional\ssource\slicen[cs]e", "all"),
    ("rsal", "RSAL: refused", r"redis\ssource\savailable\slicen[cs]e", "all"),
    ("elastic", "Elastic (source-available): refused", r"elastic\slicen[cs]e,?\s(?:version\s|v)?2", "all"),
    ("json-licence", "JSON licence: refused", r"shall\sbe\sused\sfor\sgood,?\snot\sevil", "all"),
    ("commons-clause", "Commons Clause: refused", r"commons\sclause\"?\slicen[cs]e\scondition", "all"),
    ("sustainable-use", "Sustainable Use (source-available): refused", r"sustainable\suse\slicen[cs]e", "all"),
    ("ms-rl", "MS-RL: refused unless the owner grants an exception", r"microsoft\sreciprocal\slicen[cs]e", "all"),
]
COMPILED_RULES = [(rule, kind, re.compile(pattern), where) for rule, kind, pattern, where in TEXT_RULES]

# A comment line (in code, not documents) that holds nothing but a refused licence's abbreviation,
# perhaps with "License:" before it and a version after it.
BARE_LICENCE_LINE = re.compile(
    r"^(?:@?licen[cs]e[ds]?(?:\sunder)?:?\s)?(?:the\s)?(?:gnu\s)?(?:(?:a|l)?gpl|mpl|epl|eupl|cddl|sspl|busl)"
    r"(?:[-\s]?v?[0-9](?:\.[0-9])*)?(?:[-\s]?(?:or[-\s]later|only)|\+)?(?:\slicen[cs]e[ds]?)?\.?$")

# The tag must be followed by a licence name (a letter or an opening bracket).
SPDX_TAG = re.compile(r"(?i)SPDX-License-Identifier:[ \t]*([A-Za-z(][^\r\n]*)")
# What may follow the licence expression on the same line: comment ends, quotes, commas,
# semicolons, closing brackets, escaped line ends (\n) and closing XML tags.
SPDX_END = re.compile(r"(?:\s|\\[nrt]|\*/|-->|#\}|</[A-Za-z][\w:.-]*>|[\"'`,;)\]}])+$")
SPDX_TOKEN = re.compile(r"[A-Za-z0-9.+:-]+")
OWN_TOKENS = SPDX_TOKEN.findall(OWN_EXPRESSION)
SPDX_FILE_COPYRIGHT = re.compile(r"(?i)SPDX-FileCopyrightText:[ \t]*([A-Za-z0-9(©][^\r\n]*)")
COPYRIGHT_YEAR = re.compile(r"(?i)(?:\bcopyright\b\s*(?:\(c\)|©)?|\(c\)|©)\s*(?:19|20)[0-9]{2}\b")
# A comment line that starts with "Copyright" or "©" and then a name, with no year.
COPYRIGHT_START = re.compile(r"^(?:(?i:copyright)\b\s*(?:\((?i:c)\)|©)?|©)\s*:?\s*(?P<rest>[A-Z0-9].*)$")
COPYRIGHT_PROSE = {"notice", "notices", "law", "laws", "holder", "holders", "line", "lines", "statement",
                   "statements", "owner", "owners", "ownership", "information", "act", "infringement",
                   "protection", "licence", "licences", "license", "licenses", "header", "headers", "text",
                   "texts", "and", "or", "of", "for", "policy", "rules", "check", "checks", "year", "years",
                   "date", "dates", "terms", "status"}
RIGHTS_RESERVED = re.compile(r"(?i)\ball\s+rights\s+reserved\b")
AUTHOR_TAG = re.compile(r"(?i)@a(?:uthor)\b[ \t:]*(?P<who>.*)$")  # written so it never matches itself
OWN_HOLDER = re.compile(r"(?i)aninda\s+studio\s+\(gru953\)")
HOLDER_NOISE = re.compile(r"(?i)spdx-filecopyrighttext:?|\bcopyright\b|\(c\)|©|\ball\s+rights\s+reserved\b"
                          r"|\b(?:19|20)[0-9]{2}\b|\\[nrt]")
COMMENT_LEAD = re.compile(r"^(?:\s*(?://+|/\*+|\*+/?|#+|--+|;+|%+|<!--|\"\"\"|'''|!|\||>+))+")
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
        import yaml  # only needed here, so the other tools can import this module without PyYAML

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


def is_document(path):
    return pathlib.PurePosixPath(path).suffix.lower() in DOCUMENT_SUFFIXES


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
    expression += ")" * max(0, expression.count("(") - expression.count(")"))
    tokens = SPDX_TOKEN.findall(expression)
    if tokens == OWN_TOKENS:
        return []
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


def names_someone_else(holder_text):
    """True if the text names anyone besides Aninda Studio (GRU953), once the copyright sign, years
    and the reserved-rights phrase are taken away. The text is cut at the first ';' or '. '."""
    holder_text = re.split(r";|\.\s", holder_text, maxsplit=1)[0]
    rest = HOLDER_NOISE.sub(" ", OWN_HOLDER.sub(" ", holder_text))
    return re.search(r"[A-Za-z]", rest) is not None


def inside_string(before, text):
    """If the statement sits inside a quoted string in code (a quote mark comes before it on the
    line), returns only the part up to the closing quote, so that the code after it is not read
    as part of the holder's name."""
    for quote in "\"'`":
        if quote in before and quote in text:
            text = text[:text.index(quote)]
    return text


def copyright_holder(line, stripped, code):
    """Returns the copyright text of a line that holds a copyright statement, else None. The
    reserved-rights phrase on its own counts only in code: documents may mention it in prose."""
    spdx = SPDX_FILE_COPYRIGHT.search(line)
    if spdx:
        return inside_string(line[:spdx.start()], spdx.group(1))
    year = COPYRIGHT_YEAR.search(stripped)
    if year:
        return inside_string(stripped[:year.start()], stripped[year.start():])
    start = COPYRIGHT_START.match(stripped)
    if start:
        first = re.match(r"[A-Za-z]+", start.group("rest"))
        if not first or first.group(0).lower() not in COPYRIGHT_PROSE:
            return stripped
    if code and RIGHTS_RESERVED.search(stripped):
        return stripped
    return None


def check_text(path, text, policy, provenance):
    """All findings for one file. `path` is relative to the repository root, with '/' separators."""
    findings = []
    code = not is_document(path)
    for number, line in enumerate(text.splitlines(), start=1):
        for match in SPDX_TAG.finditer(line):
            findings += check_spdx(path, number, match.group(1), policy)
        stripped = strip_comment(line)
        if code and COMMENT_LEAD.match(line) and BARE_LICENCE_LINE.match(" ".join(stripped.lower().split())):
            findings.append(Finding(path, number, "bare-licence-line",
                                    f"a comment that names a refused licence: '{stripped[:80]}'"))
        if path in provenance:
            continue
        holder_text = copyright_holder(line, stripped, code)
        if holder_text is not None and names_someone_else(holder_text):
            findings.append(Finding(
                path, number, "foreign-copyright",
                f"copyright line for someone else ('{holder_text.strip()[:80]}'); if this file really comes "
                "from elsewhere, record it in PROVENANCE.csv, otherwise remove the copied text"))
        author = AUTHOR_TAG.search(stripped)
        if author and names_someone_else(author.group("who")):
            findings.append(Finding(
                path, number, "foreign-author",
                f"author tag for someone else ('{author.group('who').strip()[:80]}'); record the file in "
                "PROVENANCE.csv if it comes from elsewhere, otherwise remove the tag"))
    flat, starts = flatten(text)
    for rule, kind, pattern, where in COMPILED_RULES:
        if where == "code" and not code:
            continue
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


def decode(data):
    """Returns the text of a file, or None if it is binary. Handles UTF-8, and UTF-16 and UTF-32
    with or without a byte-order mark (UTF-16 text is full of zero bytes, so it looks binary)."""
    if data.startswith((codecs.BOM_UTF32_LE, codecs.BOM_UTF32_BE)):
        return data.decode("utf-32", errors="replace")
    if data.startswith((codecs.BOM_UTF16_LE, codecs.BOM_UTF16_BE)):
        return data.decode("utf-16", errors="replace")
    head = data[:8192]
    if b"\0" not in head:
        return data.decode("utf-8", errors="replace")
    half = max(1, len(head) // 2)
    even, odd = head[0::2].count(0), head[1::2].count(0)
    if odd > 0.9 * half and even < 0.1 * half:
        return data.decode("utf-16-le", errors="replace")
    if even > 0.9 * half and odd < 0.1 * half:
        return data.decode("utf-16-be", errors="replace")
    return None


def read_file(root, path):
    """Returns (text, None, None), (None, reason it was skipped, None) or (None, None, problem)."""
    full = root / path
    if full.is_symlink():
        return None, "symbolic link (it holds only the name of another file)", None
    if full.is_dir():
        return None, None, "a folder or submodule: outside code that this check cannot read"
    if not full.is_file():
        return None, "not in the working copy (deleted)", None
    if full.stat().st_size > MAX_BYTES:
        return None, None, f"larger than {MAX_BYTES} bytes, too large to check"
    text = decode(full.read_bytes())
    if text is None:
        return None, "binary file", None
    return text, None, None


def read_list(path):
    data = pathlib.Path(path).read_bytes().decode("utf-8")
    separator = "\0" if "\0" in data else "\n"
    return [item.strip() for item in data.split(separator) if item.strip()]


def run(root, paths, policy, provenance):
    findings, skipped, checked = [], [], 0
    for path in paths:
        path = path.replace(os.sep, "/")
        reason = exemption(path)
        if reason is not None:
            skipped.append((path, reason))
            continue
        text, reason, problem = read_file(root, path)
        if problem is not None:
            if path in provenance:
                skipped.append((path, f"{problem}; recorded in PROVENANCE.csv"))
            else:
                findings.append(Finding(path, 0, "unreadable",
                                        f"{problem}; record it in PROVENANCE.csv or remove it"))
            continue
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
