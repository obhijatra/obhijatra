#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Licence check for the npm packages of the design-token build (spike S-16-1; ADR-15 D11).

Plain English: Style Dictionary and the packages it needs are build-only tools (nothing from
them goes into the app). This script reads every package in design-tokens/package-lock.json,
reads the licence each installed package declares in its own package.json, and judges it with
the same rules as the app's licence gate (licensing/policy.yaml, through tools/licencegate).
It applies the stricter lists the policy uses for shipped code, so a build-only tool under any
licence outside the ALLOW and owner-approved lists fails until someone reviews it.

SPDX expressions are understood: "A AND B" needs both sides to pass. "A OR B" (a dual licence)
FAILS, even when one side is allowed: licensing/policy.yaml passes a dual licence only when the
election is recorded (evaluation.or_expression; review_a), and no record of elections for npm
packages exists yet. The message names the side that would be allowed, so the election can be
recorded with the owner's yes. No package in the lockfile uses a dual licence today.
The policy's npm name bans (for example npm:openpgp) also apply.
An optional package for another operating system (not installed here) is judged by the
licence its lockfile entry records; if that is missing, it fails.
Exits with status 1 if any package fails.
"""

import argparse
import collections
import fnmatch
import json
import pathlib
import re
import sys

import yaml

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "licencegate"))
from licencegate import PASSING, Policy  # noqa: E402  (shared rules with the app's licence gate)

TOKEN = re.compile(r"\s*(\(|\)|[A-Za-z0-9.+:-]+)")


class ExpressionError(ValueError):
    pass


def parse(text):
    """Parse an SPDX licence expression into nested tuples ('OR'|'AND', a, b) or ('ID', name)."""
    tokens, position = [], 0
    while position < len(text):
        match = TOKEN.match(text, position)
        if not match:
            if text[position:].strip() == "":
                break
            raise ExpressionError(f"cannot read licence expression '{text}'")
        tokens.append(match.group(1))
        position = match.end()
    stream = collections.deque(tokens)

    def expression():
        left = term()
        while stream and stream[0].upper() == "OR":
            stream.popleft()
            left = ("OR", left, term())
        return left

    def term():
        left = factor()
        while stream and stream[0].upper() == "AND":
            stream.popleft()
            left = ("AND", left, factor())
        return left

    def factor():
        if not stream:
            raise ExpressionError(f"licence expression '{text}' ends too early")
        item = stream.popleft()
        if item == "(":
            inner = expression()
            if not stream or stream.popleft() != ")":
                raise ExpressionError(f"unbalanced brackets in '{text}'")
            return inner
        if item in (")",) or item.upper() in ("AND", "OR", "WITH"):
            raise ExpressionError(f"unexpected '{item}' in '{text}'")
        if stream and stream[0].upper() == "WITH":
            stream.popleft()
            if not stream:
                raise ExpressionError(f"'WITH' needs an exception name in '{text}'")
            return ("ID", f"{item} WITH {stream.popleft()}")
        return ("ID", item)

    tree = expression()
    if stream:
        raise ExpressionError(f"unexpected '{stream[0]}' in '{text}'")
    return tree


def judge(policy, tree):
    """Return (passed, explanation)."""
    if tree[0] == "ID":
        verdict = policy.classify(tree[1])
        return verdict in PASSING, f"{tree[1]} ({verdict})"
    left, right = judge(policy, tree[1]), judge(policy, tree[2])
    if tree[0] == "AND":
        return left[0] and right[0], f"{left[1]} AND {right[1]}"
    allowed = [side[1] for side in (left, right) if side[0]]
    hint = f"; {allowed[0]} would be allowed" if allowed else "; neither side is allowed"
    return False, (f"REVIEW-A: dual licence {left[1]} OR {right[1]} needs a recorded election "
                   f"(licensing/policy.yaml, evaluation.or_expression){hint}")


def declared_licence(package_json):
    """The licence a package.json declares, as an SPDX expression string, or None."""
    value = package_json.get("license")
    if isinstance(value, dict):
        value = value.get("type")
    if value is None and isinstance(package_json.get("licenses"), list):
        names = [item.get("type") if isinstance(item, dict) else item for item in package_json["licenses"]]
        names = [n for n in names if isinstance(n, str)]
        value = " AND ".join(f"({n})" for n in names) if names else None
    return value if isinstance(value, str) and value.strip() else None


def npm_bans(policy_data):
    bans = []
    for ban in policy_data.get("named_bans") or []:
        match = ban.get("match", "")
        if match.startswith("npm:"):
            name, _, minimum = match[len("npm:"):].partition(" >= ")
            bans.append((name.strip(), int(minimum) if minimum.strip().isdigit() else None,
                         ban.get("name", match), ban["reason"]))
    return bans


def banned(bans, name, version):
    for pattern, minimum_major, label, reason in bans:
        if fnmatch.fnmatchcase(name, pattern):
            major = re.match(r"(\d+)", version or "")
            if minimum_major is None or (major and int(major.group(1)) >= minimum_major):
                return f"{label}: {reason}"
    return None


def check(lockfile, node_modules, policy, bans):
    """Return a list of result dicts, one per package."""
    lock = json.loads(pathlib.Path(lockfile).read_text(encoding="utf-8"))
    packages = lock.get("packages") or {}
    results = []
    for path, entry in sorted(packages.items()):
        if not path or entry.get("link"):
            continue
        name = path.rsplit("node_modules/", 1)[-1]
        version = entry.get("version", "?")
        result = {"package": f"{name}@{version}", "path": path}
        manifest_path = pathlib.Path(node_modules).parent / path / "package.json"
        locked = entry.get("license")
        if manifest_path.is_file():
            installed = declared_licence(json.loads(manifest_path.read_text(encoding="utf-8")))
        elif entry.get("optional"):
            # An optional package for another operating system is not installed here; judge
            # the licence the lockfile records for it.
            installed = locked
        else:
            result.update(passed=False, reason=f"not installed at {manifest_path} (run npm ci first)")
            results.append(result)
            continue
        ban = banned(bans, name, version)
        if ban:
            result.update(passed=False, reason=f"NAMED-BAN {ban}")
        elif installed is None:
            result.update(passed=False, reason="NO-LICENCE: the package declares no licence")
        elif locked is not None and locked != installed:
            result.update(passed=False, reason=f"the lockfile says '{locked}' but the installed package says '{installed}'")
        else:
            try:
                passed, why = judge(policy, parse(installed))
                result.update(passed=passed, reason=why, licence=installed)
            except ExpressionError as error:
                result.update(passed=False, reason=f"UNKNOWN: {error}")
        results.append(result)
    return results


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("--lockfile", default="design-tokens/package-lock.json")
    parser.add_argument("--node-modules", default="design-tokens/node_modules")
    parser.add_argument("--policy", default="licensing/policy.yaml")
    parser.add_argument("--exceptions", default="licensing/exceptions.yaml")
    parser.add_argument("--min-packages", type=int, default=1)
    parser.add_argument("--report", help="append a Markdown summary to this file")
    args = parser.parse_args(argv)
    with open(args.policy, encoding="utf-8") as handle:
        policy_data = yaml.safe_load(handle)
    with open(args.exceptions, encoding="utf-8") as handle:
        exception_data = yaml.safe_load(handle)
    policy = Policy(policy_data, exception_data)
    results = check(args.lockfile, args.node_modules, policy, npm_bans(policy_data))
    failed = [r for r in results if not r["passed"]]
    if len(results) < args.min_packages:
        failed.append({"package": "(none)", "reason": f"only {len(results)} packages found; expected at least "
                                                      f"{args.min_packages}"})
    counts = collections.Counter(r.get("licence", "?") for r in results if r["passed"])
    lines = ["## Design tokens: npm package licences", ""]
    lines.append(("**PASS:**" if not failed else "**FAIL:**") +
                 f" {len(results) - len([f for f in failed if f['package'] != '(none)'])} of {len(results)} "
                 "packages pass licensing/policy.yaml (build-only tools judged by the shipped-code lists).")
    lines += ["", "| Licence | Packages |", "|---|---|"]
    lines += [f"| {licence} | {count} |" for licence, count in sorted(counts.items())]
    if failed:
        lines += ["", "Failures:", ""] + [f"- `{r['package']}`: {r['reason']}" for r in failed]
    text = "\n".join(lines) + "\n"
    print(text)
    if args.report:
        with open(args.report, "a", encoding="utf-8") as handle:
            handle.write(text + "\n")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
