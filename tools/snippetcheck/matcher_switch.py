#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Reads the owner's switch for the ONLINE snippet matcher (spike S-15-4).

Plain English: the switch is the line `enabled: ...` in licensing/snippet-matcher.yaml. Only the
exact line `enabled: true` (once, at the start of a line) turns the online matcher on; anything
else (false, missing, misspelt, repeated, yes, on) leaves it OFF, so a typing mistake can never
send data out.

With --git-rev (used on pull requests, with the target branch's commit), the switch is read from
that commit, not from the pull request's own files. So a pull request that changes the line to
`enabled: true` does not switch the matcher on for itself: the change takes effect only once it
has been merged, which for this protected file needs the owner's written yes. If the file does not
exist in that commit, the switch is OFF.

Writes `enabled=true` or `enabled=false` to $GITHUB_OUTPUT when that is set. With --require-on,
exits with status 1 unless the switch is on (the online job's own safety stop).
"""

import argparse
import os
import re
import subprocess
import sys

SWITCH = re.compile(r"^enabled:[ \t]*(\S+)[ \t]*(?:#.*)?$")


def values(text):
    return [match.group(1) for match in map(SWITCH.match, text.splitlines()) if match]


def is_on(text):
    return values(text) == ["true"]


def read_switch(path, git_rev=None):
    """Returns (text, where it was read) or (None, why it could not be read)."""
    if git_rev:
        result = subprocess.run(["git", "show", f"{git_rev}:{path}"], capture_output=True, check=False)
        if result.returncode != 0:
            return None, f"{path} does not exist in commit {git_rev} (the target branch)"
        return result.stdout.decode("utf-8", errors="replace"), f"{path} in commit {git_rev} (the target branch)"
    try:
        with open(path, encoding="utf-8") as handle:
            return handle.read(), path
    except OSError as error:
        return None, f"cannot read {path} ({error})"


def main(argv=None):
    parser = argparse.ArgumentParser(description="Read the online snippet matcher's switch")
    parser.add_argument("path", nargs="?", default="licensing/snippet-matcher.yaml")
    parser.add_argument("--git-rev", help="read the switch from this commit (for example HEAD^1) with git show")
    parser.add_argument("--require-on", action="store_true", help="exit 1 unless the switch is on")
    args = parser.parse_args(argv)
    text, where = read_switch(args.path, args.git_rev)
    on = text is not None and is_on(text)
    if on:
        print(f"The online snippet matcher is ON ({where} says 'enabled: true').")
    else:
        print(f"The online snippet matcher is OFF ({where}); nothing is sent anywhere.")
    output = os.environ.get("GITHUB_OUTPUT")
    if output:
        with open(output, "a", encoding="utf-8") as handle:
            handle.write(f"enabled={'true' if on else 'false'}\n")
    if args.require_on and not on:
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
