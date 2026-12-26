#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Licence gate for the server (Go modules) and the website (npm packages).

Plain English: finds every library that goes into the server program or the website, reads the
licence that came with it, and judges it with licensing/policy.yaml, the same rules as for the app.
Tools used only to build or test may also have another OSI-approved licence outside the GPL family,
because nothing of them is shipped (policy, scope.build_only).

A Go module has no licence field, so its licence file is recognised by its wording. A file that is
not recognised fails. With --notices, all licence texts of shipped libraries are written to one file.
"""

import argparse
import json
import pathlib
import re
import subprocess
import sys

import yaml

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parent.parent
sys.path.insert(0, str(HERE))
sys.path.insert(0, str(HERE.parent / "designtokens"))
from licencegate import PASSING, Policy  # noqa: E402
from npm_licences import ExpressionError, banned, declared_licence, judge, npm_bans, parse  # noqa: E402

# OSI-approved, not in the GPL family, and met so far in build tools.
BUILD_ONLY_TOO = {"MPL-2.0"}

# Copied next to the website as they are, not bundled into its scripts.
SHIPPED_APART = {"pyodide"}

LICENCE_FILE = re.compile(r"^(licen[sc]e|copying)([.-].*)?$", re.IGNORECASE)
NOTICE_FILE = re.compile(r"^(notice|patents)([.-].*)?$", re.IGNORECASE)

# Phrases that only the named licence has, after joining all white space.
WORDING = (
    ("Apache-2.0", ("apache license version 2.0, january 2004", "grant of patent license")),
    ("MIT", ("permission is hereby granted, free of charge, to any person obtaining a copy",
             "the software is provided \"as is\", without warranty of any kind")),
    ("ISC", ("permission to use, copy, modify, and/or distribute this software for any purpose",)),
    ("BSD-3-Clause", ("redistribution and use in source and binary forms", "neither the name")),
    ("BSD-2-Clause", ("redistribution and use in source and binary forms",)),
)
# Any of these words means that at least a part is under a licence that needs a closer look.
FOREIGN = re.compile(r"\bgnu\b|\bmozilla\b|\bserver.side.public\b|\bbusiness.source\b|\bcommons.clause\b|\bnon-?commercial\b")


def recognise(text):
    """The SPDX name of a licence text, or None."""
    flat = re.sub(r"\s+", " ", text).lower().replace("“", '"').replace("”", '"')
    if FOREIGN.search(flat):
        return None
    for name, phrases in WORDING:
        if all(phrase in flat for phrase in phrases):
            return name
    return None


def texts(folder, pattern):
    return [(f.name, f.read_text(encoding="utf-8", errors="replace"))
            for f in sorted(pathlib.Path(folder).iterdir()) if f.is_file() and pattern.match(f.name)]


def go_modules(server):
    """Every module with code in the server program: (path, version, folder)."""
    form = "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}"
    out = subprocess.run(["go", "list", "-deps", "-f", form, "./cmd/..."], cwd=server, check=True, capture_output=True, text=True).stdout
    return sorted({tuple(line.split("\t")) for line in out.splitlines() if line.strip()})


def judge_go(policy, modules):
    results = []
    for path, version, folder in modules:
        found = texts(folder, LICENCE_FILE)
        names = [recognise(text) for _, text in found]
        name = f"{path}@{version}"
        if not found:
            results.append((name, "server", False, "no licence file", folder))
        elif None in names:
            results.append((name, "server", False, "licence text not recognised: " + found[names.index(None)][0], folder))
        else:
            verdicts = [policy.classify(n) for n in names]
            results.append((name, "server", all(v in PASSING for v in verdicts), " AND ".join(names), folder))
    return results


def shipped_packages(web):
    """The npm packages whose code is in the built website, as listed by web/scripts/shipped.ts."""
    names = set()
    for file in ("shipped.json", "shipped-workers.json"):
        if (web / file).is_file():
            names |= set(json.loads((web / file).read_text(encoding="utf-8")))
    if not names:
        raise SystemExit("web/shipped.json is missing or empty: run npm run build in web/ first")
    return names


def approved_to_ship(policy_data, name, licence):
    """True for a package that the owner approved to ship unmodified, as separate files."""
    rulings = (policy_data.get("owner_rulings") or {}).get("review_b_shipped") or []
    return any(r.get("status") == "approved" and r.get("licence") == licence
               and re.match(rf"{re.escape(name)}\b", str(r.get("component", "")), re.IGNORECASE) for r in rulings)


def judge_npm(policy, policy_data, web):
    lock = json.loads((web / "package-lock.json").read_text(encoding="utf-8"))
    bans = npm_bans(policy_data)
    shipped = shipped_packages(web)
    results = []
    for path, entry in sorted(lock["packages"].items()):
        if not path or entry.get("link"):
            continue
        name = path.rsplit("node_modules/", 1)[-1]
        label = f"{name}@{entry.get('version', '?')}"
        use = "website" if name in shipped or name in SHIPPED_APART else "build tool"
        manifest = web / path / "package.json"
        if manifest.is_file():
            licence = declared_licence(json.loads(manifest.read_text(encoding="utf-8")))
            if entry.get("license") not in (None, licence):
                results.append((label, use, False, f"lockfile says {entry['license']}, package says {licence}", None))
                continue
        elif entry.get("optional"):
            licence = entry.get("license")
        else:
            results.append((label, use, False, "not installed (run npm ci first)", None))
            continue
        ban = banned(bans, name, entry.get("version"))
        if ban or licence is None:
            results.append((label, use, False, ban or "declares no licence", None))
            continue
        if use == "build tool" and licence in BUILD_ONLY_TOO or approved_to_ship(policy_data, name, licence):
            results.append((label, use, True, licence, web / path if use == "website" else None))
            continue
        try:
            passed, why = judge(policy, parse(licence))
        except ExpressionError as error:
            passed, why = False, str(error)
        results.append((label, use, passed, licence if passed else why, web / path if manifest.is_file() else None))
    return results


def write_notices(path, results):
    parts = ["Obhijatra contains the following libraries by other authors, under their own licences.\n"]
    missing = []
    for name, use, _, licence, folder in results:
        if use == "build tool" or folder is None:
            continue
        found = texts(folder, LICENCE_FILE) + texts(folder, NOTICE_FILE)
        if not found:
            # Some npm packages only name their licence; the name and author are what there is to give.
            missing.append(name)
        parts.append("\n" + "=" * 80 + f"\n{name} ({licence})\n" + "=" * 80 + "\n")
        parts.extend(text.strip() + "\n" for _, text in found)
    pathlib.Path(path).write_text("\n".join(parts), encoding="utf-8")
    return missing


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("--server", action="store_true", help="check the Go modules")
    parser.add_argument("--web", action="store_true", help="check the npm packages")
    parser.add_argument("--notices", help="write the licence texts of shipped libraries to this file")
    parser.add_argument("--report", help="append a Markdown summary to this file")
    args = parser.parse_args(argv)
    policy_data = yaml.safe_load((ROOT / "licensing/policy.yaml").read_text(encoding="utf-8"))
    policy = Policy(policy_data, yaml.safe_load((ROOT / "licensing/exceptions.yaml").read_text(encoding="utf-8")))
    results = []
    if args.server:
        results += judge_go(policy, go_modules(ROOT / "server"))
    if args.web:
        results += judge_npm(policy, policy_data, ROOT / "web")
    failed = [r for r in results if not r[2]]
    lines = ["## Licences of the server and the website", "", "| Used in | Libraries | Fail |", "|---|---|---|"]
    for use in sorted({r[1] for r in results}):
        mine = [r for r in results if r[1] == use]
        lines.append(f"| {use} | {len(mine)} | {sum(not r[2] for r in mine)} |")
    lines += [""] + [f"- `{name}` ({use}): {why}" for name, use, _, why, _ in failed]
    if args.notices:
        missing = write_notices(args.notices, results)
        lines.append(f"Licence texts written; {len(missing)} packages came without a text.")
    text = "\n".join(lines) + "\n"
    print(text)
    if args.report:
        with open(args.report, "a", encoding="utf-8") as handle:
            handle.write(text)
    return 1 if failed or not results else 0


if __name__ == "__main__":
    sys.exit(main())
