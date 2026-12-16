#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Checks that LICENSE.md is the official PolyForm Noncommercial 1.0.0 text, byte for byte,
followed only by the Required Notice line (build plan section 10, requirement 10).

Official text: https://github.com/polyformproject/polyform-licenses/blob/1.0.0/PolyForm-Noncommercial-1.0.0.md
(4,563 bytes; SHA-256 checked on 16 December 2026; the same words as
https://polyformproject.org/licenses/noncommercial/1.0.0).
"""

import hashlib
import pathlib
import sys

OFFICIAL_LENGTH = 4563
OFFICIAL_SHA256 = "c0ea4a896d2c8c394b29f9427589996db826cd501c512279ff0ed3ef48fabbe5"
NOTICE = b"\nRequired Notice: Copyright 2026 Aninda Studio (GRU953)\n"


def problems(data):
    found = []
    if hashlib.sha256(data[:OFFICIAL_LENGTH]).hexdigest() != OFFICIAL_SHA256:
        found.append("the licence text differs from the official PolyForm Noncommercial 1.0.0 text")
    if data[OFFICIAL_LENGTH:] != NOTICE:
        found.append("the licence text must be followed by exactly one Required Notice line")
    return found


def main():
    path = pathlib.Path(sys.argv[1] if len(sys.argv) > 1 else "LICENSE.md")
    found = problems(path.read_bytes())
    for line in found:
        print(f"{path}: {line}")
    print(f"{path}: " + ("official text plus the Required Notice, as expected." if not found else "FAILED."))
    return 1 if found else 0


if __name__ == "__main__":
    sys.exit(main())
