#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Reproducibility check for the generated design tokens (spike S-16-1; test UI-05).

Plain English: CI builds the tokens twice into two empty folders. This script works out the
SHA-256 fingerprint of every file in both builds and in the committed copy
(design-tokens/build/), and fails unless all of them have exactly the same files with exactly
the same fingerprints. So the build gives the same result every time, and the committed files
are exactly what the source produces (nobody edited them by hand or forgot to rebuild).

Usage: check_reproducible.py --committed design-tokens/build RUN1 RUN2 [--report FILE]
Exits with status 1 if anything differs. Standard library only.
"""

import argparse
import hashlib
import pathlib
import sys

FIX = "Run `npm ci --ignore-scripts` and then `npm run build` in design-tokens/, and commit design-tokens/build/."


def fingerprints(folder):
    """{relative path: sha256} for every file under folder."""
    folder = pathlib.Path(folder)
    if not folder.is_dir():
        raise FileNotFoundError(f"{folder} is not a folder")
    return {path.relative_to(folder).as_posix(): hashlib.sha256(path.read_bytes()).hexdigest()
            for path in sorted(folder.rglob("*")) if path.is_file()}


def compare(named):
    """named: list of (label, {path: sha256}). Returns a list of problems."""
    problems = []
    (first_label, first), rest = named[0], named[1:]
    if not first:
        problems.append(f"{first_label} has no files")
    for label, other in rest:
        for path in sorted(set(first) | set(other)):
            if path not in other:
                problems.append(f"{path}: in {first_label} but not in {label}")
            elif path not in first:
                problems.append(f"{path}: in {label} but not in {first_label}")
            elif first[path] != other[path]:
                problems.append(f"{path}: {first_label} has SHA-256 {first[path][:16]}…, {label} has {other[path][:16]}…")
    return problems


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("--committed", required=True, help="the committed output folder")
    parser.add_argument("runs", nargs="+", help="folders written by separate builds (at least two)")
    parser.add_argument("--report", help="append a Markdown summary to this file")
    args = parser.parse_args(argv)
    if len(args.runs) < 2:
        print("Give at least two build folders: one build alone proves nothing about repeatability.")
        return 2
    try:
        named = [(f"build run {i}", fingerprints(run)) for i, run in enumerate(args.runs, 1)]
        named.append(("the committed files", fingerprints(args.committed)))
    except FileNotFoundError as error:
        print(f"Reproducibility check cannot run: {error}")
        return 2
    problems = compare(named)
    lines = ["## Design tokens: identical builds", ""]
    if problems:
        lines += ["**FAIL: the builds differ.** " + FIX, ""] + [f"- {p}" for p in problems]
    else:
        lines += [f"**PASS:** {len(args.runs)} separate builds and the committed files have the same "
                  f"{len(named[0][1])} files with identical SHA-256 fingerprints.", "",
                  "| File | SHA-256 |", "|---|---|"]
        lines += [f"| `{path}` | `{digest}` |" for path, digest in named[0][1].items()]
    text = "\n".join(lines) + "\n"
    print(text)
    if args.report:
        with open(args.report, "a", encoding="utf-8") as handle:
            handle.write(text + "\n")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
