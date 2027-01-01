#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Did the gate against forbidden calls and the manifest rules really run, for every module and build variant?

Plain English: a build file can switch off a task, and Gradle then says that all is well. So this looks for the
reports that the two checks leave behind (android/<module>/build/reports/obhijatra): each module that
android/settings.gradle.kts names must have them, each must say in its first line that it passed, and each scan must
have read at least one class.
"""

import argparse
import pathlib
import re
import sys

ALWAYS = ({"main"}, {"debug", "release"})


def first_line_passed(report, problems):
    """The lines of a report that says it passed, or None."""
    if not report.is_file():
        problems.append(f"{report} is not there: its check did not run")
        return None
    lines = report.read_text(encoding="utf-8").splitlines()
    if not lines or " passed in " not in lines[0]:
        problems.append(f"{report} does not say in its first line that the check passed")
        return None
    return lines


def checked(folder, gate, report, problems):
    """Looks at the report of a module's gate and those of all variants that it names. How many these are."""
    lines = first_line_passed(folder / f"{gate}.txt", problems)
    if lines is None:
        return 0
    named = next((line.removeprefix("Checked: ") for line in lines if line.startswith("Checked: ")), "")
    variants = [name for name in named.split(", ") if name]
    if not any(needed <= set(variants) for needed in ALWAYS):
        problems.append(f"{folder / gate}.txt names neither main nor both debug and release: {variants}")
    for variant in variants:
        path = folder / f"{report}-{variant}.txt"
        lines = first_line_passed(path, problems)
        if lines and report == "forbidden-api" and not "".join(lines).partition("Classes read:")[2].strip():
            problems.append(f"{path} has not read a single class")
    return len(variants)


def modules_of(android):
    """The folder of each module, and whether it is an app."""
    settings = (android / "settings.gradle.kts").read_text(encoding="utf-8")
    calls = re.findall(r"^include\(([^)]*)\)", settings, re.MULTILINE)
    names = [name for call in calls for name in re.findall(r'"([^"]+)"', call)]
    folders = [android.joinpath(*name.strip(":").split(":")) for name in names]
    builds = {folder: folder / "build.gradle.kts" for folder in folders}
    return {
        folder: build.is_file() and "plugins.android.application" in build.read_text(encoding="utf-8")
        for folder, build in builds.items()
    }


def check(android):
    """What is wrong, and how many scans and manifests were looked at."""
    problems, scans, manifests = [], 0, 0
    modules = modules_of(android)
    for folder, is_app in modules.items():
        reports = folder / "build/reports/obhijatra"
        scans += checked(reports, "forbiddenApiGate", "forbidden-api", problems)
        if is_app:
            manifests += checked(reports, "manifestRules", "manifest-rules", problems)
    if not scans or not manifests:
        problems.append(f"{len(modules)} modules, {scans} scans and {manifests} manifests: something was not found")
    return problems, f"{len(modules)} modules: {scans} scans of their code and {manifests} merged manifests passed."


def main(arguments=None):
    parser = argparse.ArgumentParser(description=__doc__.partition("\n")[0])
    parser.add_argument("android", nargs="?", default="android", help="the folder with settings.gradle.kts")
    problems, summary = check(pathlib.Path(parser.parse_args(arguments).android))
    for problem in problems:
        print(f"::error::{problem}")
    if not problems:
        print(summary)
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
