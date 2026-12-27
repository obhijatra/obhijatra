#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Which of the app's tests were skipped, and why.

Plain English: a test that lacks something, such as the server program, is skipped, and Gradle still says that all
is well. This reads the reports that Gradle's tests have left (build/test-results) and names every skipped test with
its reason. With --none a skipped test is a failure, for the runs that give the tests all they need; --but names
classes that may be skipped there too. Finding no reports at all is always a failure.
"""

import argparse
import pathlib
import sys
import xml.etree.ElementTree as ET


def read(folders):
    """The number of tests that ran, and (class, test, reason) of each that did not."""
    ran, skipped = 0, []
    files = [file for folder in folders for file in sorted(pathlib.Path(folder).glob("**/build/test-results/*/TEST-*.xml"))]
    for file in files:
        for case in ET.parse(file).getroot().iter("testcase"):
            found = case.find("skipped")
            if found is None:
                ran += 1
                continue
            # "org.junit.AssumptionViolatedException: the reason", or nothing for a test that is switched off.
            reason = (found.get("message") or "").partition(": ")[2].partition("\n")[0]
            skipped.append((case.get("classname", "").rpartition(".")[2], case.get("name", ""), reason or "switched off"))
    return ran, skipped


def main(arguments=None):
    parser = argparse.ArgumentParser(description=__doc__.partition("\n")[0])
    parser.add_argument("folders", nargs="+", help="where to look for build/test-results")
    parser.add_argument("--none", action="store_true", help="fail when a test was skipped")
    parser.add_argument("--but", action="append", default=[], metavar="CLASS", help="a class that may be skipped")
    parser.add_argument("--summary", help="a file to add the list to, such as $GITHUB_STEP_SUMMARY")
    given = parser.parse_args(arguments)
    ran, skipped = read(given.folders)
    lines = [f"{ran} tests ran, {len(skipped)} were skipped."]
    lines += [f"- {where}: {name} ({reason})" for where, name, reason in skipped]
    print("\n".join(lines))
    if given.summary:
        with open(given.summary, "a", encoding="utf-8") as file:
            file.write("\n### Skipped tests of the Android app\n\n" + "\n".join([lines[0], "", *lines[1:]]) + "\n")
    if ran + len(skipped) == 0:
        print("::error::there are no reports of tests")
        return 1
    missing = [where for where, _, _ in skipped if where not in given.but]
    if given.none and missing:
        print(f"::error::{len(missing)} tests were skipped, although this run promises them all they need")
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
