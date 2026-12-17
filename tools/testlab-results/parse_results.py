#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Firebase Test Lab result parser (build plan section 4.1, Wave 0, "Device harness").

Plain English: reads what a Test Lab run leaves behind and prints one line per phone (model,
Android API level, outcome, time taken, tests, crashes and "not responding" errors), plus a
machine-readable JSON summary. It exits with status 1 if any phone did not pass.

This folder is deliberately NOT tools/testlab/: a merge to main that changes anything under
tools/testlab/ starts a real Test Lab run (testlab.yml's push paths). A test checks this.

Inputs (at least --outcomes or --junit):
  --outcomes FILE  the JSON list that `gcloud firebase test android run --format=json` prints:
                   normally one entry per phone with `axis_value` (model-version-locale-
                   orientation), `outcome` (Passed, Flaky, Failed, Inconclusive or Skipped) and
                   `test_details`. gcloud falls back to one entry per test step when Test Lab
                   gives no per-phone summary, so a phone can appear more than once; the worst
                   outcome then counts. Shape checked against the gcloud 595.0.0 source
                   (results_summary.py) and a real run (S-18-0, 16 December 2026).
  --junit PATH     a JUnit XML file, or a folder searched for *.xml (repeatable). Instrumentation
                   tests leave one per phone in Test Lab's results bucket, in a folder named like
                   the phone (for example a03su-33-en-portrait/test_result_1.xml: the layout in
                   Firebase's CI codelab of April 2022, whose page now shows only a shut-down
                   notice, so UNVERIFIED). Whether Robo tests leave one is UNVERIFIED (Firebase's
                   Robo page, read 16 December 2026, does not say). A file that declares a
                   DOCTYPE or an entity is refused, whatever its text encoding.
  --log FILE       what gcloud printed while it waited (testlab.log): how long the phones took to
                   become free and how long they ran. Test Lab prints this for the whole run, not
                   per phone, and only to the nearest poll (about 12 seconds).
  --models FILE    optional: `gcloud firebase test android models list --format=json`, to show
                   each phone's name (a03su becomes "Samsung Galaxy A03s").
  --expect SPEC    optional, repeatable: a phone that must have a result, either as an axis value
                   (a03su-33-en-portrait) or as gcloud's --device text
                   (model=a03su,version=33,locale=en,orientation=portrait). Only the keys model
                   (required), version, locale and orientation are accepted.

Outputs: a plain table on standard output; --json FILE (or - for standard output) for the JSON
summary; --summary FILE appends a Markdown table (for example to $GITHUB_STEP_SUMMARY).

Exit status: 0 every phone passed (gcloud also counts "Flaky" as passed); 1 any phone failed,
was inconclusive, was skipped, had an unknown outcome or is missing, or nothing ran;
2 an input could not be read or was refused.

Not reported: Robo's "screens visited" count. Firebase's console shows it ("Robo test" page,
read 16 December 2026). gcloud's outputs have no such field. The Tool Results API (revision
20261215) has no direct count either, but executions.clusters.list returns screenshot clusters
whose screens might give an equivalent number (UNVERIFIED); fetching them would need a change to
the protected testlab.yml.
"""

import argparse
import json
import pathlib
import re
import sys
import xml.etree.ElementTree as ElementTree
from xml.parsers import expat

SCHEMA = "obhijatra.testlab-summary/1"
PASSING = ("Passed", "Flaky")
# When a phone has several entries, the worst counts. Any other outcome ranks just below Failed.
OUTCOME_RANK = {"Passed": 0, "Flaky": 1, "Skipped": 2, "Inconclusive": 3, "Failed": 5}
UNKNOWN_RANK = 4
EXPECT_KEYS = ("model", "version", "locale", "orientation")
OUTCOME_REASONS = {
    "Failed": "failed",
    "Inconclusive": "inconclusive (often a Test Lab fault; run it again)",
    "Skipped": "skipped: the test did not run on this phone",
}
# gcloud's own detail texts (results_summary.py in gcloud 595.0.0).
APP_CRASH = "Application crashed"
NATIVE_CRASH = "Native crash"
# Words in JUnit failure messages. UNVERIFIED: no real Test Lab JUnit file with a crash or an
# ANR has been seen yet; the patterns follow the usual Android instrumentation wording.
CRASH_TEXT = re.compile(r"Process crashed|has crashed|FATAL EXCEPTION|Native crash", re.IGNORECASE)
ANR_TEXT = re.compile(r"\bANR\b|Application Not Responding|isn't responding", re.IGNORECASE)
# model-version-locale-orientation; model IDs may contain hyphens (for example dm1q-SM-S911U),
# so the model is everything before the last three parts. A folder may add a suffix
# (for example _rerun_1), which is ignored.
AXIS = re.compile(
    r"^(?P<model>.+)-(?P<version>\d+|\?)-(?P<locale>[^-]+)-(?P<orientation>portrait|landscape|\?)"
    r"(?P<suffix>[-_].*)?$")
STATUS_LINE = re.compile(r"(\d{2}):(\d{2}):(\d{2}) Test matrix status: (.*)")
SINGLE_LINE = re.compile(r"(\d{2}):(\d{2}):(\d{2}) Test is ([A-Za-z* ]+?)\s*$")
STATE_COUNT = re.compile(r"([A-Za-z*][A-Za-z* ]*?):(\d+)")
UNSUPPORTED = re.compile(r"\[OS-version (\S+) on (\S+)\]")
FINAL_STATES = ("Finished", "Error", "Unsupported", "Incompatible Environment",
                "Incompatible Architecture", "Cancelled", "Invalid")


class InputError(Exception):
    """An input file is missing, malformed or refused."""


def parse_axis(text, allow_suffix=False):
    match = AXIS.match(text)
    if not match or (match.group("suffix") and not allow_suffix):
        return None
    version = match.group("version")
    return {
        "axis": text[:match.start("suffix")] if match.group("suffix") else text,
        "model": match.group("model"),
        "api_level": int(version) if version.isdigit() else None,
        "locale": match.group("locale"),
        "orientation": match.group("orientation"),
    }


def new_device(axis):
    parsed = parse_axis(axis) or {"axis": axis, "model": axis, "api_level": None,
                                  "locale": None, "orientation": None}
    parsed.update({"model_name": None, "outcome": None, "details": None, "verdict": None,
                   "reasons": [], "duration_seconds": None, "tests": None, "crashes": None,
                   "anrs": None, "native_crash": False, "junit_files": []})
    return parsed


def read_json(path):
    try:
        return json.loads(pathlib.Path(path).read_text(encoding="utf-8"))
    except (OSError, UnicodeDecodeError, json.JSONDecodeError) as error:
        raise InputError(f"{path}: cannot read JSON ({error})") from error


def read_outcomes(path, devices):
    data = read_json(path)
    if not isinstance(data, list):
        raise InputError(f"{path}: expected a JSON list, one entry per phone")
    for entry in data:
        if not isinstance(entry, dict) or not isinstance(entry.get("axis_value"), str) \
                or not isinstance(entry.get("outcome"), str):
            raise InputError(f"{path}: every entry needs the text fields axis_value and outcome")
        device = devices.setdefault(entry["axis_value"], new_device(entry["axis_value"]))
        outcome = entry["outcome"]
        if device["outcome"] is None or rank(outcome) > rank(device["outcome"]):
            device["outcome"] = outcome  # the worst entry for this phone counts
        details = entry.get("test_details")
        text = details if isinstance(details, str) else ""
        if text and text != device["details"]:
            device["details"] = f"{device['details']}; {text}" if device["details"] else text
        if APP_CRASH in text:
            device["crashes"] = (device["crashes"] or 0) + 1
        elif device["crashes"] is None and (outcome in PASSING or outcome == "Failed"):
            device["crashes"] = 0
        device["native_crash"] = device["native_crash"] or NATIVE_CRASH in text


def rank(outcome):
    return OUTCOME_RANK.get(outcome, UNKNOWN_RANK)


def junit_files(path):
    path = pathlib.Path(path)
    if path.is_dir():
        return sorted(item for item in path.rglob("*.xml") if item.is_file())
    if path.is_file():
        return [path]
    raise InputError(f"{path}: no such file or folder")


def read_junit(path):
    """Return test counts, time and crash/ANR counts for one JUnit XML file."""
    try:
        data = path.read_bytes()
    except OSError as error:
        raise InputError(f"{path}: cannot read ({error})") from error
    refuse_doctype(path, data)
    try:
        root = ElementTree.fromstring(data)
    except ElementTree.ParseError as error:
        raise InputError(f"{path}: not valid XML ({error})") from error
    if root.tag == "testsuite":
        suites = [root]
    elif root.tag == "testsuites":
        suites = root.findall("testsuite")
    else:
        raise InputError(f"{path}: not a JUnit file (root element <{root.tag}>)")
    result = {"total": 0, "failed": 0, "errors": 0, "skipped": 0, "flaky": 0,
              "seconds": 0.0, "crashes": 0, "anrs": 0, "names": []}
    for suite in suites:
        cases = suite.findall("testcase")
        result["names"].append(suite.get("name") or "")
        result["total"] += len(cases)
        suite_time = number(suite.get("time"))
        case_time = 0.0
        for case in cases:
            case_time += number(case.get("time")) or 0.0
            problem = case.find("failure")
            error = case.find("error")
            if problem is not None:
                result["failed"] += 1
            if error is not None:
                result["errors"] += 1
            if case.find("skipped") is not None:
                result["skipped"] += 1
            if (case.get("flaky") or "").lower() == "true":
                result["flaky"] += 1
            for item in (problem, error):
                if item is not None:
                    text = (item.get("message") or "") + " " + (item.text or "")
                    result["crashes"] += 1 if CRASH_TEXT.search(text) else 0
                    result["anrs"] += 1 if ANR_TEXT.search(text) else 0
        result["flaky"] = max(result["flaky"], int(number(suite.get("flakes")) or 0))
        result["seconds"] += suite_time if suite_time is not None else case_time
    return result


def refuse_doctype(path, data):
    """Refuse a DOCTYPE or entity declaration. The XML parser itself looks, so a text encoding
    such as UTF-16 cannot hide one (a plain byte search could miss it)."""
    def refuse(*_):
        raise InputError(f"{path}: refused, because it declares a DOCTYPE or an entity")
    checker = expat.ParserCreate()
    checker.StartDoctypeDeclHandler = refuse
    checker.EntityDeclHandler = refuse
    try:
        checker.Parse(data, True)
    except expat.ExpatError as error:
        raise InputError(f"{path}: not valid XML ({error})") from error


def number(text):
    try:
        return float(text) if text not in (None, "") else None
    except ValueError:
        return None


def device_for_folder(path):
    """The phone a JUnit file belongs to, from the nearest folder named like a phone."""
    for part in reversed(path.parts[:-1]):
        parsed = parse_axis(part, allow_suffix=True)
        if parsed:
            return parsed["axis"]
    return None


def add_junit(paths, devices):
    for given in paths:
        for path in junit_files(given):
            result = read_junit(path)
            axis = device_for_folder(path)
            if axis is None:  # then by the test suite's name
                axis = next((name for name in result["names"] if parse_axis(name)), None)
            if axis is None:
                axis = f"unknown phone ({path.name})"
            device = devices.setdefault(axis, new_device(axis))
            device["junit_files"].append(str(path))
            tests = device["tests"] or {"total": 0, "failed": 0, "errors": 0, "skipped": 0,
                                        "flaky": 0}
            for key in tests:
                tests[key] += result[key]
            device["tests"] = tests
            device["duration_seconds"] = round((device["duration_seconds"] or 0.0)
                                               + result["seconds"], 3)
            device["crashes"] = (device["crashes"] or 0) + result["crashes"]
            device["anrs"] = (device["anrs"] or 0) + result["anrs"]


def read_log(path):
    """Waiting and running times of the whole run, from gcloud's progress lines."""
    try:
        text = pathlib.Path(path).read_text(encoding="utf-8", errors="replace")
    except OSError as error:
        raise InputError(f"{path}: cannot read ({error})") from error
    points = []  # (seconds since midnight, {state: count})
    day = 0
    previous = None
    for line in re.split(r"[\r\n]+", text):
        line = line.strip()
        match = STATUS_LINE.search(line)
        single = SINGLE_LINE.search(line) if not match else None
        if not match and not single:
            continue
        found = match or single
        seconds = int(found.group(1)) * 3600 + int(found.group(2)) * 60 + int(found.group(3))
        if previous is not None and seconds + day < previous:
            day += 86400  # the run went past midnight
        seconds += day
        previous = seconds
        if match:
            counts = {state.strip(): int(count) for state, count in STATE_COUNT.findall(match.group(4))}
        else:
            counts = {single.group(4).strip(): 1}
        points.append((seconds, counts))
    unsupported = sorted({f"{model} (API {version})" for version, model in UNSUPPORTED.findall(text)})
    complete = re.search(r"testing complete\.", text, re.IGNORECASE) is not None
    if not points:
        return {"complete": complete, "waiting_seconds": None, "running_seconds": None,
                "total_seconds": None, "final_states": {}, "unsupported": unsupported}
    start = points[0][0]
    running = next((seconds for seconds, counts in points if counts.get("Running")), None)
    end = next((seconds for seconds, counts in points
                if counts and all(state in FINAL_STATES for state in counts)), None)
    return {
        "complete": complete,
        "waiting_seconds": (running - start) if running is not None else None,
        "running_seconds": (end - running) if end is not None and running is not None else None,
        "total_seconds": (end - start) if end is not None else None,
        "final_states": points[-1][1],
        "unsupported": unsupported,
    }


def read_models(path):
    data = read_json(path)
    if not isinstance(data, list):
        raise InputError(f"{path}: expected the JSON list of models")
    names = {}
    for entry in data:
        if isinstance(entry, dict) and isinstance(entry.get("id"), str):
            name = " ".join(str(entry[key]) for key in ("manufacturer", "name") if entry.get(key))
            names[entry["id"]] = name or None
    return names


def parse_expect(spec):
    if "=" in spec:
        wanted = {}
        for part in spec.split(","):
            key, _, value = part.partition("=")
            key, value = key.strip(), value.strip()
            if key not in EXPECT_KEYS or not value or key in wanted:
                # A misspelt or empty key would otherwise match every phone, silently.
                raise InputError(f"--expect {spec}: '{part}' is not one of "
                                 f"{', '.join(k + '=...' for k in EXPECT_KEYS)} (each once, with a value)")
            wanted[key] = value
        if "model" not in wanted:
            raise InputError(f"--expect {spec}: model=... is required")
        if "version" in wanted and not wanted["version"].isdigit():
            raise InputError(f"--expect {spec}: version must be an API level number")
        result = {"model": wanted["model"]}
        if "version" in wanted:
            result["api_level"] = int(wanted["version"])
        for key in ("locale", "orientation"):
            if key in wanted:
                result[key] = wanted[key]
        return result
    parsed = parse_axis(spec)
    if not parsed:
        raise InputError(f"--expect {spec}: not an axis value or a model=...,version=... list")
    return {key: parsed[key] for key in ("model", "api_level", "locale", "orientation")}


def judge(devices, outcomes_given, matrix, expected):
    problems = []
    for device in devices.values():
        reasons = device["reasons"]
        outcome = device["outcome"]
        tests = device["tests"]
        if outcome is None and outcomes_given:
            reasons.append("JUnit results for a phone that is not in Test Lab's outcome list")
        elif outcome is None:
            # JUnit results only: judge by the tests themselves.
            if tests["failed"] or tests["errors"]:
                device["outcome"] = "Failed"
            elif tests["total"] - tests["skipped"] <= 0:
                device["outcome"] = "Inconclusive"
            else:
                device["outcome"] = "Passed"
        outcome = device["outcome"]
        if outcome in OUTCOME_REASONS:
            reasons.append(OUTCOME_REASONS[outcome])
        elif outcome is not None and outcome not in PASSING:
            reasons.append(f"unknown outcome '{outcome}'")
        if tests and tests["total"] - tests["skipped"] <= 0:
            reasons.append("no test ran (its JUnit results hold no test that was run)")
        # Not for Flaky: a flaky phone's JUnit results may include its failed attempt (UNVERIFIED).
        if outcome == "Passed" and tests and (tests["failed"] or tests["errors"]):
            reasons.append(f"JUnit shows {tests['failed'] + tests['errors']} failed tests "
                           "although Test Lab said Passed")
        if device["crashes"]:
            reasons.append("the app crashed")
        if device["anrs"]:
            reasons.append("the app stopped responding (ANR)")
        device["verdict"] = "fail" if reasons else "pass"
        problems += [f"{device['axis']}: {reason}" for reason in reasons]
    if not devices:
        problems.append("no phone results found: nothing ran, or the wrong files were given")
    for wanted in expected:
        if not any(all(device.get(key) == value for key, value in wanted.items())
                   for device in devices.values()):
            label = ", ".join(f"{key} {value}" for key, value in wanted.items())
            problems.append(f"asked for a phone ({label}) but no result came back for it")
    if matrix is not None:
        if not matrix["complete"]:
            problems.append("the log ends before Test Lab said testing was complete")
        for state, count in matrix["final_states"].items():
            if state != "Finished":
                problems.append(f"the log's last status shows {count} test(s) in state '{state}'")
        for item in matrix["unsupported"]:
            problems.append(f"Test Lab could not run on {item} (not supported)")
    return problems


def cell(value, missing="-"):
    return missing if value is None else str(value)


def rows(devices):
    table = []
    for device in sorted(devices.values(), key=lambda item: item["axis"]):
        phone = device["model"]
        if device["model_name"]:
            phone = f"{phone} ({device['model_name']})"
        tests = device["tests"]
        tests_text = "-" if tests is None else (
            f"{tests['total'] - tests['failed'] - tests['errors'] - tests['skipped']} of "
            f"{tests['total']} passed")
        seconds = device["duration_seconds"]
        crashes = cell(device["crashes"], "?")
        if device["native_crash"]:
            crashes += " (+ native crash)"
        table.append([
            phone,
            cell(device["api_level"], "?"),
            cell(device["outcome"], "none"),
            "-" if seconds is None else f"{seconds:.1f} s",
            tests_text,
            crashes,
            cell(device["anrs"], "n/a"),
            "; ".join(device["reasons"]) or "",
        ])
    return table


HEADER = ["Phone", "API", "Outcome", "Time", "Tests", "Crashes", "ANRs", "Problems"]


def plain_table(summary):
    table = [HEADER] + rows(summary["_devices"])
    widths = [max(len(row[index]) for row in table) for index in range(len(HEADER))]
    lines = ["  ".join(value.ljust(widths[index]) for index, value in enumerate(row)).rstrip()
             for row in table]
    lines.insert(1, "  ".join("-" * width for width in widths))
    lines += footer(summary)
    return "\n".join(lines)


def markdown(summary):
    lines = ["### Test Lab results (parsed)", "",
             "| " + " | ".join(HEADER) + " |", "|" + "---|" * len(HEADER)]
    lines += ["| " + " | ".join(value.replace("|", "/") for value in row) + " |"
              for row in rows(summary["_devices"])]
    lines += [""] + [f"- {line}" for line in footer(summary)]
    return "\n".join(lines) + "\n"


def footer(summary):
    lines = []
    matrix = summary["matrix"]
    if matrix and matrix["total_seconds"] is not None:
        lines.append(f"Whole run (from the log, to within about 12 s): waited "
                     f"{cell(matrix['waiting_seconds'])} s for phones, ran "
                     f"{cell(matrix['running_seconds'])} s, {matrix['total_seconds']} s in all.")
    if any(device["anrs"] is None for device in summary["_devices"].values()):
        lines.append("ANRs n/a: Test Lab's outcome list does not report them; only JUnit "
                     "results can (crash and ANR wording in JUnit is UNVERIFIED).")
    lines.append("Robo's 'screens visited' count: see the Firebase console (gcloud's outputs "
                 "do not carry it).")
    for problem in summary["problems"]:
        lines.append(f"PROBLEM: {problem}")
    lines.append("Result: " + ("every phone passed." if summary["verdict"] == "pass"
                               else "NOT passed (see the problems above)."))
    return lines


def build_summary(args):
    devices = {}
    outcomes_given = bool(args.outcomes)
    sources = {"outcomes": args.outcomes, "junit": args.junit or [], "log": args.log,
               "models": args.models}
    if args.outcomes:
        read_outcomes(args.outcomes, devices)
    add_junit(args.junit or [], devices)
    names = read_models(args.models) if args.models else {}
    for device in devices.values():
        device["model_name"] = names.get(device["model"])
    matrix = read_log(args.log) if args.log else None
    expected = [parse_expect(spec) for spec in (args.expect or [])]
    problems = judge(devices, outcomes_given, matrix, expected)
    verdict = "fail" if problems else "pass"
    return {
        "schema": SCHEMA,
        "verdict": verdict,
        "exit_code": 0 if verdict == "pass" else 1,
        "devices": [dict(device) for device in sorted(devices.values(), key=lambda item: item["axis"])],
        "matrix": matrix,
        "problems": problems,
        "sources": sources,
        "_devices": devices,
    }


def main(argv=None):
    parser = argparse.ArgumentParser(description="Summarise Firebase Test Lab results per phone")
    parser.add_argument("--outcomes", help="JSON list printed by gcloud firebase test android run --format=json")
    parser.add_argument("--junit", action="append", help="JUnit XML file or folder (repeatable)")
    parser.add_argument("--log", help="gcloud's progress output (testlab.log)")
    parser.add_argument("--models", help="gcloud firebase test android models list --format=json")
    parser.add_argument("--expect", action="append", help="a phone that must have a result (repeatable)")
    parser.add_argument("--json", help="write the JSON summary here (- for standard output)")
    parser.add_argument("--summary", help="append a Markdown table here (for example $GITHUB_STEP_SUMMARY)")
    args = parser.parse_args(argv)
    if not args.outcomes and not args.junit:
        parser.error("give --outcomes, --junit or both")
    try:
        summary = build_summary(args)
    except InputError as error:
        print(f"parse_results: {error}", file=sys.stderr)
        return 2
    public = {key: value for key, value in summary.items() if not key.startswith("_")}
    if args.json == "-":
        print(json.dumps(public, indent=2))
    else:
        print(plain_table(summary))
        if args.json:
            pathlib.Path(args.json).write_text(json.dumps(public, indent=2) + "\n", encoding="utf-8")
    if args.summary:
        with open(args.summary, "a", encoding="utf-8") as handle:
            handle.write(markdown(summary))
    return summary["exit_code"]


if __name__ == "__main__":
    sys.exit(main())
