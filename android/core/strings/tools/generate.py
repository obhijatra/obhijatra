#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Makes the Android resources of this module from the wording in strings/.

    python3 core/strings/tools/generate.py               writes src/main/res/values{,-bn}/<area>.xml
    python3 core/strings/tools/generate.py --check       writes nothing; fails when a file is out of date
    python3 core/strings/tools/generate.py --from DIR    takes areas that strings/ lacks from DIR

strings/<area>.en.json and strings/<area>.bn.json hold one flat object each. A key becomes the resource
<area>_<key>, and its ICU message is kept as it is: io.github.obhijatra.app.core.strings.words() fills it in.

The other areas are written for the website first. Where a sentence speaks of a browser or a page, the area
"android" may say it differently for the app: a key there that begins with another area's name, such as
"device_unexpected", does not become a new resource but takes the place of that area's text.
"""

import argparse
import json
import re
import sys
from pathlib import Path

HERE = Path(__file__).resolve()
STRINGS = HERE.parents[4] / "strings"
RES = HERE.parents[1] / "src" / "main" / "res"

OWN = "android"
AREAS = ("common", "errors", "fill", "device", "collect", OWN)
LANGUAGES = {"en": "values", "bn": "values-bn"}

HEAD = """<?xml version="1.0" encoding="utf-8"?>
<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->
<!-- Written by core/strings/tools/generate.py from strings/{area}.{language}.json. Do not edit. -->
<resources>
"""


class Mistake(Exception):
    """Something in the wording that cannot become a resource, in words for whoever wrote it."""


def read(path: Path) -> dict[str, str]:
    """One file of wording. A key that stands twice is a mistake; json alone would keep the last."""

    def flat(pairs):
        texts = {}
        for key, text in pairs:
            if key in texts:
                raise Mistake(f"{path.name}: {key} stands there twice")
            if not re.fullmatch(r"[a-z][a-z0-9_]*", key):
                raise Mistake(f"{path.name}: {key} is not snake_case")
            if not isinstance(text, str) or not text.strip():
                raise Mistake(f"{path.name}: {key} is empty or not a text")
            texts[key] = text
        return texts

    return json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=flat)


def find(area: str, folders: list[Path]) -> dict[str, dict[str, str]] | None:
    """The area in both languages, from the first folder that has it."""
    for folder in folders:
        paths = {language: folder / f"{area}.{language}.json" for language in LANGUAGES}
        if not any(path.exists() for path in paths.values()):
            continue
        texts = {}
        for language, path in paths.items():
            if not path.exists():
                raise Mistake(f"{path.name} is missing")
            texts[language] = read(path)
        lone = texts["en"].keys() ^ texts["bn"].keys()
        if lone:
            raise Mistake(f"{area}: only one of the two languages has {', '.join(sorted(lone))}")
        return texts
    return None


def split(own: dict[str, str]) -> tuple[dict[str, str], dict[str, dict[str, str]]]:
    """Parts the area "android" into its own texts and those that take another area's place."""
    texts, instead = {}, {}
    for key, text in own.items():
        area, _, rest = key.partition("_")
        if area in AREAS and area != OWN and rest:
            instead.setdefault(area, {})[rest] = text
        else:
            texts[key] = text
    return texts, instead


def escape(text: str) -> str:
    """The text as aapt2 has to find it to read back the same text."""
    text = text.replace("\\", "\\\\").replace("'", "\\'").replace('"', '\\"').replace("\n", "\\n")
    text = re.sub(r"^ | $|(?<= ) ", r"\\u0020", text)
    if text[0] in "@?":
        text = "\\" + text
    return text.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")


def resource_file(area: str, language: str, texts: dict[str, str]) -> str:
    lines = [f'    <string name="{area}_{key}" formatted="false">{escape(t)}</string>\n' for key, t in texts.items()]
    return HEAD.format(area=area, language=language) + "".join(lines) + "</resources>\n"


def generate(folders: list[Path]) -> tuple[dict[str, str], list[str]]:
    """The files by their path under res/, and the areas that none of the folders has."""
    own = find(OWN, folders) or {language: {} for language in LANGUAGES}
    parted = {language: split(texts) for language, texts in own.items()}
    files, unknown = {}, []
    for area in AREAS:
        found = {language: parted[language][0] for language in LANGUAGES} if area == OWN else find(area, folders)
        if found is None:
            unknown.append(area)
            continue
        for language, folder in LANGUAGES.items():
            texts = dict(found[language])
            for key, text in parted[language][1].get(area, {}).items():
                if key not in texts:
                    raise Mistake(f"{OWN}: {area}_{key} takes the place of a text that {area} does not have")
                texts[key] = text
            files[f"{folder}/{area}.xml"] = resource_file(area, language, texts)
    return files, unknown


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--check", action="store_true", help="compare instead of writing")
    parser.add_argument("--from", dest="more", type=Path, metavar="DIR", help="a second folder with wording")
    parser.add_argument("--strings", type=Path, default=STRINGS, help=argparse.SUPPRESS)
    parser.add_argument("--res", type=Path, default=RES, help=argparse.SUPPRESS)
    args = parser.parse_args()

    try:
        files, unknown = generate([args.strings] + ([args.more] if args.more else []))
    except Mistake as mistake:
        print(f"generate.py: {mistake}", file=sys.stderr)
        return 1

    old = [p for p, text in files.items() if not (f := args.res / p).exists() or f.read_text("utf-8") != text]
    if unknown:
        print(f"Not in {args.strings.name}/, so left as they are: {', '.join(unknown)}")
    if args.check:
        for path in old:
            print(f"generate.py: {path} is out of date; run python3 android/core/strings/tools/generate.py", file=sys.stderr)
        return 1 if old else 0
    for path in old:
        (args.res / path).parent.mkdir(parents=True, exist_ok=True)
        (args.res / path).write_text(files[path], encoding="utf-8")
    print(f"{len(old)} of {len(files)} files written")
    return 0


if __name__ == "__main__":
    sys.exit(main())
