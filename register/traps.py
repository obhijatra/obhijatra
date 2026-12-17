#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Seeded traps for the platform register gate (spike S-17-1, criterion 2).

Plain English: each trap copies the real register sources into a temporary
folder, plants ONE deliberate (made-up) fault, runs the generator and checks that it
fails with the expected gate code. Two control cases make correct changes and
must pass. The script fails if any trap passes or any control fails, so the CI
job stays green only while every gate still bites.

Usage: python3 -I register/traps.py [--summary FILE]
"""

import argparse
import csv
import io
import json
import pathlib
import shutil
import subprocess
import sys
import tempfile

HERE = pathlib.Path(__file__).resolve().parent
GENERATOR = HERE / "generate.py"


def read_rows(path):
    with path.open(encoding="utf-8", newline="") as fh:
        reader = csv.DictReader(fh)
        return reader.fieldnames, list(reader)


def write_rows(path, fields, rows):
    buffer = io.StringIO()
    writer = csv.DictWriter(buffer, fieldnames=fields, lineterminator="\n")
    writer.writeheader()
    writer.writerows(rows)
    path.write_text(buffer.getvalue(), encoding="utf-8")


def add_override(work, kid, field, value, layer="draft", basis="seeded trap"):
    fields, rows = read_rows(work / "source" / "overrides.csv")
    rows.append({"kid": kid, "field": field, "value": value, "layer": layer, "basis": basis})
    write_rows(work / "source" / "overrides.csv", fields, rows)


def edit_counts(work, changes):
    path = work / "source" / "expected-counts.json"
    data = json.loads(path.read_text(encoding="utf-8"))
    for key, delta in changes.items():
        data["current"][key] = data["current"].get(key, 0) + delta
    path.write_text(json.dumps(data, indent=2), encoding="utf-8")


def add_message(work, message_id, en="Test message.", bn="পরীক্ষার বার্তা।"):
    fields, rows = read_rows(work / "source" / "messages.csv")
    rows.append({"message_id": message_id, "en": en, "bn": bn, "bn_status": "draft"})
    write_rows(work / "source" / "messages.csv", fields, rows)


def add_approval(work, decision_id, kid, summary="Named owner decision for this trap (invented)"):
    fields, rows = read_rows(work / "source" / "security-approvals.csv")
    rows.append({"decision_id": decision_id, "kid": kid, "decided_on": "2026-12-16", "summary": summary})
    write_rows(work / "source" / "security-approvals.csv", fields, rows)


# ---- Faults (each must fail with the named gate code) ----

def missing_kid(work):
    fields, rows = read_rows(work / "source" / "features.csv")
    write_rows(work / "source" / "features.csv", fields, [r for r in rows if r["kid"] != "KES-0500"])


def duplicate_kid(work):
    fields, rows = read_rows(work / "source" / "features.csv")
    write_rows(work / "source" / "features.csv", fields, rows + [dict(rows[0])])


def extra_kid(work):
    fields, rows = read_rows(work / "source" / "features.csv")
    extra = dict(rows[-1], kid="KES-0910", feature="A row that is not in the catalogue")
    write_rows(work / "source" / "features.csv", fields, rows + [extra])


def blank_message_text(work, language):
    fields, rows = read_rows(work / "source" / "messages.csv")
    for r in rows:
        if r["message_id"] == "status.kes-0094.android":
            r[language] = ""
    write_rows(work / "source" / "messages.csv", fields, rows)


def no_bangla_message(work):
    blank_message_text(work, "bn")


def no_english_message(work):
    blank_message_text(work, "en")


def full_row_names_missing_message(work):
    # A Full row that points at a message nobody wrote.
    add_override(work, "KES-0055", "message_android", "status.missing.android")


def non_full_without_message(work):
    add_override(work, "KES-0055", "status_android", "Fb-R")


def manifest_mismatch(work):
    (work / "manifest.json").write_text(
        json.dumps({"platform": "android", "implemented": {"KES-0095": "Full"}}), encoding="utf-8")


def manifest_unknown_kid(work):
    (work / "manifest.json").write_text(
        json.dumps({"platform": "android", "implemented": {"KES-0999": "Full"}}), encoding="utf-8")


def core_depends_on_non_core(work):
    # KES-0167 (choice filters, Core) made to depend on KES-0258 (is-selected(), Advanced).
    add_override(work, "KES-0167", "depends_on", "KES-0235 KES-0236 KES-0258")


def version_gate_without_floor(work):
    # A better status on a newer Android, but no explicit floor status for Android 10.
    add_override(work, "KES-0055", "version_gate_android", "Full on Android 14+")


def security_reduced_without_decision(work):
    add_override(work, "KES-0094", "qualifiers_android", "security-reduced")


def security_reduced_with_unnamed_reference(work):
    add_override(work, "KES-0094", "qualifiers_android", "security-reduced")
    add_override(work, "KES-0094", "security_approval_android", "ADR-11 section 10 Q1")


def security_reduced_with_unlisted_decision(work):
    # Well-formed OD number, but no approval for it is listed in security-approvals.csv.
    add_override(work, "KES-0094", "qualifiers_android", "security-reduced")
    add_override(work, "KES-0094", "security_approval_android", "OD-998 A decision nobody recorded")


def count_drift(work):
    fields, rows = read_rows(work / "source" / "overrides.csv")
    rows = [r for r in rows if not (r["kid"] == "KES-0485" and r["field"] == "tier")]
    write_rows(work / "source" / "overrides.csv", fields, rows)


def stale_output(work):
    out = work / "register.json"
    out.write_text(out.read_text(encoding="utf-8").replace('"tier":"Core"', '"tier":"Standard"', 1),
                   encoding="utf-8")


# ---- Controls (correct changes that must pass) ----

def control_unchanged(work):
    pass


def control_version_gate_and_security(work):
    # A proper version-gated row: explicit floor Fb-R on Android 10, Full from Android 14,
    # with fallback and bilingual message; and a security reduction with a named owner decision.
    add_override(work, "KES-0055", "status_android", "Fb-R")
    add_override(work, "KES-0055", "version_gate_android", "Full on Android 14+")
    add_override(work, "KES-0055", "fallback_android", "trap-fallback")
    add_override(work, "KES-0055", "message_android", "status.trap.android")
    add_message(work, "status.trap.android")
    add_override(work, "KES-0094", "qualifiers_android", "security-reduced")
    add_override(work, "KES-0094", "security_approval_android", "OD-999 Named owner decision for this trap")
    add_approval(work, "OD-999", "KES-0094")
    edit_counts(work, {"android.Full": -1, "android.Fb-R": +1, "core.android.Full": -1,
                       "core.android.Fb-R": +1, "android.version_gates": +1,
                       "android.security_reduced": +1})


TRAPS = [
    ("missing KID", missing_kid, "E_KID_MISSING"),
    ("duplicate KID", duplicate_kid, "E_KID_DUPLICATE"),
    ("KID beyond KES-0909", extra_kid, "E_KID_EXTRA"),
    ("non-Full status without a Bangla message", no_bangla_message, "E_MESSAGE"),
    ("non-Full status without an English message", no_english_message, "E_MESSAGE"),
    ("Full row naming a message that does not exist", full_row_names_missing_message, "E_MESSAGE"),
    ("non-Full status without any message or fallback", non_full_without_message, "E_MESSAGE"),
    ("manifest mismatch (app claims Full, register says NP)", manifest_mismatch, "E_MANIFEST"),
    ("manifest names a KID that is not in the register", manifest_unknown_kid, "E_MANIFEST"),
    ("Core row depends on a non-Core row", core_depends_on_non_core, "E_DEPENDENCY"),
    ("version gate without a floor status", version_gate_without_floor, "E_VERSION_GATE"),
    ("security-reduced without a named owner decision", security_reduced_without_decision, "E_SECURITY"),
    ("security-reduced citing something that is not an owner decision",
     security_reduced_with_unnamed_reference, "E_SECURITY"),
    ("security-reduced citing an owner decision missing from the approvals list",
     security_reduced_with_unlisted_decision, "E_SECURITY"),
    ("published counts no longer reproduced", count_drift, "E_COUNT"),
    ("committed register.json edited by hand", stale_output, "E_STALE"),
    ("control: real sources, unchanged", control_unchanged, None),
    ("control: correct version gate and listed security reduction", control_version_gate_and_security, None),
]


def run_trap(plant, expect):
    with tempfile.TemporaryDirectory(prefix="register-trap-") as tmp:
        work = pathlib.Path(tmp)
        shutil.copytree(HERE / "source", work / "source")
        shutil.copy(HERE / "manifest" / "android.json", work / "manifest.json")
        shutil.copy(HERE / "register.json", work / "register.json")
        shutil.copy(HERE / "rules-per-row.csv", work / "rules-per-row.csv")
        plant(work)
        args = [sys.executable, "-I", str(GENERATOR), "--source", str(work / "source"),
                "--manifest", str(work / "manifest.json"),
                "--out", str(work / "register.json"), "--rules", str(work / "rules-per-row.csv")]
        if plant is stale_output:
            args.append("--check")
        done = subprocess.run(args, capture_output=True, text=True, check=False)
        output = done.stdout + done.stderr
        if expect is None:
            ok = done.returncode == 0
        else:
            ok = done.returncode == 1 and f"GATE {expect}" in output
        return ok, done.returncode, output


def main(argv=None):
    p = argparse.ArgumentParser(description="Seeded traps for the platform register gate")
    p.add_argument("--summary", type=pathlib.Path)
    args = p.parse_args(argv)
    lines = ["| Trap | Expected | Result |", "|---|---|---|"]
    failures = 0
    for name, plant, expect in TRAPS:
        ok, code, output = run_trap(plant, expect)
        verdict = "as expected" if ok else "WRONG"
        want = f"fails with {expect}" if expect else "passes"
        print(f"{'OK   ' if ok else 'WRONG'} {name}: expected: {want}; exit {code}")
        if not ok:
            failures += 1
            print(output)
        lines.append(f"| {name} | {want} | {verdict} |")
    total = len(TRAPS)
    print(f"traps: {total - failures} of {total} behaved as expected")
    if args.summary:
        with args.summary.open("a", encoding="utf-8") as fh:
            fh.write(f"\n### Register seeded traps: {total - failures} of {total} as expected\n\n"
                     + "\n".join(lines) + "\n")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
