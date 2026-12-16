#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Seeded traps for the offline licence-notice check (spike S-15-4).

Plain English: feeds every made-up file in tools/snippetcheck/traps to the real check, as if it sat
at an ordinary path in the app, and makes sure that each trap (a pasted GPL-3.0 header, a GPL
licence tag, an MPL-2.0 notice, a piece of AGPL text without its name, short notices that use only a
licence's abbreviation, copyright lines without a year, and more) makes the check FAIL with the
expected rule, while the controls PASS. It then runs the command-line tool on copies
of the same files and checks its exit status. Exits with status 1 if anything behaves differently.
"""

import pathlib
import shutil
import subprocess
import sys
import tempfile

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parent.parent
TRAPS = HERE / "traps"
sys.path.insert(0, str(HERE))

import notice_check  # noqa: E402

KOTLIN = "android/app/src/main/kotlin/io/github/obhijatra/app/trap/"
PORTED = KOTLIN + "PortedWithProvenance.kt"

# (what it proves, fixture, path it pretends to have, expected outcome, rule that must appear)
CASES = [
    ("Pasted GPL-3.0 licence header", "gpl3-header.kt.txt", KOTLIN + "Gpl3Header.kt", "fail", "gnu-licence-name"),
    ("GPL licence tag (SPDX identifier)", "spdx-gpl.kt.txt", KOTLIN + "SpdxGpl.kt", "fail", "spdx-licence"),
    ("Pasted MPL-2.0 notice", "mpl2-notice.kt.txt", KOTLIN + "Mpl2Notice.kt", "fail", "mpl-notice"),
    ("AGPL text without the licence's name, under our own header", "agpl-fragment.kt.txt",
     KOTLIN + "AgplFragment.kt", "fail", "agpl-network-clause"),
    ("LGPL-2.1 notice split over comment lines", "lgpl-notice.java.txt", KOTLIN + "LgplNotice.java", "fail",
     "or-later-notice"),
    ("GPL-2.0 preamble pasted into a document", "gpl2-preamble.md.txt", "docs/notes.md", "fail", "gpl-preamble"),
    ("MPL-2.0 licence tag", "spdx-mpl.kt.txt", KOTLIN + "SpdxMpl.kt", "fail", "spdx-licence"),
    ("Licence tag with a WITH exception", "spdx-with-exception.java.txt", KOTLIN + "WithException.java", "fail",
     "spdx-with"),
    ("Someone else's copyright line, file not in PROVENANCE.csv", "foreign-copyright.kt.txt",
     KOTLIN + "Ported.kt", "fail", "foreign-copyright"),
    ("CC BY-SA licence text in a document", "cc-by-sa.md.txt", "docs/icons.md", "fail", "cc-by-sa-nc-nd"),
    ("SSPL licence text", "sspl.go.txt", "server/internal/trap/sspl.go", "fail", "sspl"),
    ("CC-BY-4.0 licence tag in code (documents only)", "spdx-cc-by-4.txt", KOTLIN + "CcBy.kt", "fail",
     "spdx-licence"),
    ("Short GPL notice ('licensed under' plus an abbreviation)", "short-gpl-notice.kt.txt",
     KOTLIN + "ShortGpl.kt", "fail", "gpl-short-notice"),
    ("GNU plus a GPL abbreviation", "short-gpl-notice.kt.txt", KOTLIN + "ShortGpl2.kt", "fail",
     "gnu-gpl-abbreviation"),
    ("JSDoc licence tag naming a GPL licence", "jsdoc-licence.js.txt", "design-tokens/trap.js", "fail",
     "licence-tag-refused"),
    ("LGPL abbreviation followed by 'licensed'", "lgpl-suffix.kt.txt", KOTLIN + "LgplLicensed.kt", "fail",
     "abbreviation-licensed"),
    ("Comment line holding only an MPL name and version", "bare-mpl.kt.txt", KOTLIN + "BareMpl.kt", "fail",
     "bare-licence-line"),
    ("Link to gnu.org/copyleft", "copyleft-url.kt.txt", KOTLIN + "CopyleftUrl.kt", "fail", "gnu-licence-url"),
    ("Licence name quoted with '>' and split over two lines", "quoted-notice.md.txt", "docs/quoted.md", "fail",
     "gnu-licence-name"),
    ("Licence tag in lower case", "lowercase-spdx.kt.txt", KOTLIN + "LowerSpdx.kt", "fail", "spdx-licence"),
    ("Copyright line without a year", "yearless-copyright.kt.txt", KOTLIN + "Yearless.kt", "fail",
     "foreign-copyright"),
    ("Copyright line with the year after the name", "year-after-copyright.kt.txt", KOTLIN + "YearAfter.kt",
     "fail", "foreign-copyright"),
    ("Author tag naming someone else", "author-tag.kt.txt", KOTLIN + "Author.kt", "fail", "foreign-author"),
    ("Copyright line naming someone else beside Obhijatra's holder", "mixed-holder.kt.txt",
     KOTLIN + "MixedHolder.kt", "fail", "foreign-copyright"),
    ("Control: Obhijatra file that mentions licences by abbreviation", "own-file.kt.txt", KOTLIN + "Clean.kt",
     "pass", None),
    ("Control: document that names licences in plain words", "docs-prose.md.txt", "docs/licences.md", "pass", None),
    ("Control: ported Apache-2.0 file recorded in PROVENANCE.csv", "foreign-copyright.kt.txt", PORTED, "pass",
     None),
    ("Control: CC-BY-4.0 licence tag in a document", "spdx-cc-by-4.txt", "docs/figure-credits.md", "pass", None),
    ("Control: document that uses short licence names in prose", "short-forms-prose.md.txt", "docs/rules.md",
     "pass", None),
    ("Control: Obhijatra's own header inside quoted strings in code", "own-header-in-strings.mjs.txt",
     "design-tokens/header.mjs", "pass", None),
]


def main():
    policy = notice_check.Policy.load(ROOT / "licensing" / "policy.yaml")
    provenance = {PORTED}
    failures = 0
    for proves, fixture, path, expected, rule in CASES:
        text = (TRAPS / fixture).read_text(encoding="utf-8")
        findings = notice_check.check_text(path, text, policy, provenance)
        outcome = "fail" if findings else "pass"
        rules = sorted({item.rule for item in findings})
        ok = outcome == expected and (rule is None or rule in rules)
        failures += 0 if ok else 1
        print(f"{'OK  ' if ok else 'BAD '} {proves}: expected {expected}"
              + (f" with rule '{rule}'" if rule else "") + f", got {outcome} {rules}")

    # The command-line tool, end to end: traps must give exit status 1, controls 0.
    with tempfile.TemporaryDirectory() as temp:
        root = pathlib.Path(temp)
        (root / "licensing").mkdir()
        shutil.copy(ROOT / "licensing" / "policy.yaml", root / "licensing" / "policy.yaml")
        (root / "PROVENANCE.csv").write_text(
            "path,origin,source,source_ref,licence,copyright,notes\n"
            f"{PORTED},third-party code,https://example.org,v1,Apache-2.0,Example Corp,made up for the trap\n",
            encoding="utf-8")
        groups = {"fail": [], "pass": []}
        for _, fixture, path, expected, _ in CASES:
            target = root / path
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(TRAPS / fixture, target)
            groups[expected].append(path)
        for expected, paths in groups.items():
            result = subprocess.run([sys.executable, "-I", str(HERE / "notice_check.py"), "--root", str(root), *paths],
                                    capture_output=True, text=True, check=False)
            want = 1 if expected == "fail" else 0
            missing = [path for path in paths if expected == "fail" and f"{path}:" not in result.stdout]
            ok = result.returncode == want and not missing
            failures += 0 if ok else 1
            print(f"{'OK  ' if ok else 'BAD '} command line on the {len(paths)} '{expected}' files: "
                  f"exit status {result.returncode} (expected {want})"
                  + (f"; files not reported: {missing}" if missing else ""))
            if not ok:
                print(result.stdout + result.stderr)

    print(f"{len(CASES) + 2} checks, {failures} unexpected.")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
