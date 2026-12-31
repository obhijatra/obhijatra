#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Makes the web fonts from the Noto Sans and Noto Sans Bengali TTF files.

Usage: python3 -I scripts/build-fonts.py <folder with the four TTF files>

Needs fonttools and brotli. The output is committed, so this runs only when the source fonts or
the character sets change. The character sets here must equal the unicode-range values in
src/ui/styles/fonts.css; tests/ui/fonts.test.ts compares them.
"""

import sys
from pathlib import Path

from fontTools import subset

OUT = Path(__file__).resolve().parent.parent / "src" / "ui" / "fonts"

# U+200C and U+200D (the joiners) are left out of the Latin files: inside a Bangla word they must
# come from the Bangla font, or the browser splits the word and the conjunct breaks.
LATIN = (
    "U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,"
    "U+2000-200B,U+200E-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD"
)
LATIN_EXT = (
    "U+0100-0130,U+0132-0151,U+0154-02BA,U+02BD-02C5,U+02C7-02D9,U+02DB,U+02DD-02FF,"
    "U+0304,U+0308,U+0329,U+1E00-1EFF,U+20A0-20AB,U+20AD-20C0,U+2113"
)
BENGALI = "U+0951-0952,U+0964-0965,U+0980-09FE,U+200C-200D,U+20B9,U+25CC"

JOBS = [
    ("NotoSans-Regular.ttf", "noto-sans-latin-400.woff2", LATIN, ["kern", "mark", "ccmp", "locl", "liga"]),
    ("NotoSans-Bold.ttf", "noto-sans-latin-700.woff2", LATIN, ["kern", "mark", "ccmp", "locl", "liga"]),
    ("NotoSans-Regular.ttf", "noto-sans-latin-ext-400.woff2", LATIN_EXT, ["kern", "mark", "mkmk", "ccmp", "locl"]),
    ("NotoSans-Bold.ttf", "noto-sans-latin-ext-700.woff2", LATIN_EXT, ["kern", "mark", "mkmk", "ccmp", "locl"]),
    ("NotoSansBengali-Regular.ttf", "noto-sans-bengali-400.woff2", BENGALI, ["*"]),
    ("NotoSansBengali-Bold.ttf", "noto-sans-bengali-700.woff2", BENGALI, ["*"]),
]


def build(source: Path, target: Path, unicodes: str, features: list[str]) -> None:
    options = subset.Options()
    options.flavor = "woff2"
    options.layout_features = features
    options.hinting = False
    options.notdef_outline = True
    options.name_IDs = [0, 1, 2, 5, 13, 14]
    font = subset.load_font(str(source), options)
    worker = subset.Subsetter(options)
    worker.populate(unicodes=subset.parse_unicodes(unicodes.replace("U+", "")))
    worker.subset(font)
    # The time stamp of the source is kept, so that the same input gives the same bytes.
    font.recalcTimestamp = False
    subset.save_font(font, str(target), options)
    print(f"{target.name}: {target.stat().st_size:,} bytes")


def main() -> None:
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    source = Path(sys.argv[1])
    OUT.mkdir(parents=True, exist_ok=True)
    for name, target, unicodes, features in JOBS:
        build(source / name, OUT / target, unicodes, features)


if __name__ == "__main__":
    main()
