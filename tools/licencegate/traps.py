#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Seeded traps for the licence gate (build plan section 2.4; ADR-15 D11 amendment item 9).

Plain English: runs the real licence gate, once per made-up library in tools/licencegate/fixtures,
and checks that every trap (GPL, AGPL, no licence, MPL, an LGPL Android library and the named
bans) makes the gate FAIL, while the reviewed exceptions (SQLCipher, kxml2, Bouncy Castle) and
ordinary permissive libraries PASS. The made-up libraries exist only in the test fixture; the
app never uses them. Exits with status 1 if any trap behaves differently from what is expected.
"""

import json
import os
import pathlib
import subprocess
import sys
import tempfile

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parent.parent
REPO = (HERE / "fixtures" / "repo").as_uri()

# (what it proves, coordinate, expected outcome, expected verdict)
CASES = [
    ("GPL library", "trap:gpl-lib:1.0", "fail", "DENY"),
    ("AGPL library", "trap:agpl-lib:1.0", "fail", "DENY"),
    ("Library with no licence", "trap:no-licence-lib:1.0", "fail", "NO-LICENCE"),
    ("MPL-2.0 library without the owner's approval", "trap:mpl-lib:1.0", "fail", "NEEDS-OWNER"),
    ("LGPL Android library (AAR)", "trap:lgpl-aar:1.0", "fail", "DENY"),
    ("Licence name the gate does not know", "trap:unknown-licence-lib:1.0", "fail", "UNKNOWN"),
    ("tus-android-client (named ban, although its POM says MIT)",
     "io.tus.android.client:tus-android-client:0.1.12", "fail", "NAMED-BAN"),
    ("Firebase library (named ban, although its POM says Apache-2.0)",
     "com.google.firebase:firebase-analytics:23.0.0", "fail", "NAMED-BAN"),
    ("Bouncy Castle version whose licence changed since review (RX-04)",
     "org.bouncycastle:bcprov-jdk18on:9.99", "fail", "CHANGED"),
    ("RX-01 SQLCipher: BSD-3-Clause and the public-domain SQLite core",
     "net.zetetic:sqlcipher-android:4.22.0", "pass", "REVIEWED"),
    ("RX-02 kxml2: BSD style and the public-domain XmlPull API", "net.sf.kxml:kxml2:2.3.0", "pass", "REVIEWED"),
    ("RX-04 Bouncy Castle Licence (read as MIT)", "org.bouncycastle:bcprov-jdk18on:1.87", "pass", "REVIEWED"),
    ("Apache-2.0 library", "fixture:apache-lib:1.0", "pass", "ALLOW"),
    ("Licence inherited from a parent POM (MIT)", "fixture:child-lib:1.0", "pass", "ALLOW"),
]


def run_case(coordinate, workdir):
    components = os.path.join(workdir, "components.json")
    verdicts = os.path.join(workdir, "verdicts.json")
    with open(components, "w", encoding="utf-8") as handle:
        json.dump({"schema": "obhijatra-runtime-components/1",
                   "configurations": {"releaseRuntimeClasspath": [coordinate]}}, handle)
    process = subprocess.run(
        [sys.executable, "-I", str(HERE / "licencegate.py"),
         "--components", components,
         "--policy", str(ROOT / "licensing" / "policy.yaml"),
         "--exceptions", str(ROOT / "licensing" / "exceptions.yaml"),
         "--repo", ".*=" + REPO,
         "--json", verdicts],
        capture_output=True, text=True, check=False)
    verdict = "?"
    if os.path.exists(verdicts):
        with open(verdicts, encoding="utf-8") as handle:
            verdict = json.load(handle)[0]["verdict"]
        os.remove(verdicts)
    outcome = {0: "pass", 1: "fail"}.get(process.returncode, f"error {process.returncode}")
    return outcome, verdict, process.stderr.strip()


def main():
    rows = []
    wrong = 0
    with tempfile.TemporaryDirectory() as workdir:
        for label, coordinate, expected_outcome, expected_verdict in CASES:
            outcome, verdict, error = run_case(coordinate, workdir)
            ok = outcome == expected_outcome and verdict == expected_verdict
            wrong += 0 if ok else 1
            rows.append((label, coordinate, f"{expected_outcome} ({expected_verdict})",
                         f"{outcome} ({verdict})" + (f" {error}" if error else ""), "yes" if ok else "**NO**"))
    lines = ["### Licence gate: seeded traps", "",
             f"{len(rows) - wrong} of {len(rows)} cases behaved as expected.", "",
             "| Case | Made-up library | Expected | Actual | As expected? |", "|---|---|---|---|---|"]
    lines += [f"| {a} | `{b}` | {c} | {d} | {e} |" for a, b, c, d, e in rows]
    text = "\n".join(lines) + "\n"
    print(text)
    summary = os.environ.get("GITHUB_STEP_SUMMARY")
    if summary:
        with open(summary, "a", encoding="utf-8") as handle:
            handle.write(text)
    return 1 if wrong else 0


if __name__ == "__main__":
    sys.exit(main())
