#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Any-seed check for the colour pipeline (spike S-16-1; test AX-02 as reworded on 16 December 2026).

Plain English: AX-02 says "any seed, even pale yellow, becomes readable colours, and a
pale-yellow colour used directly (for example as a tone override) is rejected with readable
reasons". For each seed given (CI uses the pale yellows #FFF59D and #FFFF00), this script
copies design-tokens/ into a temporary folder, puts the seed into the copy's colour-seed.json,
runs the real colour generator (gen-colours.mjs) and the real Style Dictionary build
(build.mjs) there, and runs the real contrast gate (check_contrast.py) on the result.
It passes only if, for every seed:
  1. the gate finds 0 failures in all four colour schemes (light, dark, light-hc, dark-hc),
     with every pair checked in every scheme;
  2. the main colour (primary) differs from the seed in every scheme, and in both light
     schemes it is darker than the seed: the generator chose a readable lightness instead of
     using the pale seed as it is;
  3. the gate is shown to be working: the same copy, with the seed put directly in place of
     the main colour in every scheme (what a hand-set tone override could do), is rebuilt, and
     the gate must reject it in both light schemes, naming the text pair "primary on surface"
     with its ratio. If the gate were broken so that it let such a colour through, this fails.
The committed seed, colours and outputs are never changed: the SHA-256 fingerprints of every
file in design-tokens/ (except node_modules/) are compared before and after the run.

Usage (from the repository root, after `npm ci --ignore-scripts` in design-tokens/):
  check_any_seed.py --seed '#FFF59D' --seed '#FFFF00' [--pairs FILE] [--report FILE]
Exits 0 if everything passes, 1 if anything fails, 2 if it cannot run.
Standard library only; needs Node.js on the PATH.
"""

import argparse
import hashlib
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import check_contrast  # noqa: E402

ROOT = HERE.parent.parent
TOKENS = ROOT / "design-tokens"
HEX = re.compile(r"^#[0-9A-Fa-f]{6}$")
# Pale yellow on a near-white page is unreadable, so these are the schemes where the seed used
# directly must be rejected. On the dark schemes a pale colour is readable, so no rejection is
# expected there.
LIGHT_SCHEMES = ("light", "light-hc")
PRIMARY = check_contrast.key("color-primary")


class CannotRun(Exception):
    """Something outside the check went wrong (no Node.js, no node_modules, a build error)."""


def fingerprints(folder):
    """SHA-256 of every file under design-tokens/, except node_modules/."""
    found = {}
    for directory, subfolders, files in os.walk(folder):
        subfolders[:] = sorted(name for name in subfolders if name != "node_modules")
        for name in sorted(files):
            path = pathlib.Path(directory, name)
            found[path.relative_to(folder).as_posix()] = hashlib.sha256(path.read_bytes()).hexdigest()
    return found


def node(folder, *args):
    """Run a Node.js script inside the temporary copy; return everything it printed."""
    try:
        done = subprocess.run(["node", *args], cwd=folder, capture_output=True, text=True, check=False)
    except OSError as error:
        raise CannotRun(f"cannot start Node.js: {error}") from error
    output = (done.stdout + done.stderr).strip()
    if done.returncode != 0:
        raise CannotRun(f"`node {' '.join(args)}` failed in the temporary copy (status {done.returncode}):\n{output}")
    return output


def make_copy(temp, seed):
    """Copy design-tokens/ (without node_modules/ and build/) and put the seed in the copy."""
    copy = temp / "design-tokens"
    shutil.copytree(TOKENS, copy, ignore=shutil.ignore_patterns("node_modules", "build"))
    # The installed packages are linked, not copied (about 67 MB); nothing writes into them.
    (copy / "node_modules").symlink_to(TOKENS / "node_modules", target_is_directory=True)
    seed_file = copy / "colour-seed.json"
    data = json.loads(seed_file.read_text(encoding="utf-8"))
    data["seed"] = seed
    seed_file.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")
    return copy


def use_seed_directly(copy, seed, schemes=tuple(check_contrast.SCHEMES)):
    """Put the seed itself in place of the main colour in the copy's generated colour files,
    as a hand-set tone override would."""
    for scheme in schemes:
        path = copy / "src" / "color" / f"{scheme}.tokens.json"
        data = json.loads(path.read_text(encoding="utf-8"))
        data["color"]["primary"]["$value"] = seed.upper()
        path.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")


def build(copy, out):
    node(copy, "build.mjs", "--out", str(out))


def primaries(out):
    """The main colour of each scheme as the app would get it (the Compose objects): 'RRGGBB'."""
    found = {}
    for scheme, (object_name, _, _) in check_contrast.SCHEMES.items():
        path = out / "compose" / f"{object_name}.kt"
        argb = check_contrast.read_compose(path).get(PRIMARY) if path.is_file() else None
        found[scheme] = argb[2:] if argb else None
    return found


def check_seed(seed, pairs, temp, tamper=None):
    """Run the generator, the build and the gate for one seed in a temporary copy.
    Return (problems, rows, rejection lines). `tamper(copy, seed)` is for the seeded traps only."""
    problems = []
    copy = make_copy(temp, seed)
    generated = node(copy, "gen-colours.mjs")
    if tamper:
        tamper(copy, seed)
    out = temp / "build"
    build(copy, out)
    gate_problems, results = check_contrast.check(out, pairs)
    problems += gate_problems
    for scheme, rows in results.items():
        if len(rows) != len(pairs):
            problems.append(f"{scheme}: only {len(rows)} of {len(pairs)} pairs were checked")
    seed_rgb = seed[1:].upper()
    rows = []
    for scheme, primary in primaries(out).items():
        if primary is None:
            problems.append(f"{scheme}: no main colour (primary) in the generated build")
            continue
        if primary == seed_rgb:
            problems.append(f"{scheme}: the main colour is the seed itself (#{seed_rgb}); the generator "
                            f"must choose a readable lightness")
        elif scheme in LIGHT_SCHEMES and check_contrast.luminance(primary) >= check_contrast.luminance(seed_rgb):
            problems.append(f"{scheme}: the main colour #{primary} is not darker than the pale seed #{seed_rgb}")
        scheme_rows = results.get(scheme, [])
        text = [r[5] for r in scheme_rows if r[0] == "text"]
        boundary = [r[5] for r in scheme_rows if r[0] == "boundary"]
        on_surface = next((r[5] for r in scheme_rows if r[0] == "text" and r[1:3] == ("primary", "surface")), None)
        rows.append((scheme, primary, on_surface, min(text, default=None), min(boundary, default=None),
                     sum(1 for r in scheme_rows if not r[6])))
    # Part 3: the seed used directly must be rejected, with the pair and the ratio named.
    use_seed_directly(copy, seed)
    direct = temp / "build-seed-used-directly"
    build(copy, direct)
    direct_problems, _ = check_contrast.check(direct, pairs)
    rejections = []
    for scheme in LIGHT_SCHEMES:
        reason = next((p for p in direct_problems if p.startswith(f"{scheme}: text pair primary on surface is ")), None)
        if reason is None:
            problems.append(f"{scheme}: the contrast gate did not reject the seed #{seed_rgb} used directly as the "
                            f"main colour (expected the text pair 'primary on surface' below 4.5:1), so the gate "
                            f"is not working")
        else:
            rejections.append(reason)
    return problems, rows, rejections, generated


def ratio(value):
    return "-" if value is None else f"{check_contrast.floor2(value):.2f}:1"


def report(outcomes, pairs, changed):
    lines = ["## Design tokens: any seed gives readable colours (AX-02)", ""]
    failed = changed or any(problems for _, problems, _, _, _ in outcomes)
    verdict = "FAIL: see the problems below." if failed else "PASS"
    lines += [f"**{verdict}** Each seed was put into a temporary copy of `design-tokens/`, run through the real "
              f"colour generator and Style Dictionary build, and checked by the real contrast gate: "
              f"{len(pairs)} pairs in each of the {len(check_contrast.SCHEMES)} schemes. The committed seed, "
              f"colours and outputs were not changed.", ""]
    lines += ["| Seed | Scheme | Main colour (primary) | Primary on surface | Lowest text ratio | "
              "Lowest boundary ratio | Below threshold |", "|---|---|---|---|---|---|---|"]
    for seed, _, rows, _, _ in outcomes:
        for scheme, primary, on_surface, text, boundary, below in rows:
            lines.append(f"| `{seed.upper()}` | {check_contrast.SCHEME_NAMES[scheme]} (`{scheme}`) | `#{primary}` | "
                         f"{ratio(on_surface)} | {ratio(text)} | {ratio(boundary)} | {below} |")
    lines += ["", "The seed used directly as the main colour (as a hand-set tone override would) must be "
              "rejected by the same gate:", ""]
    for seed, _, _, rejections, generated in outcomes:
        for reason in rejections:
            lines.append(f"- `{seed.upper()}`, rejected as expected: {reason}")
        lines.append(f"- `{seed.upper()}`, generator: {generated.split(': ', 1)[-1]}")
    problems = [f"{seed.upper()}: {p}" for seed, found, _, _, _ in outcomes for p in found]
    problems += [f"a committed file changed during the run: {name}" for name in changed]
    if problems:
        lines += ["", "Problems:", ""] + [f"- {p}" for p in problems]
    return "\n".join(lines) + "\n"


def main(argv=None, tamper=None):
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("--seed", action="append", required=True, help="a seed colour like #FFF59D (repeatable)")
    parser.add_argument("--pairs", default=str(HERE / "contrast-pairs.json"))
    parser.add_argument("--report", help="append a Markdown summary to this file")
    args = parser.parse_args(argv)
    bad = [seed for seed in args.seed if not HEX.match(seed)]
    if bad:
        print(f"Any-seed check cannot run: {', '.join(bad)} is not a colour like #1B6E8C")
        return 2
    if not (TOKENS / "node_modules").is_dir():
        print(f"Any-seed check cannot run: {TOKENS / 'node_modules'} is missing; run `npm ci --ignore-scripts` first")
        return 2
    try:
        pairs = check_contrast.load_pairs(pathlib.Path(args.pairs))
    except (OSError, ValueError) as error:
        print(f"Any-seed check cannot run: {error}")
        return 2
    before = fingerprints(TOKENS)
    outcomes = []
    try:
        for seed in args.seed:
            with tempfile.TemporaryDirectory(prefix="any-seed-") as temp:
                problems, rows, rejections, generated = check_seed(seed, pairs, pathlib.Path(temp), tamper)
            outcomes.append((seed, problems, rows, rejections, generated))
    except CannotRun as error:
        print(f"Any-seed check cannot run: {error}")
        return 2
    after = fingerprints(TOKENS)
    changed = sorted(name for name in set(before) | set(after) if before.get(name) != after.get(name))
    summary = report(outcomes, pairs, changed)
    print(summary)
    if args.report:
        with open(args.report, "a", encoding="utf-8") as handle:
            handle.write(summary + "\n")
    return 1 if changed or any(problems for _, problems, _, _, _ in outcomes) else 0


if __name__ == "__main__":
    sys.exit(main())
