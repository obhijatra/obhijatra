#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Seeded traps for the design-token checks (spike S-16-1; tests AX-02 and UI-05).

Plain English: makes deliberately broken copies of the generated tokens, of the generated
colour files and of an npm package list in a temporary folder, runs the real checks on them,
and makes sure each check FAILS for the expected reason (for example a pale-yellow primary
colour that is unreadable on the page background, or a colour edited by hand instead of being
generated from the seed). It also breaks the contrast gate itself, and the colour generator,
and makes sure the pale-seed check (check_any_seed.py, test AX-02) then FAILS. Unchanged copies
must PASS. The broken copies exist only while this script runs. Exits with status 1 if any trap
behaves differently from what is expected.

Usage (from the repository root): traps.py [--build design-tokens/build]
Needs PyYAML (for the npm licence traps, which use licensing/policy.yaml), and Node.js with
design-tokens/node_modules installed (`npm ci`) for the colour-generator and pale-seed traps.
"""

import argparse
import contextlib
import functools
import io
import json
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import check_any_seed  # noqa: E402
import check_contrast  # noqa: E402
import check_reproducible  # noqa: E402
import npm_licences  # noqa: E402

ROOT = HERE.parent.parent
TOKENS = ROOT / "design-tokens"


def run(main, argv):
    """Run a check's main() and return (exit status, everything it printed)."""
    output = io.StringIO()
    with contextlib.redirect_stdout(output):
        status = main(argv)
    return status, output.getvalue()


# ------------------------------------------------------------------ editing copies of the build
SCHEME_FILES = {
    # scheme: (Compose, CSS, Android XML or None)
    "light": ("compose/DsSchemeLight.kt", "css/kds-light.css", "android/values/kds_colors.xml"),
    "dark": ("compose/DsSchemeDark.kt", "css/kds-dark.css", "android/values-night/kds_colors.xml"),
    "light-hc": ("compose/DsSchemeLightHc.kt", "css/kds-light-hc.css", None),
    "dark-hc": ("compose/DsSchemeDarkHc.kt", "css/kds-dark-hc.css", None),
}


def camel(kebab):
    first, *rest = kebab.split("-")
    return first + "".join(part.capitalize() for part in rest)


def set_colour(build, scheme, role, rgb, alpha="ff", outputs=("compose", "css", "xml")):
    """Change one colour token in a copy of the build, in the chosen outputs."""
    compose, css, xml = SCHEME_FILES[scheme]
    name = f"color-{role}"
    edits = []
    if "compose" in outputs:
        edits.append((compose, rf"(val {camel(name)} = Color\(0x)[0-9a-fA-F]{{8}}\)", rf"\g<1>{alpha}{rgb})"))
    if "css" in outputs:
        value = f"#{rgb}" if alpha.lower() == "ff" else f"rgba(1, 2, 3, {int(alpha, 16) / 255:.2f})"
        edits.append((css, rf"(--kds-{name}: )[^;]+;", rf"\g<1>{value};"))
    if "xml" in outputs and xml:
        edits.append((xml, rf'(<color name="kds_{name.replace("-", "_")}">#)[0-9a-fA-F]{{8}}<',
                      rf"\g<1>{alpha}{rgb}<"))
    for relative, pattern, replacement in edits:
        path = build / relative
        text, count = re.subn(pattern, replacement, path.read_text(encoding="utf-8"))
        if count != 1:
            raise RuntimeError(f"trap set-up failed: {pattern} matched {count} times in {relative}")
        path.write_text(text, encoding="utf-8")


def remove_colour(build, scheme, role):
    compose, css, _ = SCHEME_FILES[scheme]
    name = f"color-{role}"
    for relative, pattern in ((compose, rf"\n\s*val {camel(name)} = [^\n]*"), (css, rf"\n\s*--kds-{name}: [^\n]*")):
        path = build / relative
        text, count = re.subn(pattern, "", path.read_text(encoding="utf-8"))
        if count != 1:
            raise RuntimeError(f"trap set-up failed: could not remove {name} from {relative}")
        path.write_text(text, encoding="utf-8")


# ------------------------------------------------------------------ the traps
def contrast_cases(source):
    """Yield (what it proves, prepare(build, pairs_path), expected status, text that must appear)."""
    def nothing(build, pairs):
        return None

    def pale_yellow_primary(build, pairs):
        set_colour(build, "light", "primary", "fff59d")

    def dim_dark_outline(build, pairs):
        set_colour(build, "dark", "outline", "394146")

    def dim_dark_hc_hint_text(build, pairs):
        set_colour(build, "dark-hc", "on-surface-variant", "5a6266")

    def outputs_disagree(build, pairs):
        set_colour(build, "light-hc", "primary", "003042", outputs=("css",))

    def see_through(build, pairs):
        set_colour(build, "light", "scrim", "000000", alpha="80")

    def missing_role(build, pairs):
        remove_colour(build, "light-hc", "warning")

    def missing_scheme(build, pairs):
        (build / "compose" / "DsSchemeDarkHc.kt").unlink()

    def no_boundary_pairs(build, pairs):
        data = json.loads(pairs.read_text(encoding="utf-8"))
        data["boundary"] = []
        pairs.write_text(json.dumps(data), encoding="utf-8")

    def unknown_pair_name(build, pairs):
        data = json.loads(pairs.read_text(encoding="utf-8"))
        data["text"].append(["brand-yellow", "surface", "trap"])
        pairs.write_text(json.dumps(data), encoding="utf-8")

    yield "Unchanged tokens pass", nothing, 0, "PASS"
    yield ("Pale-yellow primary colour (#FFF59D) on the light page fails as text and as a boundary",
           pale_yellow_primary, 1, "light: text pair primary on surface is 1.06:1, needs 4.5:1")
    yield ("Dark-scheme field border too close to the page colour fails the 3:1 boundary rule",
           dim_dark_outline, 1, "dark: boundary pair outline on surface")
    yield ("High-visibility dark hint text too dim fails the 4.5:1 text rule",
           dim_dark_hc_hint_text, 1, "dark-hc: text pair on-surface-variant on surface")
    yield ("CSS colour differs from the Compose colour", outputs_disagree, 1, "differs between outputs")
    yield ("See-through colour (alpha 80) is refused", see_through, 1, "is see-through")
    yield ("A colour role missing from one scheme", missing_role, 1, "light-hc: cannot find colour warning")
    yield ("A whole scheme missing", missing_scheme, 1, "DsSchemeDarkHc.kt is missing")
    yield ("A pairs list with no boundary pairs cannot pass", no_boundary_pairs, 2, "no 'boundary' pairs")
    yield ("A pair naming a colour that does not exist", unknown_pair_name, 1, "cannot find colour brand-yellow")


def reproducible_cases():
    def nothing(committed, runs):
        return None

    def one_byte(committed, runs):
        path = committed / "css" / "kds-light.css"
        path.write_bytes(path.read_bytes().replace(b"#146683", b"#146684", 1))

    def extra_file(committed, runs):
        (committed / "css" / "hand-made.css").write_text(":root {}\n", encoding="utf-8")

    def missing_file(committed, runs):
        (runs[1] / "compose" / "DsTokens.kt").unlink()

    yield "Identical builds pass", nothing, 0, "PASS"
    yield "One changed byte in a committed file fails", one_byte, 1, "css/kds-light.css: build run 1 has SHA-256"
    yield "An extra hand-made file fails", extra_file, 1, "css/hand-made.css: in the committed files but not"
    yield "A file missing from one build fails", missing_file, 1, "compose/DsTokens.kt: in build run 1 but not in build run 2"


# ------------------------------------------------------------------ colour generator traps
def run_generator(seed_file, colours):
    """Run gen-colours.mjs --check on a copy; return (exit status, everything it printed)."""
    done = subprocess.run(
        ["node", str(TOKENS / "gen-colours.mjs"), "--check", "--seed-file", str(seed_file), "--colours", str(colours)],
        capture_output=True, text=True, check=False)
    return done.returncode, done.stdout + done.stderr


def colour_cases():
    """Yield (what it proves, prepare(seed_file, colours), expected status, text that must appear)."""
    def nothing(seed, colours):
        return None

    def hand_edited(seed, colours):
        path = colours / "light.tokens.json"
        data = json.loads(path.read_text(encoding="utf-8"))
        old = data["color"]["primary"]["$value"].upper()
        data["color"]["primary"]["$value"] = "#FFF59D" if old != "#FFF59D" else "#146683"
        path.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")

    def seed_changed(seed, colours):
        data = json.loads(seed.read_text(encoding="utf-8"))
        data["seed"] = "#FFF59D" if data["seed"].upper() != "#FFF59D" else "#1B6E8C"
        seed.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")

    def missing_scheme(seed, colours):
        (colours / "dark-hc.tokens.json").unlink()

    def bad_seed(seed, colours):
        data = json.loads(seed.read_text(encoding="utf-8"))
        data["seed"] = "teal"
        seed.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")

    yield "Colours equal to the generator's output pass", nothing, 0, "PASS: all 4 colour files"
    yield ("A colour edited by hand (light primary) fails", hand_edited, 1, "light: primary is ")
    yield ("A changed seed without regenerated colours fails", seed_changed, 1, "but the seed gives")
    yield ("A colour scheme file missing fails", missing_scheme, 1, "dark-hc.tokens.json: missing")
    yield ("A seed that is not a colour is refused", bad_seed, 2, "must be a colour like")


# ------------------------------------------------------------------ pale-seed check traps (AX-02)
def any_seed_cases():
    """Yield (what it proves, seed, what is broken, expected status, text that must appear).
    What is broken: 'thresholds' lowers the contrast gate's thresholds to that ratio while the
    check runs; 'pairs' edits a copy of the gate's pairs list; 'tamper' edits the generated
    colours in the check's temporary copy before the build (a broken generator)."""
    def drop_primary_pairs(pairs):
        data = json.loads(pairs.read_text(encoding="utf-8"))
        for kind in ("text", "boundary"):
            data[kind] = [pair for pair in data[kind] if "primary" not in pair[:2]]
        pairs.write_text(json.dumps(data), encoding="utf-8")

    yield ("Pale seed #FFF59D: readable colours in all four schemes, and the main colour differs from the seed",
           "#FFF59D", {}, 0, "PASS")
    yield ("Contrast gate broken (thresholds lowered to 1:1): the check fails because the seed used directly "
           "is no longer rejected", "#FFF59D", {"thresholds": 1.0}, 1,
           "the contrast gate did not reject the seed #FFF59D used directly")
    yield ("Contrast gate weakened (every pair with the main colour removed from its list): the check fails",
           "#FFF59D", {"pairs": drop_primary_pairs}, 1, "the contrast gate did not reject the seed #FFF59D")
    yield ("Generator broken (the seed used directly as the main colour in every scheme, like a tone "
           "override): fails with readable reasons", "#FFF59D", {"tamper": check_any_seed.use_seed_directly}, 1,
           "light: text pair primary on surface is 1.06:1, needs 4.5:1")
    yield ("A seed that is not a colour is refused", "yellow", {}, 2, "is not a colour like")


def run_any_seed(seed, pairs, breaks):
    """Run check_any_seed.main() with the gate or the generator broken as asked; undo afterwards."""
    if "pairs" in breaks:
        breaks["pairs"](pairs)
    saved = dict(check_contrast.THRESHOLD)
    try:
        if "thresholds" in breaks:
            check_contrast.THRESHOLD.update(text=breaks["thresholds"], boundary=breaks["thresholds"])
        main = functools.partial(check_any_seed.main, tamper=breaks.get("tamper"))
        return run(main, ["--seed", seed, "--pairs", str(pairs)])
    finally:
        check_contrast.THRESHOLD.clear()
        check_contrast.THRESHOLD.update(saved)


# ------------------------------------------------------------------ npm licence traps
# An optional package built for another operating system is in the lockfile but not installed.
OPTIONAL_ABSENT = "(optional package for another system: not installed)"

NPM_CASES = [
    # (what it proves, packages {name: (lockfile licence, installed licence[, version])}, status, text)
    ("Permissive packages pass (MIT, BlueOak-1.0.0 from the owner's list, and an optional package "
     "for another system whose lockfile entry says MIT)",
     {"ok-mit": ("MIT", "MIT"), "ok-blueoak": ("BlueOak-1.0.0", "BlueOak-1.0.0"),
      "ok-optional": ("MIT", OPTIONAL_ABSENT)}, 0, "PASS"),
    ("A dual licence (MIT OR CC0-1.0) fails until its election is recorded",
     {"trap-or": ("(MIT OR CC0-1.0)", "(MIT OR CC0-1.0)")}, 1, "REVIEW-A: dual licence"),
    ("Optional package (not installed) with no licence in the lockfile fails",
     {"trap-optional-none": (None, OPTIONAL_ABSENT)}, 1, "NO-LICENCE"),
    ("Optional package (not installed) whose lockfile says GPL-3.0-only fails",
     {"trap-optional-gpl": ("GPL-3.0-only", OPTIONAL_ABSENT)}, 1, "GPL-3.0-only (DENY)"),
    ("GPL package fails", {"trap-gpl": ("GPL-3.0-only", "GPL-3.0-only")}, 1, "GPL-3.0-only (DENY)"),
    ("AGPL package fails", {"trap-agpl": ("AGPL-3.0-or-later", "AGPL-3.0-or-later")}, 1, "(DENY)"),
    ("Package with no licence fails", {"trap-none": (None, None)}, 1, "NO-LICENCE"),
    ("'SEE LICENSE IN' (custom terms) fails", {"trap-custom": ("SEE LICENSE IN LICENSE.txt",
                                                               "SEE LICENSE IN LICENSE.txt")}, 1, "UNKNOWN"),
    ("MPL-2.0 needs the owner's approval", {"trap-mpl": ("MPL-2.0", "MPL-2.0")}, 1, "NEEDS-OWNER"),
    ("'MIT AND GPL' fails", {"trap-and": ("MIT AND GPL-3.0-only", "MIT AND GPL-3.0-only")}, 1, "(DENY)"),
    ("Named ban npm:openpgp fails even when it claims MIT", {"openpgp": ("MIT", "MIT")}, 1, "NAMED-BAN"),
    # Two ADR-15 S-15-4 traps for the paused browser app, added after the owner's round-8 answer
    # (17 December 2026): the named bans npm:@ffmpeg/core (GPL) and npm:primevue >= 5 (commercial).
    ("Named ban npm:@ffmpeg/core fails even when it claims MIT", {"@ffmpeg/core": ("MIT", "MIT")}, 1,
     "NAMED-BAN"),
    ("Named ban npm:primevue >= 5 fails for version 5.0.0 even when it claims MIT",
     {"primevue": ("MIT", "MIT", "5.0.0")}, 1, "NAMED-BAN"),
    ("PrimeVue 4.3.0 (below the banned version 5) passes", {"primevue": ("MIT", "MIT", "4.3.0")}, 0, "PASS"),
    ("Installed package disagrees with the lockfile", {"trap-swap": ("MIT", "GPL-3.0-only")}, 1,
     "the lockfile says 'MIT' but the installed package says 'GPL-3.0-only'"),
]


def write_npm_fixture(folder, packages):
    (folder / "node_modules").mkdir(parents=True)
    lock = {"name": "trap", "lockfileVersion": 3, "packages": {"": {"name": "trap"}}}
    for name, (locked, installed, *version) in packages.items():
        version = version[0] if version else "1.0.0"
        entry = {"version": version, "dev": True}
        if locked is not None:
            entry["license"] = locked
        lock["packages"][f"node_modules/{name}"] = entry
        if installed == OPTIONAL_ABSENT:
            entry["optional"] = True
            continue
        manifest = {"name": name, "version": version}
        if installed is not None:
            manifest["license"] = installed
        target = folder / "node_modules" / name
        target.mkdir(parents=True)
        (target / "package.json").write_text(json.dumps(manifest), encoding="utf-8")
    (folder / "package-lock.json").write_text(json.dumps(lock), encoding="utf-8")


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("--build", default=str(ROOT / "design-tokens" / "build"))
    args = parser.parse_args(argv)
    source = pathlib.Path(args.build)
    outcomes = []
    with tempfile.TemporaryDirectory() as temp:
        temp = pathlib.Path(temp)
        for number, (what, prepare, want, text) in enumerate(contrast_cases(source), 1):
            build = temp / f"contrast-{number}"
            shutil.copytree(source, build)
            pairs = temp / f"pairs-{number}.json"
            shutil.copy(HERE / "contrast-pairs.json", pairs)
            prepare(build, pairs)
            status, output = run(check_contrast.main, ["--build", str(build), "--pairs", str(pairs)])
            outcomes.append(("contrast", what, want, status, text, output))
        for number, (what, prepare, want, text) in enumerate(reproducible_cases(), 1):
            base = temp / f"repro-{number}"
            committed, runs = base / "committed", [base / "run1", base / "run2"]
            for folder in [committed] + runs:
                shutil.copytree(source, folder)
            prepare(committed, runs)
            status, output = run(check_reproducible.main,
                                 ["--committed", str(committed)] + [str(r) for r in runs])
            outcomes.append(("identical builds", what, want, status, text, output))
        for number, (what, prepare, want, text) in enumerate(colour_cases(), 1):
            seed, colours = temp / f"seed-{number}.json", temp / f"colours-{number}"
            shutil.copy(TOKENS / "colour-seed.json", seed)
            shutil.copytree(TOKENS / "src" / "color", colours)
            prepare(seed, colours)
            status, output = run_generator(seed, colours)
            outcomes.append(("colour generator", what, want, status, text, output))
        for number, (what, seed, breaks, want, text) in enumerate(any_seed_cases(), 1):
            pairs = temp / f"any-seed-pairs-{number}.json"
            shutil.copy(HERE / "contrast-pairs.json", pairs)
            status, output = run_any_seed(seed, pairs, breaks)
            outcomes.append(("pale seed (AX-02)", what, want, status, text, output))
        for number, (what, packages, want, text) in enumerate(NPM_CASES, 1):
            folder = temp / f"npm-{number}"
            write_npm_fixture(folder, packages)
            status, output = run(npm_licences.main, [
                "--lockfile", str(folder / "package-lock.json"),
                "--node-modules", str(folder / "node_modules"),
                "--policy", str(ROOT / "licensing" / "policy.yaml"),
                "--exceptions", str(ROOT / "licensing" / "exceptions.yaml")])
            outcomes.append(("npm licences", what, want, status, text, output))
    wrong = 0
    print("| Check | Trap | Expected | Got | Result |")
    print("|---|---|---|---|---|")
    for check, what, want, status, text, output in outcomes:
        ok = status == want and text in output
        wrong += not ok
        label = {0: "pass", 1: "fail", 2: "refuse to run"}
        print(f"| {check} | {what} | {label[want]} | {label.get(status, status)} | {'as expected' if ok else 'WRONG'} |")
        if not ok:
            print(f"\nExpected the text {text!r}; the check printed:\n{output}\n")
    controls = sum(1 for outcome in outcomes if outcome[2] == 0)
    print(f"\n{len(outcomes)} cases: {len(outcomes) - controls} deliberately broken copies that must fail and "
          f"{controls} unchanged controls that must pass; {wrong} behaved unexpectedly.")
    return 1 if wrong else 0


if __name__ == "__main__":
    sys.exit(main())
