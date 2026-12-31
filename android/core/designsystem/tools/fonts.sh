#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Makes the app's fonts from the official releases of Noto Sans and Noto Sans Bengali (OFL-1.1):
#
#   python3 -m venv venv && . venv/bin/activate && pip install fonttools==4.69.1
#   core/designsystem/tools/fonts.sh [folder to keep the downloads in]
#
# Writes src/main/res/font/*.ttf and the licence, src/main/res/raw/ofl.txt. The same releases and the same
# version of fontTools give the same bytes, so afterwards `git status` shows whether anything has changed.
# The downloads are about 130 MB.
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
res=$here/../src/main/res
store=${1:-$(mktemp -d)}
mkdir -p "$store" "$res/font" "$res/raw"

fonttools_wanted=4.69.1
fonttools_here=$(python3 -I -c 'import fontTools; print(fontTools.version)')
if [ "$fonttools_here" != "$fonttools_wanted" ]; then
    echo "fonts.sh needs fontTools $fonttools_wanted, not $fonttools_here" >&2
    exit 1
fi

fetch() { # <file> <address> <SHA-256>
    [ -f "$store/$1" ] || curl --fail --silent --show-error --location --output "$store/$1" "$2"
    echo "$3  $store/$1" | sha256sum --check --quiet
}

notofonts=https://github.com/notofonts
fetch latin.zip "$notofonts/latin-greek-cyrillic/releases/download/NotoSans-v2.015/NotoSans-v2.015.zip" \
    0c34df072a3fa7efbb7cbf34950e1f971a4447cffe365d3a359e2d4089b958f5
fetch bengali.zip "$notofonts/bengali/releases/download/NotoSansBengali-v3.011/NotoSansBengali-v3.011.zip" \
    2aca24bf71665e66c32e14862ee58857dd8b8b07b6321ec7c96f3121ad6683b1

# Latin, Latin-1, Latin Extended-A, accents that are set on letters, punctuation, currencies, arrows and the
# signs of measurement. U+200C and U+200D, the joiners, are left out: inside a Bangla word they must come from
# the Bangla font, or the word is split there and the conjunct breaks.
latin=U+0020-007E,U+00A0-017F,U+0192,U+0218-021B,U+02BB-02BC,U+02C6-02C7,U+02D8-02DD
latin+=,U+0300-0304,U+0306-030C,U+0323,U+0327-0328
latin+=,U+2002-200B,U+2010-2027,U+202F-2030,U+2032-2033,U+2039-203A,U+2044,U+205F-2060
latin+=,U+20A0-20C0,U+2113,U+2116,U+2122,U+2190-2193,U+2212,U+2248,U+2260,U+2264-2265,U+FEFF,U+FFFD
# The whole Bengali block, with the marks, dandas and joiners that Bangla writing uses.
bengali=U+0951-0952,U+0964-0965,U+0980-09FE,U+200C-200D,U+25CC

reduce() { # <zip> <file inside> <target> <characters> <layout features>
    unzip -p "$store/$1" "$2" > "$store/source.ttf"
    python3 -I -m fontTools.subset "$store/source.ttf" --output-file="$res/font/$3" --unicodes="$4" \
        --layout-features="$5" --name-IDs=0,1,2,3,4,5,6,13,14 --notdef-outline --no-glyph-names \
        --drop-tables+=meta --no-recalc-timestamp
}

for weight in Regular SemiBold; do
    name=$(echo "$weight" | tr '[:upper:]' '[:lower:]')
    reduce latin.zip "NotoSans/unhinted/ttf/NotoSans-$weight.ttf" "noto_sans_$name.ttf" \
        "$latin" kern,mark,mkmk,ccmp,locl
    reduce bengali.zip "NotoSansBengali/unhinted/ttf/NotoSansBengali-$weight.ttf" "noto_sans_bengali_$name.ttf" \
        "$bengali" '*'
done

# The two licences differ only in the first line, which names the copyright.
unzip -p "$store/latin.zip" OFL.txt | tr -d '\r' > "$store/latin.txt"
unzip -p "$store/bengali.zip" OFL.txt | tr -d '\r' > "$store/bengali.txt"
if [ "$(tail -n +2 "$store/latin.txt")" != "$(tail -n +2 "$store/bengali.txt")" ]; then
    echo "The licences of the two fonts are no longer the same text" >&2
    exit 1
fi
{ head -n 1 "$store/latin.txt"; cat "$store/bengali.txt"; } > "$res/raw/ofl.txt"

(cd "$res" && sha256sum font/*.ttf raw/ofl.txt && du -cb font/*.ttf | tail -n 1)
