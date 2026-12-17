#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Contrast gate for the generated design tokens (ADR-16 D3.3; spike S-16-1; test AX-02).

Plain English: reads the colours exactly as the build wrote them for the app (the Compose
objects in design-tokens/build/compose/), in all four colour schemes (light, dark, light-hc,
dark-hc), and checks every foreground/background pair listed in contrast-pairs.json with the
WCAG 2.2 contrast formula:
  - text pairs      need at least 4.5:1, at any text size (stricter than WCAG's 3:1 for large text);
  - boundary pairs  need at least 3:1 (WCAG 1.4.11: field borders, outlines, focus ring, icons).
A pair passes only if its exact ratio reaches the threshold; reports show it rounded down.

It also checks that the three outputs agree: every colour in the Compose objects has the same
value in the CSS files, and (for light and dark) in the Android XML colour resources, and that
every colour is fully opaque (a see-through colour has no fixed contrast).

Exits with status 1 if anything fails. Standard library only.
Ported from the mock-up kit's tools/check-contrast.py (16 December 2026).
"""

import argparse
import json
import math
import pathlib
import re
import sys

HERE = pathlib.Path(__file__).resolve().parent
SCHEMES = {
    # id: (Compose object, CSS file, Android XML file or None)
    "light": ("DsSchemeLight", "kds-light.css", "values/kds_colors.xml"),
    "dark": ("DsSchemeDark", "kds-dark.css", "values-night/kds_colors.xml"),
    "light-hc": ("DsSchemeLightHc", "kds-light-hc.css", None),
    "dark-hc": ("DsSchemeDarkHc", "kds-dark-hc.css", None),
}
SCHEME_NAMES = {
    "light": "Light",
    "dark": "Dark",
    "light-hc": "High visibility, light",
    "dark-hc": "High visibility, dark",
}
THRESHOLD = {"text": 4.5, "boundary": 3.0}

KOTLIN_COLOUR = re.compile(r"^\s*val\s+(\w+)\s*=\s*Color\(0x([0-9A-Fa-f]{8})\)\s*$")
CSS_VARIABLE = re.compile(r"^\s*--kds-([a-z0-9-]+)\s*:\s*([^;]+);")
XML_COLOUR = re.compile(r'<color name="kds_([a-z0-9_]+)">#([0-9A-Fa-f]{8})</color>')
HEX6 = re.compile(r"^#([0-9A-Fa-f]{6})$")


def key(name):
    """One spelling for a token name in every output: 'colorOnSurface', 'color-on-surface' and
    'color_on_surface' all become 'coloronsurface'."""
    return re.sub(r"[^a-z0-9]", "", name.lower())


def read_compose(path):
    """Colour tokens of one Compose object: {key: 'AARRGGBB'}."""
    colours = {}
    for line in path.read_text(encoding="utf-8").splitlines():
        match = KOTLIN_COLOUR.match(line)
        if match:
            colours[key(match.group(1))] = match.group(2).upper()
    return colours


def read_css(path):
    """Colour tokens of one CSS scheme file: {key: 'AARRGGBB'} (6-digit hex is opaque)."""
    colours = {}
    for line in path.read_text(encoding="utf-8").splitlines():
        match = CSS_VARIABLE.match(line)
        if not match:
            continue
        name, value = match.group(1), match.group(2).strip()
        hex_match = HEX6.match(value)
        if hex_match:
            colours[key(name)] = "FF" + hex_match.group(1).upper()
        elif value.startswith(("rgb", "#", "hsl", "color(")):
            colours[key(name)] = "SEE-THROUGH:" + value
    return colours


def read_xml(path):
    return {key(name): value.upper()
            for name, value in XML_COLOUR.findall(path.read_text(encoding="utf-8"))}


def luminance(rgb_hex):
    """WCAG 2.2 relative luminance of an sRGB colour written as 'RRGGBB'."""
    def channel(text):
        value = int(text, 16) / 255
        return value / 12.92 if value <= 0.04045 else ((value + 0.055) / 1.055) ** 2.4
    red, green, blue = (channel(rgb_hex[i:i + 2]) for i in (0, 2, 4))
    return 0.2126 * red + 0.7152 * green + 0.0722 * blue


def contrast(first, second):
    lighter, darker = sorted((luminance(first), luminance(second)), reverse=True)
    return (lighter + 0.05) / (darker + 0.05)


def floor2(number):
    return math.floor(number * 100) / 100


def load_pairs(path):
    data = json.loads(path.read_text(encoding="utf-8"))
    pairs = []
    for kind in ("text", "boundary"):
        items = data.get(kind) or []
        if not items:
            raise ValueError(f"{path}: no '{kind}' pairs; the gate would check nothing")
        for item in items:
            if not (isinstance(item, list) and len(item) == 3 and all(isinstance(x, str) for x in item)):
                raise ValueError(f"{path}: each pair must be [foreground, background, where used], got {item!r}")
            pairs.append((kind, *item))
    return pairs


def check(build, pairs):
    """Return (problems, results) where results[scheme] is a list of rows."""
    problems, results = [], {}
    for scheme, (object_name, css_name, xml_name) in SCHEMES.items():
        compose_path = build / "compose" / f"{object_name}.kt"
        css_path = build / "css" / css_name
        if not compose_path.is_file():
            problems.append(f"{scheme}: {compose_path} is missing")
            results[scheme] = []
            continue
        colours = read_compose(compose_path)
        if not colours:
            problems.append(f"{scheme}: no colours found in {compose_path}")
        # The three outputs must carry the same colours.
        others = [("CSS", css_path, read_css)]
        if xml_name:
            others.append(("Android XML", build / "android" / xml_name, read_xml))
        for label, path, reader in others:
            if not path.is_file():
                problems.append(f"{scheme}: {path} is missing")
                continue
            other = reader(path)
            for name in sorted(set(colours) | set(other)):
                if name not in other:
                    problems.append(f"{scheme}: '{name}' is in the Compose object but not in the {label} file")
                elif name not in colours:
                    problems.append(f"{scheme}: '{name}' is in the {label} file but not in the Compose object")
                elif other[name] != colours[name]:
                    problems.append(f"{scheme}: '{name}' differs between outputs: Compose #{colours[name]}, "
                                    f"{label} {other[name]}")
        for name, argb in sorted(colours.items()):
            if not argb.startswith("FF"):
                problems.append(f"{scheme}: '{name}' is see-through (alpha {argb[:2]}); contrast needs opaque colours")
        rows = []
        for kind, foreground, background, where in pairs:
            fg, bg = colours.get(key("color-" + foreground)), colours.get(key("color-" + background))
            missing = [n for n, v in ((foreground, fg), (background, bg)) if v is None]
            if missing:
                problems.append(f"{scheme}: cannot find colour {', '.join(missing)} (pair {foreground} on {background})")
                continue
            ratio = contrast(fg[2:], bg[2:])
            passed = ratio >= THRESHOLD[kind]
            if not passed:
                problems.append(f"{scheme}: {kind} pair {foreground} on {background} is {floor2(ratio):.2f}:1, "
                                f"needs {THRESHOLD[kind]}:1 (#{fg[2:]} on #{bg[2:]}; used for: {where})")
            rows.append((kind, foreground, background, fg[2:], bg[2:], ratio, passed, where))
        results[scheme] = rows
    return problems, results


def report(problems, results, pairs):
    text_count = sum(1 for p in pairs if p[0] == "text")
    lines = ["## Design tokens: contrast gate (WCAG 2.2, four schemes)", ""]
    verdict = "PASS: every pair meets its threshold." if not problems else "FAIL: see the problems below."
    checks = sum(len(rows) for rows in results.values())
    lines += [f"**{verdict}** {checks} checks ({text_count} text pairs at 4.5:1 and "
              f"{len(pairs) - text_count} boundary pairs at 3:1, in {len(SCHEMES)} schemes).", ""]
    lines += ["| Scheme | Lowest text ratio | Lowest boundary ratio | Below threshold |", "|---|---|---|---|"]
    for scheme, rows in results.items():
        text = [r[5] for r in rows if r[0] == "text"]
        boundary = [r[5] for r in rows if r[0] == "boundary"]
        below = sum(1 for r in rows if not r[6])
        lowest_text = f"{floor2(min(text)):.2f}:1" if text else "-"
        lowest_boundary = f"{floor2(min(boundary)):.2f}:1" if boundary else "-"
        lines.append(f"| {SCHEME_NAMES[scheme]} (`{scheme}`) | {lowest_text} | {lowest_boundary} | {below} |")
    if problems:
        lines += ["", "Problems:", ""] + [f"- {p}" for p in problems]
    return "\n".join(lines) + "\n"


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("--build", default="design-tokens/build", help="the generated token folder")
    parser.add_argument("--pairs", default=str(HERE / "contrast-pairs.json"))
    parser.add_argument("--report", help="append a Markdown summary to this file")
    parser.add_argument("--details", action="store_true", help="print every pair, not only the summary")
    args = parser.parse_args(argv)
    try:
        pairs = load_pairs(pathlib.Path(args.pairs))
    except (OSError, ValueError) as error:
        print(f"Contrast gate cannot run: {error}")
        return 2
    problems, results = check(pathlib.Path(args.build), pairs)
    summary = report(problems, results, pairs)
    print(summary)
    if args.details:
        for scheme, rows in results.items():
            for kind, fg, bg, fh, bh, ratio, passed, _ in rows:
                print(f"{scheme:9} {kind:8} {fg:32} on {bg:28} #{fh} on #{bh} "
                      f"{floor2(ratio):6.2f}:1 {'pass' if passed else 'FAIL'}")
    if args.report:
        with open(args.report, "a", encoding="utf-8") as handle:
            handle.write(summary + "\n")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
