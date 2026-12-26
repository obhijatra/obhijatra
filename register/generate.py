#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Platform register generator and CI gate (spike S-17-1, first version).

Plain English: builds the "what works where" register, one row per catalogue
feature (KES-0001 to KES-0909), from three hand-checked text files in
register/source/, then checks the rules that must never break. If any rule
breaks, it prints "GATE <CODE>: ..." and exits with status 1.

Inputs (register/source/):
- features.csv         exported from the private catalogue (allowed columns only)
- overrides.csv        explicit changes to the default rules, each with its basis
- messages.csv         English and Bangla status messages (Bangla: draft until reviewed)
- security-approvals.csv  owner decisions that approve a security-reduced status
- expected-counts.json counts that must be reproduced exactly

Default rules (ADR-17 D3 item 2 and D6, as changed by ADR-18 section 7):
- surface by catalogue category; Android status by surface (collect, device and
  live rows Full; console, integration, import-only and watch rows n/a);
- tier: the catalogue tier, then category 45 -> Import-only, 46 -> Watch,
  engine-provided rows (rule 2a) -> Core, then the explicit overrides;
- phase: none by default (the row follows its tier, ADR-17 D6); set only by an
  override where ADR-18 D1 moves a row ("after-v1.0" or "paused"; since 26 December
  2026 "paused" only means "not in the Android app", see README.md);
- kind by surface; form rows are "logic" unless an override says otherwise
  ("when in doubt, logic", ADR-17 D6 rule 3 and risk 15).

Gates (ADR-17 D3 item 4 and spike S-17-1 criterion 2):
- E_KID_*            every KID from KES-0001 to KES-0909 exactly once
- E_MESSAGE          every non-Full status (Fb-R, Fb-S, NP) has a fallback and a
                     message with both English and Bangla text; every message_id
                     (whatever the status) names a message that exists
- E_MANIFEST         the app's capability manifest matches the register
- E_DEPENDENCY       no Core row depends on a row that is not Core, and no Core row
                     that ADR-18 leaves in place depends on a row it moves (phase)
- E_VERSION_GATE     a version gate needs an explicit, lower floor status
- E_SECURITY         a security-reduced status needs a named owner decision (OD-n)
                     that is listed for that KID in security-approvals.csv
- E_COUNT            the published counts are reproduced exactly
- E_SOURCE, E_OVERRIDE  malformed inputs

Standard library only (Python 3.10 or newer). Output is deterministic.
"""

import argparse
import csv
import hashlib
import io
import json
import pathlib
import re
import statistics
import sys
import time

EXPECTED_ROWS = 909
STATUSES = ("Full", "Fb-R", "Fb-S", "NP", "n/a")
NON_FULL_RATED = ("Fb-R", "Fb-S", "NP")
STATUS_RANK = {"NP": 0, "Fb-S": 1, "Fb-R": 2, "Full": 3}
TIERS = ("Core", "Standard", "Advanced", "Import-only", "Watch", "Native")
# ADR-18 D1 moves (set only by an override; no value means "as its tier", ADR-17 D6).
PHASES = ("after-v1.0", "paused")
SURFACES = ("collect", "device", "live", "console", "integration", "import-only", "watch")
KINDS = ("logic", "widget", "device", "server", "live")
# ADR-17 D2 qualifiers that apply to the Android column: provisional (†),
# UNVERIFIED (‡) and security-reduced (§). Eviction risk (E) is iPhone-only (frozen).
QUALIFIERS = ("provisional", "unverified", "security-reduced")
# Order matters: a later layer overrides an earlier one. The ADR-17 baseline uses only "adr17".
# "draft" holds this spike's own ratings, which no person has reviewed yet.
LAYERS = ("adr17", "adr18", "owner", "draft")
FIELDS = (
    "surface", "tier", "phase", "kind", "depends_on", "javarosa",
    "status_android", "qualifiers_android", "version_gate_android",
    "deployment_gate_android", "security_approval_android",
    "fallback_android", "message_android",
)
KID = re.compile(r"^KES-\d{4}$")
SLUG = re.compile(r"^[a-z0-9]+(?:[.-][a-z0-9]+)*$")
VERSION_GATE = re.compile(r"^(Full|Fb-R|Fb-S) on Android (\d{2})\+$")
OWNER_DECISION = re.compile(r"^(OD-\d{1,3}) \S.*$")
ANDROID_FLOOR = 10  # Android 10 (minSdk 29) is the floor every status is rated at (ADR-17 D1 rule 7).

# ADR-17 D3 item 2 (surfaces by catalogue category; D4g moves are overrides).
COLLECT_CATEGORIES = set(range(1, 20)) | {22, 24, 37, 38}
DEVICE_CATEGORIES = {20, 21, 23}
LIVE_CATEGORIES = set(range(39, 44))
CONSOLE_CATEGORIES = set(range(25, 37))
SURFACE_RULE = {
    "collect": "D3.2: categories 1-19, 22, 24, 37, 38 are collect",
    "device": "D3.2: categories 20, 21, 23 are device",
    "live": "D3.2: categories 39-43 are live",
    "console": "D3.2: categories 25-36 are console",
    "integration": "D3.2: category 44 is integration",
    "import-only": "D3.2: category 45 is import-only",
    "watch": "D3.2: category 46 is watch",
}
ANDROID_DEFAULT = {
    "collect": "Full", "device": "Full", "live": "Full",
    "console": "n/a", "integration": "n/a", "import-only": "n/a", "watch": "n/a",
}
# Kind defaults (ADR-17 D1 rule 4, D6 rule 3 and risk 15: "when in doubt, logic"). A form row
# is "widget" only when an override says so after review: a logic row wrongly called a widget
# would open with a silent fallback that changes data, while a widget wrongly called logic is
# only refused at publish with a named reason. These categories hold mostly question widgets,
# appearances and display settings, so their rows are listed as widget candidates for the
# reviewer, but they still default to logic.
WIDGET_CANDIDATE_CATEGORIES = {3, 5, 6, 7, 8, 9, 15, 19, 22, 37, 38}
DEVICE_KIND_CATEGORIES = {4}


class Gate(Exception):
    pass


def surface_for(category_no):
    if category_no in COLLECT_CATEGORIES:
        return "collect"
    if category_no in DEVICE_CATEGORIES:
        return "device"
    if category_no in LIVE_CATEGORIES:
        return "live"
    if category_no in CONSOLE_CATEGORIES:
        return "console"
    return {44: "integration", 45: "import-only", 46: "watch"}[category_no]


def kind_default(surface, category_no):
    if surface in ("console", "integration"):
        return "server", "surface console/integration -> server"
    if surface == "live":
        return "live", "surface live -> live"
    if surface == "device":
        return "device", "surface device -> device"
    if category_no in DEVICE_KIND_CATEGORIES:
        return "device", f"category {category_no} (metadata capture) -> device"
    if category_no in WIDGET_CANDIDATE_CATEGORIES:
        return "logic", f"category {category_no} -> logic (when in doubt, logic); widget candidate for the reviewer"
    return "logic", f"category {category_no} -> logic (when in doubt, logic)"


def read_csv(path, columns):
    text = pathlib.Path(path).read_text(encoding="utf-8")
    reader = csv.DictReader(io.StringIO(text))
    if reader.fieldnames != list(columns):
        raise Gate(f"E_SOURCE: {path} must have columns {','.join(columns)}; found {reader.fieldnames}")
    return list(reader)


def load_features(path):
    rows = read_csv(path, ("kid", "category_no", "category", "feature", "catalogue_tier", "engine_rule_2a"))
    errors = []
    seen = {}
    for r in rows:
        kid = r["kid"]
        if not KID.match(kid):
            errors.append(f"E_SOURCE: bad KID {kid!r}")
            continue
        if kid in seen:
            errors.append(f"E_KID_DUPLICATE: {kid} appears more than once")
        seen[kid] = r
        if not r["category_no"].isdigit() or not 1 <= int(r["category_no"]) <= 46:
            errors.append(f"E_SOURCE: {kid} has bad category number {r['category_no']!r}")
        if r["catalogue_tier"] not in ("Core", "Standard", "Advanced"):
            errors.append(f"E_SOURCE: {kid} has bad catalogue tier {r['catalogue_tier']!r}")
        if r["engine_rule_2a"] not in ("yes", "no"):
            errors.append(f"E_SOURCE: {kid} engine_rule_2a must be yes or no")
        if not r["feature"].strip():
            errors.append(f"E_SOURCE: {kid} has no feature name")
    expected = [f"KES-{n:04d}" for n in range(1, EXPECTED_ROWS + 1)]
    missing = [k for k in expected if k not in seen]
    extra = [k for k in seen if k not in set(expected)]
    if missing:
        errors.append(f"E_KID_MISSING: {len(missing)} KID(s) missing, first {missing[0]}")
    if extra:
        errors.append(f"E_KID_EXTRA: unexpected KID(s) {', '.join(extra[:5])}")
    if errors:
        raise Gate("\n".join(errors))
    return [seen[k] for k in expected]


def load_overrides(path, kids):
    rows = read_csv(path, ("kid", "field", "value", "layer", "basis"))
    errors = []
    table = {}
    for n, r in enumerate(rows, start=2):
        where = f"overrides.csv line {n}"
        if r["kid"] not in kids:
            errors.append(f"E_OVERRIDE: {where}: unknown KID {r['kid']!r}")
        if r["field"] not in FIELDS:
            errors.append(f"E_OVERRIDE: {where}: unknown field {r['field']!r}")
        if r["layer"] not in LAYERS:
            errors.append(f"E_OVERRIDE: {where}: unknown layer {r['layer']!r}")
        if not r["basis"].strip():
            errors.append(f"E_OVERRIDE: {where}: every override needs a basis")
        key = (r["kid"], r["field"], r["layer"])
        if key in table:
            errors.append(f"E_OVERRIDE: {where}: {r['kid']} {r['field']} set twice in layer {r['layer']}")
        table[key] = r
        errors.extend(f"E_OVERRIDE: {where}: {e}" for e in value_errors(r["field"], r["value"], kids))
    if errors:
        raise Gate("\n".join(errors))
    return table


def value_errors(field, value, kids):
    if field == "surface" and value not in SURFACES:
        return [f"surface {value!r} is not one of {SURFACES}"]
    if field == "tier" and value not in TIERS:
        return [f"tier {value!r} is not one of {TIERS}"]
    if field == "kind" and value not in KINDS:
        return [f"kind {value!r} is not one of {KINDS}"]
    if field == "phase" and value not in PHASES:
        return [f"phase {value!r} is not one of {PHASES}"]
    if field == "status_android" and value not in STATUSES:
        return [f"status {value!r} is not one of {STATUSES}"]
    if field == "javarosa" and value not in ("yes", "no"):
        return ["javarosa must be yes or no"]
    if field == "qualifiers_android":
        return [f"unknown qualifier {q!r}" for q in value.split() if q not in QUALIFIERS]
    if field == "depends_on":
        return [f"depends_on names unknown KID {k!r}" for k in value.split() if k not in kids]
    if field in ("fallback_android", "message_android") and not SLUG.match(value):
        return [f"{field} {value!r} must be a lower-case slug"]
    if field in ("deployment_gate_android", "version_gate_android", "security_approval_android") and not value.strip():
        return [f"{field} must not be empty"]
    return []


def load_messages(path):
    rows = read_csv(path, ("message_id", "en", "bn", "bn_status"))
    messages = {}
    errors = []
    for r in rows:
        if not SLUG.match(r["message_id"]):
            errors.append(f"E_SOURCE: bad message id {r['message_id']!r}")
        if r["message_id"] in messages:
            errors.append(f"E_SOURCE: message {r['message_id']} defined twice")
        if r["bn_status"] not in ("draft", "approved"):
            errors.append(f"E_SOURCE: message {r['message_id']} bn_status must be draft or approved")
        messages[r["message_id"]] = r
    if errors:
        raise Gate("\n".join(errors))
    return messages


def load_approvals(path):
    """Owner decisions that approve a security-reduced status: {(decision_id, kid): row}."""
    rows = read_csv(path, ("decision_id", "kid", "decided_on", "summary"))
    approvals = {}
    errors = []
    for r in rows:
        if not re.match(r"^OD-\d{1,3}$", r["decision_id"]) or not KID.match(r["kid"]):
            errors.append(f"E_SOURCE: bad security approval {r['decision_id']!r} for {r['kid']!r}")
        if not re.match(r"^\d{4}-\d{2}-\d{2}$", r["decided_on"]) or not r["summary"].strip():
            errors.append(f"E_SOURCE: security approval {r['decision_id']} needs a date (YYYY-MM-DD) and a summary")
        approvals[(r["decision_id"], r["kid"])] = r
    if errors:
        raise Gate("\n".join(errors))
    return approvals


def load_manifest(path):
    if path is None:
        return {}
    data = json.loads(pathlib.Path(path).read_text(encoding="utf-8"))
    if data.get("platform") != "android" or not isinstance(data.get("implemented"), dict):
        raise Gate("E_MANIFEST: manifest must be {\"platform\": \"android\", \"implemented\": {KID: status}}")
    return data["implemented"]


def build(features, overrides, layers=LAYERS):
    """Apply the default rules, then the overrides of the given layers, in layer order."""
    active = [layer for layer in LAYERS if layer in layers]
    by_field = {}
    for (kid, field, layer), r in overrides.items():
        if layer in active:
            by_field.setdefault((kid, field), []).append(r)
    for key in by_field:
        by_field[key].sort(key=lambda r: LAYERS.index(r["layer"]))

    def override(kid, field):
        found = by_field.get((kid, field))
        return found[-1] if found else None

    rows = []
    for f in features:
        kid = f["kid"]
        cat = int(f["category_no"])
        row = {"kid": kid, "feature": f["feature"], "category": cat, "rules": {}}

        surface = surface_for(cat)
        row["rules"]["surface"] = ("default", SURFACE_RULE[surface])
        o = override(kid, "surface")
        if o:
            surface = o["value"]
            row["rules"]["surface"] = ("override", f"{o['layer']}: {o['basis']}")
        row["surface"] = surface

        tier = f["catalogue_tier"]
        tier_rule = ("default", "catalogue tier")
        if cat == 45:
            tier, tier_rule = "Import-only", ("default", "D6: category 45 -> Import-only")
        elif cat == 46:
            tier, tier_rule = "Watch", ("default", "D6: category 46 -> Watch")
        elif f["engine_rule_2a"] == "yes" and tier != "Core":
            tier, tier_rule = "Core", ("default", "D6 rule 2a: engine-provided -> Core")
        o = override(kid, "tier")
        if o:
            tier, tier_rule = o["value"], ("override", f"{o['layer']}: {o['basis']}")
        row["tier"] = tier
        row["rules"]["tier"] = tier_rule
        row["engine_rule_2a"] = f["engine_rule_2a"] == "yes"

        o = override(kid, "phase")
        row["phase"] = o["value"] if o else None
        row["rules"]["phase"] = ("override", f"{o['layer']}: {o['basis']}") if o else ("default", "as its tier (ADR-17 D6)")

        kind, kind_rule = kind_default(surface, cat)
        row["rules"]["kind"] = ("default", kind_rule)
        o = override(kid, "kind")
        if o:
            kind = o["value"]
            row["rules"]["kind"] = ("override", f"{o['layer']}: {o['basis']}")
        row["kind"] = kind

        status = ANDROID_DEFAULT[surface]
        row["rules"]["status_android"] = ("default", f"D3.2: surface {surface} -> {status} on Android")
        o = override(kid, "status_android")
        if o:
            status = o["value"]
            row["rules"]["status_android"] = ("override", f"{o['layer']}: {o['basis']}")
        android = {"status": status}
        for field, key in (
            ("qualifiers_android", "qualifiers"),
            ("version_gate_android", "version_gate"),
            ("deployment_gate_android", "deployment_gate"),
            ("security_approval_android", "security_approval"),
            ("fallback_android", "fallback_id"),
            ("message_android", "message_id"),
        ):
            o = override(kid, field)
            if o:
                android[key] = o["value"].split() if key == "qualifiers" else o["value"]
        row["android"] = android

        javarosa = row["engine_rule_2a"]
        javarosa_basis = "ADR-17 D6 rule 2a" if javarosa else None
        o = override(kid, "javarosa")
        if o:
            javarosa = o["value"] == "yes"
            javarosa_basis = o["basis"]
        row["javarosa"] = {"provided": javarosa}
        if javarosa:
            # Item (3): tagged JavaRosa conformance tests do not exist yet (S-18-2).
            row["javarosa"].update({"basis": javarosa_basis, "tested": False})

        o = override(kid, "depends_on")
        row["depends_on"] = sorted(o["value"].split()) if o else []
        rows.append(row)
    return rows


def gate_errors(rows, messages, manifest, approvals=None):
    approvals = approvals or {}
    errors = []
    by_kid = {r["kid"]: r for r in rows}
    used = set()
    used_approvals = set()
    for r in rows:
        kid, a = r["kid"], r["android"]
        status = a["status"]
        if status in NON_FULL_RATED:
            if not a.get("fallback_id"):
                errors.append(f"E_MESSAGE: {kid} is {status} on Android but has no fallback_id")
            mid = a.get("message_id")
            msg = messages.get(mid) if mid else None
            if not mid:
                errors.append(f"E_MESSAGE: {kid} is {status} on Android but has no message_id")
            elif msg is None:
                errors.append(f"E_MESSAGE: {kid} names message {mid} which does not exist")
            elif not msg["en"].strip() or not msg["bn"].strip():
                errors.append(f"E_MESSAGE: {kid} message {mid} needs both English and Bangla text")
        if a.get("message_id"):
            used.add(a["message_id"])
            if status not in NON_FULL_RATED and a["message_id"] not in messages:
                errors.append(f"E_MESSAGE: {kid} names message {a['message_id']} which does not exist")
        if status == "n/a" and (a.get("qualifiers") or a.get("version_gate")):
            errors.append(f"E_OVERRIDE: {kid} is n/a on Android but carries qualifiers or a version gate")
        gate = a.get("version_gate")
        if gate:
            m = VERSION_GATE.match(gate)
            explicit = r["rules"]["status_android"][0] == "override"
            if not explicit or status not in STATUS_RANK:
                errors.append(f"E_VERSION_GATE: {kid} has version gate {gate!r} but no explicit floor status")
            elif not m:
                errors.append(f"E_VERSION_GATE: {kid} version gate {gate!r} must read '<status> on Android <nn>+'")
            elif STATUS_RANK[m.group(1)] <= STATUS_RANK[status] or int(m.group(2)) <= ANDROID_FLOOR:
                errors.append(f"E_VERSION_GATE: {kid} gate {gate!r} must be better than floor {status} and above Android {ANDROID_FLOOR}")
        if "security-reduced" in a.get("qualifiers", []):
            approval = a.get("security_approval", "")
            m = OWNER_DECISION.match(approval)
            if not m:
                errors.append(f"E_SECURITY: {kid} is security-reduced without a named owner decision (OD-n name)")
            elif (m.group(1), kid) not in approvals:
                errors.append(f"E_SECURITY: {kid} cites {m.group(1)}, which security-approvals.csv does not list for {kid}")
            else:
                used_approvals.add((m.group(1), kid))
        elif a.get("security_approval"):
            errors.append(f"E_SECURITY: {kid} has a security approval but is not marked security-reduced")
        if r["tier"] == "Core":
            for dep in r["depends_on"]:
                if by_kid[dep]["tier"] != "Core":
                    errors.append(f"E_DEPENDENCY: Core row {kid} depends on {dep}, which is {by_kid[dep]['tier']}")
                elif r["phase"] is None and by_kid[dep]["phase"]:
                    errors.append(f"E_DEPENDENCY: Core row {kid} depends on {dep}, which ADR-18 moves ({by_kid[dep]['phase']})")
    for mid in messages:
        if mid not in used:
            errors.append(f"E_SOURCE: message {mid} is not used by any row")
    for decision, kid in sorted(set(approvals) - used_approvals):
        errors.append(f"E_SECURITY: security-approvals.csv lists {decision} for {kid}, but that row is not security-reduced under it")
    for kid, claimed in sorted(manifest.items()):
        row = by_kid.get(kid)
        if row is None:
            errors.append(f"E_MANIFEST: the app's manifest names {kid}, which is not in the register")
        elif claimed != row["android"]["status"] or claimed == "n/a":
            errors.append(f"E_MANIFEST: the app claims {kid} is {claimed}; the register says {row['android']['status']}")
    return errors


def counts(rows):
    out = {"rows": len(rows)}
    for name in SURFACES:
        out[f"surface.{name}"] = sum(1 for r in rows if r["surface"] == name)
    for name in TIERS:
        out[f"tier.{name}"] = sum(1 for r in rows if r["tier"] == name)
    for name in STATUSES:
        out[f"android.{name}"] = sum(1 for r in rows if r["android"]["status"] == name)
    out["android.rated"] = len(rows) - out["android.n/a"]
    core = [r for r in rows if r["tier"] == "Core"]
    core_rated = [r for r in core if r["android"]["status"] != "n/a"]
    out["core.android.rated"] = len(core_rated)
    for name in NON_FULL_RATED + ("Full",):
        out[f"core.android.{name}"] = sum(1 for r in core_rated if r["android"]["status"] == name)
    promoted = [r for r in core if r["rules"]["tier"] == ("default", "D6 rule 2a: engine-provided -> Core")]
    out["core.engine_promoted"] = len(promoted)
    out["engine_rule_2a"] = sum(1 for r in rows if r["engine_rule_2a"])
    for name in PHASES:
        out[f"phase.{name}"] = sum(1 for r in rows if r["phase"] == name)
        out[f"core.phase.{name}"] = sum(1 for r in core if r["phase"] == name)
    out["core.not_moved_by_adr18"] = sum(1 for r in core if r["phase"] is None)
    out["javarosa.provided"] = sum(1 for r in rows if r["javarosa"]["provided"])
    for name in KINDS:
        out[f"kind.{name}"] = sum(1 for r in rows if r["kind"] == name)
    out["android.provisional"] = sum(1 for r in rows if "provisional" in r["android"].get("qualifiers", []))
    out["android.version_gates"] = sum(1 for r in rows if r["android"].get("version_gate"))
    out["android.security_reduced"] = sum(1 for r in rows if "security-reduced" in r["android"].get("qualifiers", []))
    return out


def count_errors(name, actual, expected):
    errors = []
    for key, want in sorted(expected.items()):
        if key.startswith("_"):
            continue
        got = actual.get(key)
        if got != want:
            errors.append(f"E_COUNT: {name} {key} is {got}, expected {want}")
    return errors


def public_row(r):
    """The fields the app needs. Empty fields are left out to keep the file small."""
    out = {"kid": r["kid"], "feature": r["feature"], "category": r["category"],
           "tier": r["tier"], "surface": r["surface"], "kind": r["kind"],
           "android": {k: v for k, v in r["android"].items() if v}}
    if r["javarosa"]["provided"]:
        out["javarosa"] = r["javarosa"]
    if r["depends_on"]:
        out["depends_on"] = r["depends_on"]
    if r["phase"]:
        out["phase"] = r["phase"]
        out["phase_reason"] = r["rules"]["phase"][1]
    return out


def render_json(rows, messages):
    def dump(value):
        return json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":"))

    body_rows = [dump(public_row(r)) for r in rows]
    body_messages = {m: {"en": v["en"], "bn": v["bn"], "bn_status": v["bn_status"]}
                     for m, v in sorted(messages.items())}
    digest = hashlib.sha256(("\n".join(body_rows) + dump(body_messages)).encode("utf-8")).hexdigest()
    version = f"1.{digest[:12]}"
    head = dump({"schema": 1, "register_version": version,
                 "status_floor": "Android 10 (API 29)",
                 "frozen_columns": ("iPhone web app, iPhone browser tab, web and native iPhone: not rated here since "
                                    "ADR-18. The web app and the iPhone web app resumed on 26 December 2026; what "
                                    "works there is in tracker/features.json. A native iPhone app still waits"),
                 "phase_note": ("phase is set only where ADR-18 D1 moves a row (after-v1.0 or paused); since 26 December "
                                "2026 paused only means: not in the Android app; "
                                "other rows follow their tier (ADR-17 D6). Tier is not the v1.0 scope: "
                                "the exact v1.0 list is confirmed by the owner at gate G2")})
    text = (head[:-1] + ',"messages":' + dump(body_messages) + ',"rows":[\n'
            + ",\n".join(body_rows) + "\n]}\n")
    return text, version


def render_rules(rows):
    """Every row, with the rule that set each field (the reviewer's sign-off sheet)."""
    buffer = io.StringIO()
    writer = csv.writer(buffer, lineterminator="\n")
    writer.writerow(["kid", "feature", "surface", "surface_rule", "status_android", "status_from",
                     "status_rule", "kind", "kind_from", "kind_rule", "tier", "tier_rule",
                     "phase", "phase_rule"])
    for r in rows:
        status_from, status_rule = r["rules"]["status_android"]
        kind_from, kind_rule = r["rules"]["kind"]
        writer.writerow([r["kid"], r["feature"], r["surface"], r["rules"]["surface"][1],
                         r["android"]["status"], status_from, status_rule,
                         r["kind"], kind_from, kind_rule, r["tier"], r["rules"]["tier"][1],
                         r["phase"] or "", r["rules"]["phase"][1]])
    return buffer.getvalue()


def run(source, manifest_path):
    """Returns (rows, messages, errors, current counts, baseline counts)."""
    features = load_features(source / "features.csv")
    kids = {f["kid"] for f in features}
    overrides = load_overrides(source / "overrides.csv", kids)
    messages = load_messages(source / "messages.csv")
    approvals = load_approvals(source / "security-approvals.csv")
    manifest = load_manifest(manifest_path)
    expected = json.loads((source / "expected-counts.json").read_text(encoding="utf-8"))
    rows = build(features, overrides)
    baseline_rows = build(features, overrides, layers=("adr17",))
    current, baseline = counts(rows), counts(baseline_rows)
    errors = gate_errors(rows, messages, manifest, approvals)
    errors += count_errors("ADR-17 baseline", baseline, expected["adr17_baseline"])
    errors += count_errors("current register", current, expected["current"])
    return rows, messages, errors, current, baseline


def time_load(path, repeats=50):
    timings = []
    data = pathlib.Path(path).read_bytes()
    for _ in range(repeats):
        start = time.perf_counter()
        json.loads(data.decode("utf-8"))
        timings.append((time.perf_counter() - start) * 1000)
    return statistics.median(timings), max(timings), len(data)


def main(argv=None):
    here = pathlib.Path(__file__).resolve().parent
    p = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    p.add_argument("--source", type=pathlib.Path, default=here / "source")
    p.add_argument("--manifest", type=pathlib.Path, default=here / "manifest" / "android.json")
    p.add_argument("--out", type=pathlib.Path, default=here / "register.json")
    p.add_argument("--rules", type=pathlib.Path, default=here / "rules-per-row.csv")
    p.add_argument("--check", action="store_true",
                   help="do not write; fail if the committed outputs differ from a fresh build")
    p.add_argument("--print-defaults", action="store_true",
                   help="print every row that took a default rating, with the rule that set it")
    p.add_argument("--summary", type=pathlib.Path, help="append a Markdown summary (for GitHub)")
    p.add_argument("--time-load", action="store_true",
                   help="time json.loads of the register on this computer (indicative only)")
    args = p.parse_args(argv)

    try:
        rows, messages, errors, current, baseline = run(args.source, args.manifest)
    except Gate as e:
        print("\n".join(f"GATE {line}" for line in str(e).splitlines()))
        return 1
    if errors:
        print("\n".join(f"GATE {e}" for e in errors))
        print(f"register: FAILED with {len(errors)} problem(s)")
        return 1

    register_text, version = render_json(rows, messages)
    rules_text = render_rules(rows)
    if args.check:
        stale = [str(path) for path, text in ((args.out, register_text), (args.rules, rules_text))
                 if not path.exists() or path.read_text(encoding="utf-8") != text]
        if stale:
            print(f"GATE E_STALE: regenerate with `python3 register/generate.py`; out of date: {', '.join(stale)}")
            return 1
    else:
        args.out.write_text(register_text, encoding="utf-8")
        args.rules.write_text(rules_text, encoding="utf-8")

    defaulted = [r for r in rows if r["rules"]["status_android"][0] == "default"]
    if args.print_defaults:
        for r in defaulted:
            print(f"DEFAULT {r['kid']} android={r['android']['status']} by [{r['rules']['status_android'][1]}]"
                  f" kind={r['kind']} by [{r['rules']['kind'][1]}] | {r['feature']}")
    draft = sum(1 for m in messages.values() if m["bn_status"] == "draft")
    lines = [
        f"register: OK, {current['rows']} rows; version {version}; Python {sys.version.split()[0]}",
        f"ADR-17 baseline reproduced: Android rated {baseline['android.rated']} "
        f"(Full {baseline['android.Full']}, Fb-R {baseline['android.Fb-R']}, Fb-S {baseline['android.Fb-S']}, "
        f"NP {baseline['android.NP']}); Core {baseline['tier.Core']}, Standard {baseline['tier.Standard']}, "
        f"Advanced {baseline['tier.Advanced']}, Import-only {baseline['tier.Import-only']}, "
        f"Watch {baseline['tier.Watch']}, Native {baseline['tier.Native']}",
        f"current register: Core {current['tier.Core']} (of which ADR-18 moves "
        f"{current['core.phase.paused']} paused and {current['core.phase.after-v1.0']} after v1.0, "
        f"leaving {current['core.not_moved_by_adr18']}), Standard {current['tier.Standard']}, "
        f"Advanced {current['tier.Advanced']}; Android rated {current['android.rated']}; "
        f"JavaRosa provides {current['javarosa.provided']} (untested); "
        f"Bangla messages awaiting review: {draft}",
        f"rows whose Android rating came from a default rule (for the reviewer): {len(defaulted)}",
    ]
    if args.time_load:
        median, worst, size = time_load(args.out)
        lines.append(f"host load time (INDICATIVE ONLY, not the A03s): median {median:.2f} ms, "
                     f"max {worst:.2f} ms, {size} bytes")
    print("\n".join(lines))
    if args.summary:
        with args.summary.open("a", encoding="utf-8") as fh:
            fh.write("### Platform register (S-17-1)\n\n" + "\n".join(f"- {line}" for line in lines) + "\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())
