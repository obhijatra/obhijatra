#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Checks tracker/features.json, the honest list of what works on which platform.

Rules: every feature of the register is there with its present name and no other; each platform says
failing, passing or not-applicable; not-applicable gives a reason; passing names at least one
automated test that exists, written "path/to/file::title of the test", in a file of the right kind:

  server   ..._test.go            a Test function or a title in t.Run
  web      ....test.ts, .spec.ts  the title in it() or test()
  ios      ....spec.ts            the same with "::webkit" after it: the test ran in Safari's engine
  android  a .kt file in src/test or src/androidTest    a function marked @Test

A test that is commented out, skipped or still to do does not count.

  python3 tracker/check.py            check, print the totals
  python3 tracker/check.py --add      add entries for new register rows (all failing)
"""

import json
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
PLATFORMS = ("server", "web", "ios", "android")
STATUSES = ("failing", "passing", "not-applicable")

# Which platforms a feature can apply to, by where the register says it appears.
WHERE = {
    "collect": ("web", "ios", "android"),
    "device": ("web", "ios", "android"),
    "console": ("server", "web"),
    "live": ("server", "web", "ios", "android"),
    "integration": ("server",),
    "import-only": ("web",),
}
NOT_HERE = "does not appear on this platform"

# Comments and texts in quotes, in Go, TypeScript and Kotlin alike.
QUOTED = re.compile(r"""//[^\n]*|/\*.*?\*/|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|`(?:\\.|[^`\\])*`""", re.DOTALL)
# Where a test gives its title, in code whose quoted texts are replaced by "0", "1" and so on.
GO = re.compile(r"""^func (Test[^a-z(]\w*)\(\w+ \*testing\.T\)|\bt\.Run\(("\d+")""", re.MULTILINE)
TYPESCRIPT = re.compile(r"""(?<![\w.$])(?:it|test)(?:\.(?:each|for)\b[^;]*?\))?\s*\(\s*("\d+")""")
# The first half takes an ignored function away, so that its @Test is not found.
KOTLIN = re.compile(r"""@(?:Ignore|Disabled)\b[^{}]*?\bfun\b"""
                    r"""|@Test\b(?:(?!@Ignore|@Disabled|\bfun\b)[^{}])*\bfun\s+(\w+|"\d+")\s*\(""")
TESTS = {
    "server": (re.compile(r"_test\.go$"), GO),
    "web": (re.compile(r"\.(test|spec)\.ts$"), TYPESCRIPT),
    "ios": (re.compile(r"\.spec\.ts$"), TYPESCRIPT),
    "android": (re.compile(r"/src/(test|androidTest)/.*\.kt$"), KOTLIN),
}


def new_entry(row):
    """The first entry of a feature: failing wherever it can apply."""
    entry = {"name": row["feature"], "tier": row["tier"]}
    reasons = {}
    for platform in PLATFORMS:
        if row["surface"] == "watch":
            reasons[platform] = "watched for the future, not planned"
        elif platform not in WHERE[row["surface"]] and not (platform == "server" and row["kind"] == "server"):
            reasons[platform] = NOT_HERE
        elif platform == "android" and row["android"]["status"] in ("n/a", "NP"):
            reasons[platform] = "register: not in the Android app"
        entry[platform] = "not-applicable" if platform in reasons else "failing"
    if reasons:
        entry["reasons"] = reasons
    return entry


def test_titles(code, pattern):
    quoted = []

    def number(match):
        if match[0].startswith("/"):
            return " "
        quoted.append(re.sub(r"\\(.)", r"\1", match[0][1:-1]))
        return f'"{len(quoted) - 1}"'

    code = QUOTED.sub(number, code)
    found = [match[match.lastindex] for match in pattern.finditer(code) if match.lastindex]
    return {quoted[int(title[1:-1])] if title.startswith('"') else title for title in found}


def evidence_problem(root, platform, item):
    path, separator, title = item.partition("::")
    if platform == "ios":
        title, separator, engine = title.rpartition("::")
        if engine != "webkit":
            return f"'{item}' does not end in ::webkit"
    if not separator or not title.strip():
        return f"'{item}' is not written as path::title of the test"
    kind, pattern = TESTS[platform]
    file = (root / path).resolve()
    if root.resolve() not in file.parents or not file.is_file():
        return f"there is no file {path}"
    if not kind.search(path):
        return f"{path} is not a test file for {platform}"
    if title not in test_titles(file.read_text(encoding="utf-8"), pattern):
        return f"{path} has no test '{title}'"
    return None


def check(root, register, features):
    problems = []
    rows = {row["kid"]: row for row in register["rows"]}
    for kid in rows:
        if kid not in features:
            problems.append(f"{kid}: missing")
    for kid, entry in features.items():
        if kid not in rows:
            problems.append(f"{kid}: not in the register")
            continue
        for key, want in (("name", rows[kid]["feature"]), ("tier", rows[kid]["tier"])):
            if entry.get(key) != want:
                problems.append(f"{kid}: {key} differs from the register")
        for platform in PLATFORMS:
            status = entry.get(platform)
            if status not in STATUSES:
                problems.append(f"{kid}: {platform} has no valid status")
            elif status == "not-applicable" and not entry.get("reasons", {}).get(platform):
                problems.append(f"{kid}: {platform} is not-applicable without a reason")
            elif status == "passing":
                evidence = entry.get("evidence", {}).get(platform, [])
                if not evidence:
                    problems.append(f"{kid}: {platform} is passing without evidence")
                for item in evidence:
                    problem = evidence_problem(root, platform, item)
                    if problem:
                        problems.append(f"{kid}: {platform}: {problem}")
    return problems


def totals(features):
    lines = ["| Platform | Passing | Failing | Not applicable |", "|---|---|---|---|"]
    for platform in PLATFORMS:
        count = {status: sum(entry.get(platform) == status for entry in features.values()) for status in STATUSES}
        lines.append(f"| {platform} | {count['passing']} | {count['failing']} | {count['not-applicable']} |")
    return "\n".join(lines)


def save(path, features):
    body = ",\n".join(f"{json.dumps(kid)}: {json.dumps(features[kid], ensure_ascii=False)}" for kid in sorted(features))
    path.write_text("{\n" + body + "\n}\n", encoding="utf-8")


def main(argv):
    register = json.loads((ROOT / "register/register.json").read_text(encoding="utf-8"))
    path = ROOT / "tracker/features.json"
    features = json.loads(path.read_text(encoding="utf-8")) if path.exists() else {}
    if "--add" in argv:
        for row in register["rows"]:
            features.setdefault(row["kid"], new_entry(row))
        save(path, features)
    problems = check(ROOT, register, features)
    for problem in problems:
        print("error:", problem, file=sys.stderr)
    print(totals(features))
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
