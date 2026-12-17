#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Chooses which files the ONLINE snippet matcher may fingerprint (spike S-15-4).

Plain English: from a list of changed files, leaves out the files that are known on purpose to
come from elsewhere, because the matcher would (rightly) find them in open-source code and fail
every time:
- files recorded in PROVENANCE.csv (for example the Gradle wrapper and LICENSE.md);
- the files the offline check skips on purpose (licence texts, the licence policy, and the seeded
  traps, which hold word-for-word pieces of licence notices); see EXEMPT_FILES in notice_check.py.
Writes the remaining paths, one per line, and prints every path it left out with the reason.
It reads files only and sends nothing anywhere.
"""

import argparse
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

import notice_check  # noqa: E402


def choose(paths, provenance):
    """Returns (kept paths, [(left-out path, reason)])."""
    kept, left_out = [], []
    for path in paths:
        if path in provenance:
            left_out.append((path, "recorded in PROVENANCE.csv as coming from elsewhere"))
            continue
        reason = notice_check.exemption(path)
        if reason is not None:
            left_out.append((path, reason))
            continue
        kept.append(path)
    return kept, left_out


def main(argv=None):
    parser = argparse.ArgumentParser(description="Choose the files the online snippet matcher may fingerprint")
    parser.add_argument("files", help="list of changed files, one per line")
    parser.add_argument("output", help="where to write the chosen files, one per line")
    parser.add_argument("--provenance", default="PROVENANCE.csv")
    args = parser.parse_args(argv)
    paths = notice_check.read_list(args.files)
    kept, left_out = choose(paths, notice_check.read_provenance(args.provenance))
    for path, reason in left_out:
        print(f"left out {path}: {reason}")
    pathlib.Path(args.output).write_text("".join(f"{path}\n" for path in kept), encoding="utf-8")
    print(f"{len(paths)} changed files; {len(kept)} to fingerprint, {len(left_out)} left out.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
