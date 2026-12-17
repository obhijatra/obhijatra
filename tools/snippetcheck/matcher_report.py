#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Judges the results of the online snippet matcher (SCANOSS JSON results; spike S-15-4).

Plain English: SCANOSS answers, for each file it was asked about, either "no match" or a match
against known open-source code: the whole file ("file") or part of it ("snippet"), with the
lines, the project it matched (its package URL) and that project's licences. This script FAILS
(exit status 1) on every file or snippet match, whatever the licence, because copied code needs a
person to look at it: even permissively licensed code must keep its notice. Matches against
Obhijatra's own public repository are ignored. Exit status 2 means the results file is missing or
not in the expected form, or (with --wfp) that it holds fewer files than were fingerprinted and
sent, so that a missing answer is never read as "no match". It reads files and sends nothing anywhere.
"""

import argparse
import json
import sys

OWN_PURL_PREFIXES = ("pkg:github/obhijatra/",)


def matches(results):
    """Yields (path, match) for every file or snippet match that is not Obhijatra's own code."""
    for path, entries in sorted(results.items()):
        for entry in entries if isinstance(entries, list) else []:
            if not isinstance(entry, dict) or entry.get("id") not in ("file", "snippet"):
                continue
            purls = entry.get("purl") or []
            if purls and all(str(purl).startswith(OWN_PURL_PREFIXES) for purl in purls):
                continue
            yield path, entry


def fingerprinted(wfp_path):
    """Number of files in a SCANOSS fingerprint file (one 'file=' line per file sent)."""
    with open(wfp_path, encoding="utf-8", errors="replace") as handle:
        return sum(1 for line in handle if line.startswith("file="))


def describe(path, entry):
    licences = sorted({item.get("name", "?") for item in entry.get("licenses") or [] if isinstance(item, dict)})
    purls = ", ".join(entry.get("purl") or []) or "unknown project"
    return (f"{path}: {entry.get('id')} match, our lines {entry.get('lines', '?')} = their lines "
            f"{entry.get('oss_lines', '?')} ({entry.get('matched', '?')}) in {purls}; "
            f"licences: {', '.join(licences) or 'none reported'}; {entry.get('url', '')}")


def main(argv=None):
    parser = argparse.ArgumentParser(description="Fail on SCANOSS file or snippet matches")
    parser.add_argument("results", help="SCANOSS JSON results file")
    parser.add_argument("--wfp", help="the fingerprint file the client sent (scanoss-py --wfp-output)")
    parser.add_argument("--summary", help="append a Markdown report here (for example $GITHUB_STEP_SUMMARY)")
    args = parser.parse_args(argv)
    try:
        with open(args.results, encoding="utf-8") as handle:
            results = json.load(handle)
    except (OSError, ValueError) as error:
        print(f"Cannot read the matcher's results ({error}).")
        return 2
    if not isinstance(results, dict):
        print("The matcher's results are not a JSON object of file names.")
        return 2
    if args.wfp:
        try:
            sent = fingerprinted(args.wfp)
        except OSError as error:
            print(f"Cannot read the fingerprint file ({error}).")
            return 2
        print(f"{sent} files fingerprinted and sent; results for {len(results)} files.")
        if len(results) < sent:
            print(f"The matcher answered for only {len(results)} of the {sent} files sent; "
                  "a missing answer is not a pass.")
            return 2
    found = [describe(path, entry) for path, entry in matches(results)]
    for line in found:
        print(line)
    verdict = (f"{len(results)} files checked by the online snippet matcher: "
               + ("no match with known open-source code." if not found else f"{len(found)} matches to review."))
    print(verdict)
    if args.summary:
        with open(args.summary, "a", encoding="utf-8") as handle:
            handle.write("### Online snippet matcher (SCANOSS, S-15-4)\n\n" + verdict + "\n\n"
                         + "".join(f"- {line}\n" for line in found) + "\n")
    return 1 if found else 0


if __name__ == "__main__":
    sys.exit(main())
