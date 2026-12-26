#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Recognises a licence file only when it is, word for word, a text the project knows.

Plain English: a sentence added to a well-known licence ("not for commercial purposes") makes it another
licence, so looking for a few typical phrases is not enough. Here copyright lines, the title line, white space
and punctuation are taken out, the names of the holders are replaced, and the words that remain must have the
fingerprint (SHA-256) of a known text. Anything else needs a reviewed entry in
licensing/reviewed-libraries.yaml.

  python3 tools/licencegate/licence_texts.py FILE...    print each file's licence, fingerprint and SHA-256
"""

import hashlib
import pathlib
import re
import sys

# Fingerprints of the words of each licence. Made on 26 December 2026 from https://spdx.org/licenses/<name>.txt
# (MIT-0: <name>.json; CC0-1.0: https://creativecommons.org/publicdomain/zero/1.0/legalcode.txt), unless another
# source is named. To check one, run this script on a copy of that text without its <year> and <holder> line.
KNOWN = {
    "0cf21bdfd1964a97a8615e128534845826afbc887edc95aa5c925cbf64386b5c": "MIT",
    "a181c333030f65ebcf2eabeca3493225b6b03fce6907bdd3e59e7a8a37180fbd": "MIT-0",
    "a5fe0f305119d254115eb1d8c28288eff053dad58a58ba064a575d4f5cf8979c": "ISC",
    "bca4b5b0345f276aae1d3c31e695ad668d7bfdae6875d8e55116fe472b287fcc": "0BSD",
    "7d13aee488f732d9f21c3f93dcbb59193fe162e3520588a8156bd570ce47283c": "BSD-2-Clause",
    "d78db7f2ad70350d2300ea81ab9537e03180ff75aaf604639f5e42c23115e7a4": "BSD-3-Clause",
    "95f35d79ea3bab75c250549d6a03cef242e0547d78c99e26fcede49936fb0184": "Apache-2.0",
    # Without the appendix that explains how to use it (package typescript 6.0.3).
    "296a35b4f3b6a7e90a68c08362fc50009807cd0dfd4f78f36f4062bd4d202555": "Apache-2.0",
    "1b8c5cd52eceb19ab0bc3cb40be110b1c0e7fa2671a3fe5866e59dd1502e69c7": "Zlib",
    "8d9a78931e1a60f9c6176312dd379145501cfdd938a95f4063deda37ef9cbd1b": "Unlicense",
    "96bdc7f63190fb4bd1ae584b890300ed7517d858b34c945642a3b9b2f1612a5f": "CC0-1.0",
    # As Mozilla publishes it (https://www.mozilla.org/media/MPL/2.0/index.txt), and its older form, whose only
    # difference is http in place of https.
    "3dacd2c104719e7227969cbdcc7d581518827199e830b9379627eec0a32f8ab7": "MPL-2.0",
    "95f6a0d094cf3da6a140310541c7b576789031b600469b70877b34f97918e4c9": "MPL-2.0",
}

TITLE = re.compile(r"^\W*(the\s+)?(mit(\s+no\s+attribution)?|isc|zlib|((new|simplified)\s+)?bsd([\s-]+[23][\s-]+clause)?)"
                   r"\s+licen[cs]e\W*(\((mit|isc)\)\W*)?$|^\W*mit\s+no\s+attribution\W*$", re.IGNORECASE)
COPYRIGHT = re.compile(r"^\W*(copyright\W*(\(c\)|©|\d{4})|\(c\)\s|©|all\s+rights\s+reserved\W*$)", re.IGNORECASE)
# A line or a name with one of these words does more than name a holder, so it stays in the text.
LIMIT = re.compile(r"\b(not?|non|only|for|purposes?|if|unless|must|may|shall|use[ds]?|licen[cs]\w*|permi\w*"
                   r"|commercial\w*|prohibit\w*|restrict\w*|except\w*|terms|conditions?)\b", re.IGNORECASE)
HOLDER = r"(?:copyright (?:holders?|owners?)|authors?|regents)"


def words(text):
    """The words of a licence text without its title, copyright lines, white space and punctuation."""
    lines = [line for line in text.splitlines()
             if not TITLE.match(line) and (LIMIT.search(line) or not COPYRIGHT.match(line))]
    flat = " ".join(" ".join(lines).lower().split())
    # "1.", "2." or "*" before the conditions of the BSD licences.
    flat = re.sub(r"(?<!\w)\(?[123][.)] (?=redistributions|neither)", "", flat)
    flat = re.sub(r"neither the names? of (.{1,80}?) nor the names of (?:its|their) contributors",
                  lambda m: m.group(0) if LIMIT.search(m.group(1)) else "neither holder nor contributors", flat)
    flat = re.sub(rf"\b(?:the )?{HOLDER} (and|or) contributors", r"holder \1 contributors", flat)
    flat = re.sub(r"\b(?:isc|the authors?) (disclaims?|be liable)", r"holder \1", flat)
    return " ".join(re.findall(r"[a-z0-9]+", flat))


def fingerprint(text):
    return hashlib.sha256(words(text).encode()).hexdigest()


def recognise(text):
    """The SPDX name of a licence text, or None."""
    return KNOWN.get(fingerprint(text))


if __name__ == "__main__":
    for name in sys.argv[1:]:
        data = pathlib.Path(name).read_bytes()
        body = data.decode("utf-8", errors="replace")
        print(f"{name}\n  licence:     {recognise(body) or 'not known'}\n  fingerprint: {fingerprint(body)}"
              f"\n  sha256:      {hashlib.sha256(data).hexdigest()}")
