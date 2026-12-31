#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Writes android/app/licences.txt: the licence of every library in the app, as the licence gate found it.

The app's licences screen shows it. The build stops when a library inside the app, at its version, is not in that
file. Then, from the top of the repository:

    (cd android && ./gradlew :app:runtimeComponents)
    python3 -I tools/licencegate/licencegate.py --json verdicts.json ...   (all of it as in .github/workflows/pr.yml)
    python3 -I android/tools/licences.py verdicts.json

It writes nothing while the gate refuses a library or could not read its licence.
"""

import json
import pathlib
import re
import sys

TABLE = pathlib.Path(__file__).resolve().parents[1] / "app" / "licences.txt"
HEAD = """\
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
# Written by android/tools/licences.py from what the licence gate found. Do not change it by hand.
"""
PASSED = {"ALLOW", "OWNER-APPROVED", "REVIEWED"}


def licence(verdict):
    """The licences named in the gate's reason: "Apache-2.0", or "RX-01 (reviewed): BSD-3-Clause AND blessing"."""
    named = re.sub(r"^\S+ \(reviewed\): ", "", verdict["reason"])
    return named.replace("LicenseRef-", "")


def main(paths):
    if not paths:
        sys.exit(__doc__)
    verdicts = {}
    for path in paths:
        for verdict in json.loads(pathlib.Path(path).read_text(encoding="utf-8")):
            verdicts[verdict["component"]] = verdict
    refused = sorted(name for name, verdict in verdicts.items() if verdict["verdict"] not in PASSED)
    if refused or not verdicts:
        sys.exit("The licence gate has not passed: " + (", ".join(refused) or "it judged no library"))
    lines = [f"{name} {licence(verdict)}\n" for name, verdict in sorted(verdicts.items())]
    TABLE.write_text(HEAD + "".join(lines), encoding="utf-8")
    print(f"{len(lines)} libraries written to {TABLE}")


if __name__ == "__main__":
    main(sys.argv[1:])
