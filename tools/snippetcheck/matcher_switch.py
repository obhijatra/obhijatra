#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Reads the owner's switch for the ONLINE snippet matcher (spike S-15-4).

Plain English: the switch is the line `enabled: ...` in licensing/snippet-matcher.yaml. Only the
exact line `enabled: true` (once, at the start of a line) turns the online matcher on; anything
else (false, missing, misspelt, repeated, yes, on) leaves it OFF, so a typing mistake can never
send data out. Writes `enabled=true` or `enabled=false` to $GITHUB_OUTPUT when that is set.
With --require-on, exits with status 1 unless the switch is on (the online job's own safety stop).
"""

import argparse
import os
import re
import sys

SWITCH = re.compile(r"^enabled:[ \t]*(\S+)[ \t]*(?:#.*)?$")


def is_on(text):
    values = [match.group(1) for match in map(SWITCH.match, text.splitlines()) if match]
    return values == ["true"]


def main(argv=None):
    parser = argparse.ArgumentParser(description="Read the online snippet matcher's switch")
    parser.add_argument("path", nargs="?", default="licensing/snippet-matcher.yaml")
    parser.add_argument("--require-on", action="store_true", help="exit 1 unless the switch is on")
    args = parser.parse_args(argv)
    try:
        with open(args.path, encoding="utf-8") as handle:
            on = is_on(handle.read())
    except OSError as error:
        print(f"Cannot read {args.path} ({error}); the online snippet matcher stays OFF.")
        on = False
    if on:
        print(f"The online snippet matcher is ON ({args.path} says 'enabled: true').")
    else:
        print(f"The online snippet matcher is OFF ({args.path}); nothing is sent anywhere.")
    output = os.environ.get("GITHUB_OUTPUT")
    if output:
        with open(output, "a", encoding="utf-8") as handle:
            handle.write(f"enabled={'true' if on else 'false'}\n")
    if args.require_on and not on:
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
