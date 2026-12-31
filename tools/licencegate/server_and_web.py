#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Licence gate for the server (Go modules) and the website (npm packages, Python packages of the converter).

Plain English: finds every library that goes into the server program, on every kind of computer it is built
for, or into the website, also when it is packed inside another package. It reads the licence files that came
with each one and judges them with licensing/policy.yaml, the same rules as for the app.
Tools used only to build or test may also have another OSI-approved licence outside the GPL family,
because nothing of them is shipped (policy, scope.build_only).

- A licence file counts only when it is word for word a known text (licence_texts.py). Every licence file of
  a library is judged, not just the first.
- What is packed inside an npm package is read from its source maps, and from the paths (node_modules/name/) that
  packing tools leave in its scripts. Without a source map of a script, a library it depends on but never loads by
  name counts as packed inside too. A name that is not in the lock file, a package without a licence file and a
  package with compiled code (WebAssembly, which nobody can read) fail until licensing/reviewed-libraries.yaml
  describes them. What this cannot see: a library packed into scripts without a source map and without such paths,
  when the package does not say that it depends on it.
- A part of Pyodide under a licence that the policy does not allow by itself waits for the owner's answer
  (waiting_for_owner). It passes only while no file of Pyodide is in the built website.
- The Python packages of the form converter (converter/bundle.json) are fetched for the build and shipped in one
  packed file. Each needs an entry with its text and the SHA-256 of its file in licensing/reviewed-libraries.yaml. The
  gate opens that file: every licence file in it must be part of the reviewed text, and no other file that is shipped
  may name a refused licence, with the rules of tools/snippetcheck/notice_check.py.
- Every section of THIRD-PARTY-NOTICES.txt must be one that somebody has reviewed, word for word.
- Google and Firebase libraries are refused by name, in tools and tests too.

With --notices, all licence texts of shipped libraries are written to one file. The texts for the server program are
also inside it (server/internal/licences/licences.txt), for its page "Server" and "obhijatra licences"; the gate fails
while that file is not the one that --write makes.
"""

import argparse
import datetime
import email
import hashlib
import io
import json
import os
import pathlib
import posixpath
import re
import subprocess
import sys
import urllib.parse
import uuid
import zipfile

import yaml

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parent.parent
sys.path.insert(0, str(HERE))
sys.path.insert(0, str(HERE.parent / "designtokens"))
sys.path.insert(0, str(HERE.parent / "snippetcheck"))
import notice_check  # noqa: E402
from licence_texts import recognise  # noqa: E402
from licencegate import PASSING, Aliases, Policy  # noqa: E402
from npm_licences import ExpressionError, banned, declared_licence, judge, npm_bans, parse  # noqa: E402

# OSI-approved, not in the GPL family, and met so far in build tools.
BUILD_ONLY_TOO = {"MPL-2.0"}

# Copied next to the website as they are, not bundled into its scripts.
SHIPPED_APART = {"pyodide"}

# The computers the server is built for, as in .github/workflows/server-web.yml.
TARGETS = ("linux/amd64", "linux/arm64", "windows/amd64", "darwin/arm64")

# A file is a licence file by its own name or by the name of its folder (LICENSES/), unless it is program code.
LICENCE_FILE = re.compile(r"licen[sc]e|^copying|third[-_ ]?party", re.IGNORECASE)
LICENCE_FOLDER = re.compile(r"^licen[sc]es?$", re.IGNORECASE)
CODE = {".c", ".cc", ".cjs", ".cts", ".go", ".h", ".js", ".json", ".map", ".mjs", ".mts", ".py", ".ts", ".vue"}
NOTICE_FILE = re.compile(r"^(notice|patents)([.-].*)?$", re.IGNORECASE)

# The product and its tools contain no Google or Firebase service (CLAUDE.md, rule 5). Ordinary libraries by
# the Go team (golang.org/x, google.golang.org/protobuf) or by Google's staff (github.com/google) are not one.
# The first rule is for npm and Python packages.
GOOGLE_NAME = re.compile(r"google|firebase|crashlytics|mlkit|admob|recaptcha|gtag|(^|[@/-])ga4?(-|$)")
GOOGLE_GO = re.compile(r"(^|\.)google\.com/|^google\.golang\.org/(api|appengine|cloud|genai|genproto)\b"
                       r"|firebase|googleapis|google-?analytics|googlecloud|googlemaps")
GOOGLE = "Google or Firebase service: never in Obhijatra or its tools (CLAUDE.md, rule 5)"

PUBLIC_DOMAIN = "LicenseRef-Public-Domain"
SCRIPTS = {".js", ".mjs", ".cjs"}

# What a Python package may call its licence, besides the names in licence_aliases.json. A family name fits each of
# its members, because the fixed list of PyPI has no closer one.
PYTHON_NAMES = {"psfl": "PSF-2.0", "psf": "PSF-2.0", "python software foundation license": "PSF-2.0",
                "bsd": "BSD-", "bsd license": "BSD-", "apache software license": "Apache-",
                "isc license (iscl)": "ISC", "the unlicense (unlicense)": "Unlicense", "zlib/libpng license": "Zlib",
                "mit no attribution license (mit-0)": "MIT-0", "zero-clause bsd (0bsd)": "0BSD",
                "boost software license 1.0 (bsl-1.0)": "BSL-1.0"}
DECLARED = re.compile(r"""^\s*__licen[cs]e__\s*(?::[^=]*)?=\s*["']([^"']+)["']""", re.MULTILINE)
COMPILED = b"AGFzbQEAAAA"  # how every WebAssembly file begins, when it is written as text inside a script
LOADED = re.compile(rb"""(?:\bfrom|\bimport|\brequire)\s*\(?\s*["']((?:@[^/"']+/)?[^/"']+)""")
# A path that a packing tool leaves in a script, also "node_modules/.pnpm/a@1.0.0/node_modules/a/". Names never
# begin with a dot; .bin and .pnpm do.
PACKED = re.compile(rb"node_modules/((?:@[\w.~-]+/)?[\w~-][\w.~-]*)/")
SCRIPT_MAP = re.compile(r"\.[cm]?js\.map$")
REVIEW = "licensing/reviewed-libraries.yaml"
PROGRAM = ROOT / "server/internal/licences/licences.txt"
WRITE = "python3 tools/licencegate/server_and_web.py --server --write"
ALIASES = Aliases(json.loads((HERE / "licence_aliases.json").read_text(encoding="utf-8")))


def sha256(data):
    return hashlib.sha256(data).hexdigest()


class Reviewed:
    """licensing/reviewed-libraries.yaml, with the texts it points to in THIRD-PARTY-NOTICES.txt."""

    def __init__(self, data, notices):
        self.files = {(e["library"], e["sha256"]): e["licence"] for e in data.get("licence_files") or []}
        self.libraries, self.own_files = data.get("libraries") or [], data.get("own_files") or []
        self.questions = data.get("questions_for_the_owner") or []
        rule = "=" * 80 + "\n"
        introduction = notices.partition(rule)[0]
        sections = re.findall(r"^={80}\n([^\n]+)\n={80}\n(.*?)(?=^={80}\n|\Z)", notices, re.M | re.S)
        # A heading that is written in another way would hide its section from everything below.
        if introduction + "".join(rule + heading + "\n" + rule + text for heading, text in sections) != notices:
            raise SystemExit("THIRD-PARTY-NOTICES.txt: a heading must be one line between two lines of 80 equals signs; "
                             "there is one that is not, so its section cannot be read")
        if introduction.strip() and sha256(introduction.strip().encode()) != data.get("introduction_sha256"):
            raise SystemExit(f"THIRD-PARTY-NOTICES.txt: the text before the first section is not the reviewed one ({REVIEW})")
        texts, reviewed, self.texts = {heading: text.strip() for heading, text in sections}, set(), []
        for entry in self.libraries + self.own_files:
            if "text" not in entry:
                if not entry.get("no_text"):
                    raise SystemExit(f"{REVIEW}: {entry['name']} has no text and no reason under no_text")
                continue
            entry["words"] = texts.get(entry["text"], "")
            if sha256(entry["words"].encode()) != entry["sha256"]:
                raise SystemExit(f"{REVIEW}: the text '{entry['text']}' of {entry['name']} is not the reviewed one")
            reviewed.add(entry["text"])
            self.texts.append(entry)
        for heading, text in sections:
            if heading not in reviewed or text.strip() != texts[heading]:
                raise SystemExit(f"THIRD-PARTY-NOTICES.txt: nobody has reviewed the section '{heading}' (see {REVIEW})")

    def own(self, label):
        """The entry of a package that was published without a licence file."""
        return next((e for e in self.libraries if "inside" not in e and label == f"{e['name']}@{e['version']}"), None)

    def inside(self, label):
        """The entries of everything a package carries that the lock file does not name."""
        return [e for e in self.libraries if label in e.get("inside", [])]


def accepted(policy, licence):
    """True if policy.yaml allows every part of a reviewed licence.

    Public domain, and an allowed licence WITH an exception, pass only in a reviewed entry (policy.yaml, review_a).
    """
    return all(part == PUBLIC_DOMAIN or policy.classify(part.partition(" WITH ")[0]) in PASSING
               for part in licence.split(" AND "))


def judge_waiting(policy, entry, in_site):
    """Judges a part whose licence needs the owner's answer: (passed, licence or what is wrong).

    A licence on the list "deny" of policy.yaml never passes, whatever is written in the entry.
    """
    licence, answer = entry["licence"], entry.get("owner_answer") or {}
    if any(policy.classify(part) == "DENY" for part in licence.split(" AND ")):
        return False, f"{licence} is not allowed"
    if answer.get("status") == "approved" and isinstance(answer.get("date"), datetime.date) and answer.get("record"):
        if "text" in entry:
            return True, licence
        missing = "its text is not in THIRD-PARTY-NOTICES.txt"
    else:
        missing = "the owner has not approved it"
    return not in_site, f"{licence}, but {missing}" if in_site else licence


def files_in(folder):
    """The files of one package, without the packages installed inside it."""
    for here, folders, files in os.walk(folder):
        folders[:] = sorted(f for f in folders if f != "node_modules")
        for name in sorted(files):
            yield pathlib.Path(here, name)


def is_licence_file(path):
    """path is the place of a file in its package."""
    named = LICENCE_FILE.search(path.name) or any(LICENCE_FOLDER.match(part) for part in path.parts[:-1])
    return named and path.suffix.lower() not in CODE


def licence_files(folder):
    for file in files_in(folder):
        path = file.relative_to(folder)
        if is_licence_file(path):
            yield path.as_posix(), file.read_bytes()


def judge_texts(policy, reviewed, library, files, too=frozenset()):
    """Judges every licence file of a library: (passed, licences or what is wrong, the texts to print)."""
    names, wrong, texts = [], [], []
    for path, data in files:
        text = data.decode("utf-8", errors="replace")
        name = recognise(text) or reviewed.files.get((library, sha256(data)))
        if name is None:
            wrong.append(f"{path} is not word for word a known licence (see {REVIEW})")
        elif name not in too and policy.classify(name) not in PASSING:
            wrong.append(f"{path} is {name}, which is not allowed")
        names.append(name)
        texts.append(text)
    return not wrong, "; ".join(wrong) or " AND ".join(sorted(set(filter(None, names)))), texts


def notice_texts(folder):
    return [f.read_text(encoding="utf-8", errors="replace")
            for f in sorted(pathlib.Path(folder).iterdir()) if f.is_file() and NOTICE_FILE.match(f.name)]


def go_list(server, target, *what):
    """The modules with code in some packages, when built for one kind of computer: {(path, version, folder)}."""
    system, _, processor = target.partition("/")
    form = "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}"
    env = os.environ | {"CGO_ENABLED": "0", "GOOS": system, "GOARCH": processor}
    out = subprocess.run(["go", "list", "-deps", "-f", form, *what], cwd=server, env=env, check=True,
                         stdout=subprocess.PIPE, text=True).stdout
    return {tuple(line.split("\t")) for line in out.splitlines() if line.strip()}


def go_modules(server):
    """Every module of the server program on any computer, then those that only its tests use."""
    shipped = set().union(*(go_list(server, target, "./cmd/...") for target in TARGETS))
    tests = set().union(*(go_list(server, target, "-test", "./...") for target in TARGETS))
    return [(*m, "server") for m in sorted(shipped)] + [(*m, "server test") for m in sorted(tests - shipped)]


def judge_go(policy, reviewed, modules):
    results = []
    for path, version, folder, use in modules:
        too = set() if use == "server" else BUILD_ONLY_TOO
        passed, why, texts = judge_texts(policy, reviewed, path, licence_files(folder), too)
        if GOOGLE_GO.search(path.lower()):
            passed, why = False, GOOGLE
        elif not texts:
            passed, why = False, "no licence file"
        results.append((f"{path}@{version}", use, passed, why, texts + notice_texts(folder)))
    return results


def go_itself(server):
    """Where Go is, whose own library is part of every program."""
    return pathlib.Path(subprocess.run(["go", "env", "GOROOT"], cwd=server, check=True, stdout=subprocess.PIPE,
                                       text=True).stdout.strip())


def judge_go_itself(policy, reviewed, folder):
    """The other licence files in that folder are those of Go's tools, which are not in our programs."""
    passed, why, texts = judge_texts(policy, reviewed, "go", [("LICENSE", (folder / "LICENSE").read_bytes())])
    return ("Go and its standard library", "server", passed, why, texts + notice_texts(folder))


def judge_program(texts, file):
    """Are these the texts that are built into the program?"""
    same = file.is_file() and file.read_text(encoding="utf-8") == texts
    return (file.name, "server", same, "" if same else f"{file} is not that of the present libraries: run {WRITE}", [])


def package_name(path):
    first, _, rest = path.rsplit("node_modules/", 1)[1].partition("/")
    return f"{first}/{rest.partition('/')[0]}" if first.startswith("@") else first


def shipped_packages(web, site):
    """The npm packages whose code is in the built website, as listed by web/scripts/shipped.ts."""
    parts = {}
    for file in ("shipped.json", "shipped-workers.json"):
        if (web / file).is_file():
            parts |= json.loads((web / file).read_text(encoding="utf-8"))
    names = {name for part in parts.values() for name in part["packages"]}
    if not names:
        raise SystemExit("web/shipped.json is missing or empty: run npm run build in web/ first")
    for script in sorted((site / "assets").glob("*.js")):
        if f"assets/{script.name}" not in parts:
            raise SystemExit(f"web/shipped.json does not list {script.name}, so it is not about this website: "
                             "run npm run build in web/ again")
    return names


def packed_inside(folder, dependencies):
    """What is inside a built package: names of npm packages, and "../name" for a neighbour from its project."""
    scripts = [file.read_bytes() for file in files_in(folder) if file.suffix in SCRIPTS]
    maps = [file for file in files_in(folder) if file.suffix == ".map"]
    found = {name.decode() for script in scripts for name in PACKED.findall(script)}
    # A map of types only (index.d.ts.map) says nothing about the scripts.
    if not any(SCRIPT_MAP.search(file.name) for file in maps):
        loaded = {name.decode() for script in scripts for name in LOADED.findall(script)}
        found |= {name for name in dependencies if name not in loaded and not name.startswith("@types/")}
    for file in maps:
        data = json.loads(file.read_text(encoding="utf-8"))
        here = file.parent.relative_to(folder).as_posix()
        for part in [data] + [section["map"] for section in data.get("sections") or []]:
            for source in part.get("sources") or []:
                source = posixpath.normpath(posixpath.join(here, part.get("sourceRoot") or "", source or ""))
                if "node_modules/" in source:
                    found.add(package_name(source))
                elif neighbour := re.match(r"(\.\./)+[^/]+", source):
                    found.add(neighbour.group(0))
    return found


def has_compiled_code(folder):
    return any(f.suffix == ".wasm" or f.suffix in SCRIPTS and COMPILED in f.read_bytes() for f in files_in(folder))


def in_built_website(name, folder, site):
    """True if a file of a package is in the built website, under its own name or under another."""
    if not (site / "index.html").is_file():
        raise SystemExit(f"{site} holds no website: run npm run build in web/ first")
    ours = {sha256(file.read_bytes()) for file in files_in(folder) if file.stat().st_size}
    return any(name in file.relative_to(site).as_posix().lower() or sha256(file.read_bytes()) in ours
               for file in files_in(site))


def approved_to_ship(policy_data, name, licence):
    """True for a package that the owner approved to ship unmodified, as separate files."""
    rulings = (policy_data.get("owner_rulings") or {}).get("review_b_shipped") or []
    return any(r.get("status") == "approved" and r.get("licence") == licence
               and re.match(rf"{re.escape(name)}\b", str(r.get("component", "")), re.IGNORECASE) for r in rulings)


def part_label(entry, label):
    return f"{entry['name']} {entry['version']}, inside {label}"


def judge_part(policy, entry, label, in_site=True):
    """Judges the entry of something that a package carries inside it."""
    passed = accepted(policy, entry["licence"])
    why = entry["licence"] if passed else f"{entry['licence']} is not allowed"
    if entry.get("waiting_for_owner"):
        passed, why = judge_waiting(policy, entry, in_site)
    if GOOGLE_NAME.search(entry["name"].lower()):
        passed, why = False, GOOGLE
    return part_label(entry, label), "website", passed, why, [entry.get("words") or entry["no_text"]]


def judge_contents(policy, reviewed, label, folder, dependencies, locked, in_site):
    """Judges what is packed inside a shipped package: (results, names of packages that are in the lock file).

    in_site is False only for a package that will be copied next to the website, but is not there yet.
    """
    results, entries = [], reviewed.inside(label)
    own = reviewed.own(label) or {}
    known = {name for e in entries for name in [e["name"], *e.get("seen_as", [])]} | set(own.get("seen_as", []))
    names = packed_inside(folder, dependencies) - {label.rsplit("@", 1)[0]}
    for name in sorted(names - locked - known):
        results.append((name, "website", False, f"inside {label}, but not in the lock file or in {REVIEW}", []))
    if has_compiled_code(folder) and not entries:
        results.append((label, "website", False, f"has compiled code; list what is in it in {REVIEW}", []))
    results += [judge_part(policy, e, label, in_site) for e in entries]
    return results, names & locked


def judge_declared(policy, policy_data, name, entry, folder, use):
    """Judges the licence that an npm package names itself: (licence, what is wrong or None)."""
    licence = entry.get("license")
    if (folder / "package.json").is_file():
        licence = declared_licence(json.loads((folder / "package.json").read_text(encoding="utf-8")))
        if entry.get("license") not in (None, licence):
            return licence, f"lockfile says {entry['license']}, package says {licence}"
    elif not entry.get("optional") or use == "website":
        return licence, "not installed (run npm ci first)"
    if GOOGLE_NAME.search(name.lower()):
        return licence, GOOGLE
    ban = banned(npm_bans(policy_data), name, entry.get("version"))
    if ban or licence is None:
        return licence, ban or "declares no licence"
    if use == "build tool" and licence in BUILD_ONLY_TOO or approved_to_ship(policy_data, name, licence):
        return licence, None
    try:
        passed, why = judge(policy, parse(licence))
    except ExpressionError as error:
        passed, why = False, str(error)
    return licence, None if passed else why


def judge_npm(policy, policy_data, reviewed, web, site):
    packages = json.loads((web / "package-lock.json").read_text(encoding="utf-8"))["packages"]
    places = {}
    for path, entry in packages.items():
        if path and not entry.get("link"):
            places.setdefault(path.rsplit("node_modules/", 1)[-1], []).append(path)
    results = []

    # A shipped package can carry others, which then are shipped too, and so on.
    bundled = shipped_packages(web, site)
    shipped, waiting = set(), bundled | SHIPPED_APART & set(places)
    while waiting:
        name = min(waiting)
        waiting.remove(name)
        shipped.add(name)
        if name not in places:
            results.append((name, "website", False, "shipped, but not in the lock file", []))
        for path in places.get(name, []):
            entry = packages[path]
            in_site = name not in SHIPPED_APART - bundled or in_built_website(name, web / path, site)
            more, names = judge_contents(policy, reviewed, f"{name}@{entry.get('version', '?')}", web / path,
                                         entry.get("dependencies") or {}, set(places), in_site)
            results += more
            waiting |= names - shipped

    for name, path in sorted((name, path) for name, paths in places.items() for path in paths):
        label = f"{name}@{packages[path].get('version', '?')}"
        use = "website" if name in shipped else "build tool"
        licence, wrong = judge_declared(policy, policy_data, name, packages[path], web / path, use)
        texts = []
        if use == "website" and not wrong:
            passed, why, texts = judge_texts(policy, reviewed, name, licence_files(web / path))
            own = reviewed.own(label)
            if not texts and own and own["licence"] == licence:
                texts = [own.get("words") or own["no_text"]]
            elif not texts:
                passed, why = False, f"came without a licence text (see {REVIEW})"
            wrong = None if passed else why
            texts += notice_texts(web / path)
        results.append((label, use, not wrong, wrong or licence, texts))
    return results


def fits(declared, licence):
    """True if what a Python package calls its licence is what its reviewed entry says."""
    parts = set(licence.split(" AND "))

    def known(name):
        name = ALIASES.to_spdx(name, None, parts) or PYTHON_NAMES.get(name.lower(), name)
        return name in parts or name.endswith("-") and any(part.startswith(name) for part in parts)

    flat = " ".join(declared.split())
    if known(flat):  # also "The MIT License (MIT)", whose brackets belong to the name
        return True
    names = re.split(r"\s+(and|or)\s+", re.sub(r"[()]", " ", flat).strip(), flags=re.IGNORECASE)
    chosen = any if {word.lower() for word in names[1::2]} == {"or"} else all
    return chosen(known(name.strip()) for name in names[::2])


def declared_by_wheel(archive):
    """How a Python package, and each one packed inside it, names its licence: (its name or None, [names]) for each."""
    packages = [(None, [])]
    for path in archive.namelist():
        if not re.search(r"(^|/)[^/]+\.(dist-info/METADATA|egg-info/PKG-INFO|egg-info)$", path):
            continue
        data = email.message_from_bytes(archive.read(path))
        # Some packages put the whole text into "License": its first line is the title.
        names = [line.strip().splitlines()[0] for line in data.get_all("License", [])
                 if line.strip() not in ("", "UNKNOWN")]
        names += data.get_all("License-Expression", [])
        names += [line.rsplit(" :: ", 1)[-1] for line in data.get_all("Classifier", [])
                  if line.startswith("License ::") and line != "License :: OSI Approved"]
        if re.fullmatch(r"[^/]+\.dist-info/METADATA", path):
            packages[0][1].extend(names)
        else:
            packages.append((str(data.get("Name") or path), names))
    return packages


# Refused licences by the short names that people use for them, wherever they stand in a text. The Unlicense
# speaks of any purpose, "commercial or non-commercial".
SHORT_NAME = re.compile(
    r"\b(?:(?:[AL]?GPL|MPL|EPL|EUPL|CDDL|OSL|SSPL|BUSL|FSL|RSAL|GFDL)(?:v?\d[\d.]*)?"
    r"|(?:CC[ -])?BY[ -](?:NC|SA|ND)(?:v?\d[\d.]*)?|BSL[ -]?1\.1|elastic[ -]?2\.0|ELv2"
    r"|share[ -]?alike|no[ -]?derivatives|copyleft|proprietary"
    r"|(?<!commercial or )non[ -]?commercial|not for commercial (?:use|purposes?)|commons[ -]clause|sustainable use|used for good, not evil"
    r"|commercial use is (?:not (?:permitted|allowed)|prohibited|forbidden)"
    r"|(?:general|mozilla|eclipse|(?:server[ -]side|european union)) public licen[cs]e"
    r"|(?:business|functional) source licen[cs]e|elastic licen[cs]e|open software licen[cs]e"
    r"|common development and distribution licen[cs]e|free documentation licen[cs]e)\b", re.IGNORECASE)
# Other signs that look like the hyphen: one that does not break, dashes and the minus.
HYPHENS = str.maketrans(dict.fromkeys("\u2010\u2011\u2012\u2013\u2014\u2212", "-"))


def refused_words(rules, entry):
    """What in the text of a reviewed entry speaks of a refused licence, or None.

    A known licence must be the one of the entry. In any other text a refused licence may be named only when "mentions"
    says why: Python's licence, for example, tells which of its old versions fit the GPL. The reason holds for the text
    it was written about, and for no later one.
    """
    name = recognise(entry["words"])
    if name:
        return None if name in entry["licence"].split(" AND ") else f"its text is {name}, not {entry['licence']}"
    if reason := entry.get("mentions"):
        if isinstance(reason, dict) and reason.get("why") and reason.get("sha256") == entry["sha256"]:
            return None
        return "its reason under mentions was not written about this text (why, and the sha256 of the text)"
    bare = (line for line in entry["words"].splitlines() if notice_check.BARE_LICENCE_LINE.match(line.strip().lower()))
    found = next(bare, None) or next(iter(notice_check.check_text("LICENSE", entry["words"], rules, {"LICENSE"})), None)
    if not found and (short := SHORT_NAME.search(" ".join(entry["words"].translate(HYPHENS).split()))):
        found = short.group()
    return f"its text speaks of a refused licence: {found}" if found else None


def judge_notices(rules, reviewed):
    """Every section of THIRD-PARTY-NOTICES.txt whose text does not go with its entry."""
    wrong = ((entry, refused_words(rules, entry)) for entry in reviewed.texts)
    return [(entry["name"], "notices", False, f"{why} (see {REVIEW})", []) for entry, why in wrong if why]


def judge_wheel(rules, wheel, entry, parts, left_out, cache):
    """What is wrong with the file of a Python package, or None. What the converter leaves out does not count.

    `parts` are the entries of what is packed inside it."""
    if wrong := refused_words(rules, entry):
        return wrong
    file = cache / wheel["url"].rsplit("/", 1)[-1]
    if not file.is_file():
        return f"{file.name} is not in {cache.name}: run npm run build in web/ first"
    data = file.read_bytes()
    if not wheel["sha256"] == entry.get("wheel_sha256") == sha256(data):
        return f"{file.name} is not the reviewed file (wheel_sha256 in {REVIEW})"
    with zipfile.ZipFile(io.BytesIO(data)) as archive:
        if not any(is_licence_file(pathlib.PurePosixPath(path)) for path in archive.namelist()):
            return "came without a licence file"
        (_, names), *others = declared_by_wheel(archive)
        if not names and not entry.get("declares_nothing"):
            return f"does not say its own licence: read its files, and note that in {REVIEW} (declares_nothing: true)"
        for declared in names:
            if not fits(declared, entry["licence"]):
                return f"calls its own licence '{declared}', but it is {entry['licence']} in {REVIEW}"
        for name, theirs in others:
            part = next((p for p in parts if p["name"].lower() == name.lower()), None)
            if part is None or not all(fits(declared, part["licence"]) for declared in theirs):
                licence = ", ".join(theirs) or "no licence named"
                return f"holds {name} ({licence}), which {REVIEW} does not list as inside it"
        for path in archive.namelist():
            if path.endswith("/") or path.startswith(tuple(left_out)):
                continue
            text = notice_check.decode(archive.read(path))
            if text is None:
                return f"{path} is no text, so nobody can read its licence"
            if is_licence_file(pathlib.PurePosixPath(path)):
                if text.strip() not in entry["words"]:
                    return f"{path} is not part of the reviewed text"
            elif wrong := next((name for name in DECLARED.findall(text) if not fits(name, entry["licence"])), None):
                return f"{path} calls its licence '{wrong}', but it is {entry['licence']} in {REVIEW}"
            elif found := notice_check.check_text(path, text, rules, {path}):
                return str(found[0])
    return None


def judge_converter(policy, policy_data, reviewed, bundle, cache):
    """Judges the Python packages of the form converter (converter/bundle.json), whose files are in `cache`."""
    results, rules = [], notice_check.Policy(policy_data)
    for wheel in bundle["wheels"]:
        label = f"{wheel['name']}@{wheel['version']}"
        entry = reviewed.own(label)
        if GOOGLE_NAME.search(wheel["name"].lower()):
            wrong = GOOGLE
        elif entry is None or "words" not in entry:
            wrong = f"has no reviewed licence text (see {REVIEW})"
        elif entry["licence"] != wheel["licence"]:
            wrong = f"is {wheel['licence']} in converter/bundle.json, but {entry['licence']} in {REVIEW}"
        elif not accepted(policy, entry["licence"]):
            wrong = f"{entry['licence']} is not allowed"
        elif sorted(wheel.get("alsoHolds") or []) != sorted(part["text"] for part in reviewed.inside(label) if "text" in part):
            wrong = f"has other parts under alsoHolds in converter/bundle.json than in {REVIEW}"
        else:
            wrong = judge_wheel(rules, wheel, entry, reviewed.inside(label), bundle["leftOut"], cache)
        results.append((label, "website", not wrong, wrong or entry["licence"], [] if wrong else [entry["words"]]))
        results += [judge_part(policy, part, label) for part in reviewed.inside(label)]
    return results


def all_notices(results, uses=("website", "server")):
    parts = ["Obhijatra contains the following libraries by other authors, under their own licences.\n"]
    for name, use, _, licence, texts in results:
        if use in uses and texts:
            parts.append("\n" + "=" * 80 + f"\n{name} ({licence})\n" + "=" * 80 + "\n")
            parts.extend(text.strip() + "\n" for text in texts)
    return "\n".join(parts)


def bill_of_materials(version, groups, reviewed=()):
    """What is inside a release, in a form that other programs read (CycloneDX 1.6): each library of others that is
    shipped, with its version and licence. `groups` are results by the kind of name that their libraries have, and
    `reviewed` the entries of what is packed inside others."""
    parts, insides = {}, {part_label(e, label): (e, label) for e in reviewed for label in e.get("inside") or []}
    for kind, results in groups:
        for label, use, passed, licence, _ in results:
            if use not in ("server", "website") or not passed or not licence:
                continue
            part = {"type": "library", "bom-ref": label, "licenses": [{"expression": licence}]}
            if label in insides:  # no package of its own, so there is no address for it
                entry, package = insides[label]
                part |= {"name": entry["name"], "version": entry["version"], "description": f"inside {package}"}
            else:
                name, _, number = label.rpartition("@")
                part |= {"name": name, "version": number, "purl": f"pkg:{kind}/{urllib.parse.quote(name)}@{urllib.parse.quote(number)}"}
                if name.startswith("github.com/ncruces/go-sqlite3-wasm/"):
                    part["description"] = "SQLite, the database of the server, translated for Go"
            parts[label] = part
    program = {"type": "application", "bom-ref": "obhijatra", "name": "obhijatra", "version": version}
    # A number for this list, which GitHub asks for before it signs one; the same content always gets the same.
    number = uuid.uuid5(uuid.NAMESPACE_URL, json.dumps([version, sorted(parts.items())]))
    return {"bomFormat": "CycloneDX", "specVersion": "1.6", "serialNumber": f"urn:uuid:{number}", "version": 1, "metadata": {"component": program},
            "components": [parts[key] for key in sorted(parts)],
            "dependencies": [{"ref": "obhijatra", "dependsOn": sorted(parts)}]}


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("--server", action="store_true", help="check the Go modules")
    parser.add_argument("--web", action="store_true", help="check the npm packages")
    parser.add_argument("--notices", help="write the licence texts of shipped libraries to this file")
    parser.add_argument("--write", action="store_true", help="with --server: write the texts that are built into the program")
    parser.add_argument("--bill", nargs=2, metavar=("VERSION", "FILE"),
                        help="write the list of shipped libraries to this file (CycloneDX)")
    parser.add_argument("--report", help="append a Markdown summary to this file")
    args = parser.parse_args(argv)
    policy_data = yaml.safe_load((ROOT / "licensing/policy.yaml").read_text(encoding="utf-8"))
    policy = Policy(policy_data, yaml.safe_load((ROOT / "licensing/exceptions.yaml").read_text(encoding="utf-8")))
    reviewed = Reviewed(yaml.safe_load((ROOT / REVIEW).read_text(encoding="utf-8")),
                        (ROOT / "THIRD-PARTY-NOTICES.txt").read_text(encoding="utf-8"))
    results, groups = judge_notices(notice_check.Policy(policy_data), reviewed), []
    if args.server:
        if args.write:
            PROGRAM.touch()  # without it the program is not complete, and Go cannot say what is in it
        program = [judge_go_itself(policy, reviewed, go_itself(ROOT / "server"))]
        program += judge_go(policy, reviewed, go_modules(ROOT / "server"))
        texts = all_notices(program, ("server",))
        if args.write:
            PROGRAM.write_text(texts, encoding="utf-8")
        results += [*program, judge_program(texts, PROGRAM)]
        number = subprocess.run(["go", "env", "GOVERSION"], cwd=ROOT / "server", check=True, stdout=subprocess.PIPE, text=True).stdout
        groups.append(("golang", [(f"stdlib@{number.strip().removeprefix('go')}", *program[0][1:]), *program[1:]]))
    if args.web:
        groups.append(("npm", judge_npm(policy, policy_data, reviewed, ROOT / "web", ROOT / "server/internal/webui/dist")))
        bundle = json.loads((ROOT / "converter/bundle.json").read_text(encoding="utf-8"))
        groups.append(("pypi", judge_converter(policy, policy_data, reviewed, bundle, ROOT / "converter/.cache")))
        results += groups[-2][1] + groups[-1][1]
    failed = [r for r in results if not r[2]]
    lines = ["## Licences of the server and the website", "", "| Used in | Libraries | Fail |", "|---|---|---|"]
    for use in sorted({r[1] for r in results}):
        mine = [r for r in results if r[1] == use]
        lines.append(f"| {use} | {len(mine)} | {sum(not r[2] for r in mine)} |")
    lines += [""] + [f"- `{name}` ({use}): {why}" for name, use, _, why, _ in failed]
    lines += [""] + [f"- Question for the owner: {question}" for question in reviewed.questions]
    if args.notices:
        own = [(e["name"], "website", True, e["licence"], [e["words"]]) for e in reviewed.own_files if args.web and "words" in e]
        pathlib.Path(args.notices).write_text(all_notices(results + own), encoding="utf-8")
    if args.bill:
        version, file = args.bill
        pathlib.Path(file).write_text(json.dumps(bill_of_materials(version, groups, reviewed.libraries), indent=1) + "\n", encoding="utf-8")
    text = "\n".join(lines) + "\n"
    print(text)
    if args.report:
        with open(args.report, "a", encoding="utf-8") as handle:
            handle.write(text)
    return 1 if failed or not results else 0


if __name__ == "__main__":
    sys.exit(main())
