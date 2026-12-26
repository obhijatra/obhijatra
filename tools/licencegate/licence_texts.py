#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Recognises a licence file only when it is, word for word, a text the project knows.

Plain English: a sentence added to a well-known licence ("not for commercial purposes") makes it another
licence, so looking for a few typical phrases is not enough. Here the title line, white space, punctuation and
the copyright lines are taken out, the names of the holders are replaced, and the words that remain, in any
script, must have the fingerprint (SHA-256) of a known text. A copyright line is taken out only when it has the
plain form: the mark, years, names and addresses. Anything else needs a reviewed entry in
licensing/reviewed-libraries.yaml.

What this cannot see: a limit on a copyright line that LIMIT does not list, when it is written like a name (words
with capital letters, or one word at the place of the name) or stands behind a web address.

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
    "9eab7902f21bef0326dee4ed0cae1402c781cbf1f8e3dbeed6fbe176d641bb13": "MPL-2.0",
    "f82071285728ca3ec7685ee9bc4acdae0b8267142a4d20b8f1805eabedb4a98a": "MPL-2.0",
}

TITLE = re.compile(r"^\W*(the\s+)?(mit(\s+no\s+attribution)?|isc|zlib|((new|simplified)\s+)?bsd([\s-]+[23][\s-]+clause)?)"
                   r"\s+licen[cs]e\W*(\((mit|isc)\)\W*)?$|^\W*mit\s+no\s+attribution\W*$", re.IGNORECASE)
COPYRIGHT = re.compile(r"^\W*(copyright\W*(\(c\)|©|\d{4})|\(c\)\s|©|all\s+rights\s+reserved\W*$)", re.IGNORECASE)
# A line or a name with one of these words does more than name a holder, so it stays in the text.
LIMIT = re.compile(r"\b(not?|non|only|for|purposes?|if|unless|must|may|shall|use[ds]?|usage|permi\w*|except\w*"
                   r"|terms|conditions?|banned|evaluat\w*|trial|production|paid|pay\w*|fees?|requir\w*|agreements?"
                   r"|eula|proprietary|confidential\w*|subscri\w*"
                   # Also inside a word: noncommercial, unlicensed, redistribution.
                   r"|\w*(commercial|licen[cs]|distribut|restrict|prohibit|forbid)\w*)\b", re.IGNORECASE)
# The plain form of a copyright line: its beginning, addresses, names, and the small words around names.
YEARS = re.compile(r"(19|20)\d\d([-–](\d{2,4}|present))?", re.IGNORECASE)
BEFORE = {"copyright", "c", "the", "by", "and", "later", "present"}
ADDRESS = re.compile(r"(https?://|mailto:)[^\s<>()]+|[\w.+-]*@[\w./-]+|\b[\w-]+(\.[\w-]+)*\.[a-z]{2,}(/[\w./-]*)?", re.ASCII)
NAME = re.compile(r"[A-ZÀ-ÖØ-ÞĀ-ſ][A-Za-zÀ-ÖØ-öø-ɏ0-9.'’-]*")
HANDLE = re.compile(r"[a-z][a-z0-9-]*")
AROUND = set("affiliates al and authors by contributors copyright de der et file holder holders its la of other "
             "others owner owners people project see team the these van various von".split())
HOLDER = r"(?:copyright (?:holders?|owners?)|authors?|regents)"


def only_names(text):
    """True if a text only says who holds the copyright. One name may be in small letters, if it comes first."""
    if LIMIT.search(text):
        return False
    text = ADDRESS.sub(" ", re.sub(r"\ball rights reserved\W*$", "", text, flags=re.IGNORECASE))
    found = [word.strip(".-–'’") for word in re.split(r"[\s,;:&/|*#\"“”()<>\[\]©]+", text)]
    found = [word for word in found if word]
    while found and (YEARS.fullmatch(found[0]) or found[0].lower() in BEFORE):
        del found[0]
    if found and HANDLE.fullmatch(found[0]):
        del found[0]
    return all(NAME.fullmatch(word) or YEARS.fullmatch(word) or word in AROUND for word in found)


def words(text):
    """The words of a licence text without its title, copyright lines, white space and punctuation."""
    lines = [line for line in text.splitlines()
             if not TITLE.match(line) and not (COPYRIGHT.match(line) and only_names(line))]
    flat = " ".join(" ".join(lines).split())
    flat = re.sub(r"neither the names? of (.{1,80}?) nor the names of (?:its|their) contributors",
                  lambda m: "neither holder nor contributors" if only_names(m.group(1)) else m.group(0), flat,
                  flags=re.IGNORECASE).lower()
    # "1.", "2." or "*" before the conditions of the BSD licences.
    flat = re.sub(r"(?<!\w)\(?[123][.)] (?=redistributions|neither)", "", flat)
    flat = re.sub(rf"\b(?:the )?{HOLDER} (and|or) contributors", r"holder \1 contributors", flat)
    flat = re.sub(r"\b(?:isc|the authors?) (disclaims?|be liable)", r"holder \1", flat)
    # U+FFFD stands for letters in an old encoding that could not be read: they are words too.
    return " ".join(re.findall(r"[^\W_]+|\ufffd", flat))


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
