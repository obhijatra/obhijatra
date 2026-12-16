#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Obhijatra licence gate (ADR-15 D11 as amended by ADR-18 E-C6; build plan section 2.4).

Plain English: reads the list of libraries that go into the app (written by the Gradle task
`runtimeComponents`), looks up each library's licence in its published Maven description
(the POM file, following "parent" POMs), and judges it against licensing/policy.yaml and
licensing/exceptions.yaml. It exits with status 1 if any library fails.

Verdicts that pass: ALLOW, OWNER-APPROVED, REVIEWED.
Verdicts that fail: DENY, NAMED-BAN, NO-LICENCE, UNKNOWN, NEEDS-OWNER, NOT-FOR-CODE,
CHANGED (a reviewed exception whose POM now says something else), FETCH-FAILED.
"""

import argparse
import fnmatch
import json
import os
import re
import sys
import urllib.error
import urllib.request
import xml.etree.ElementTree as ET

import yaml

PASSING = ("ALLOW", "OWNER-APPROVED", "REVIEWED")
# Worst first: the verdict shown for a library with several licences is the worst one.
SEVERITY = ("DENY", "NAMED-BAN", "NO-LICENCE", "UNKNOWN", "NEEDS-OWNER", "NOT-FOR-CODE",
            "CHANGED", "FETCH-FAILED", "OWNER-APPROVED", "REVIEWED", "ALLOW")
HERE = os.path.dirname(os.path.abspath(__file__))
MAX_PARENT_DEPTH = 6
MAVEN_PATTERN = re.compile(r"[A-Za-z0-9_.*-]+:[A-Za-z0-9_.*-]+(:[A-Za-z0-9_.*-]+)?")


class GateError(Exception):
    """A problem with the gate's own inputs (not a licence verdict)."""


def is_maven_pattern(text):
    return not text.startswith("npm:") and MAVEN_PATTERN.fullmatch(text) is not None


def coordinate_matches(pattern, group, name, version):
    parts = pattern.split(":")
    values = (group, name, version)
    return all(fnmatch.fnmatchcase(values[i], parts[i]) for i in range(len(parts)))


class Policy:
    """The rules from licensing/policy.yaml plus the machine-readable exceptions."""

    def __init__(self, policy, exceptions):
        lists = policy["lists"]
        self.allow = set(lists["allow"]["licences"])
        self.fonts_only = set(lists["allow"].get("fonts_only") or [])
        owner = lists["owner_list"]
        approved = owner.get("ruling") == "approved"
        self.owner_approved = set(owner["licences"]) if approved else set()
        self.owner_pending = set() if approved else set(owner["licences"])
        self.documents_only = set(owner.get("documents_images_data_only") or [])
        self.review_b = {entry["id"] for entry in lists["review_b"]["licences"]}
        self.deny_patterns = list(lists["deny"]["licences"])
        self.named_bans = [
            (ban["match"], ban.get("name", ban["match"]), ban["reason"])
            for ban in policy.get("named_bans") or []
            if is_maven_pattern(ban["match"])
        ]
        policy_ids = {entry["id"] for entry in policy.get("reviewed_exceptions") or []}
        self.exceptions = list(exceptions.get("exceptions") or [])
        for entry in self.exceptions:
            if entry["policy_id"] not in policy_ids:
                raise GateError(
                    f"exceptions.yaml names {entry['policy_id']}, which licensing/policy.yaml does not list"
                )

    def classify(self, spdx):
        """Return the verdict for one SPDX identifier (None means the name was not recognised)."""
        if spdx is None:
            return "UNKNOWN"
        if " WITH " in spdx:
            base = spdx.split(" WITH ", 1)[0]
            verdict = self.classify(base)
            # A WITH exception on an allowed licence needs a recorded review (review_a).
            return "UNKNOWN" if verdict in PASSING else verdict
        if spdx in self.allow:
            return "ALLOW"
        if spdx in self.owner_approved:
            return "OWNER-APPROVED"
        if spdx in self.owner_pending or spdx in self.review_b:
            return "NEEDS-OWNER"
        if spdx in self.fonts_only or spdx in self.documents_only:
            return "NOT-FOR-CODE"
        if any(fnmatch.fnmatchcase(spdx, pattern) for pattern in self.deny_patterns):
            return "DENY"
        return "UNKNOWN"


class Aliases:
    def __init__(self, data):
        self.names = {key: value for key, value in data["names"].items()}
        self.urls = {key: value for key, value in data["urls"].items()}
        self.known_ids = {value.lower(): value for value in list(self.names.values()) + list(self.urls.values())}

    @staticmethod
    def normalise_name(name):
        return re.sub(r"\s+", " ", name.strip().lower()).rstrip(".")

    @staticmethod
    def normalise_url(url):
        text = url.strip().lower()
        text = re.sub(r"^[a-z]+://", "", text)
        text = re.sub(r"^www\.", "", text)
        text = text.rstrip("/")
        text = re.sub(r"\.(txt|html|htm|php)$", "", text)
        return text

    def to_spdx(self, name, url, extra_ids=()):
        """Map one POM licence entry to an SPDX identifier, or None if not recognised."""
        by_name = None
        if name:
            key = self.normalise_name(name)
            by_name = self.names.get(key)
            if by_name is None:
                ids = dict(self.known_ids)
                ids.update({value.lower(): value for value in extra_ids})
                by_name = ids.get(key)
        by_url = self.urls.get(self.normalise_url(url)) if url else None
        if by_name and by_url and by_name != by_url:
            return None  # the name and the address disagree: treat as unknown
        return by_name or by_url


class PomReader:
    """Fetches POM files from Maven-layout repositories, choosing the repository by group."""

    def __init__(self, routes, timeout=30):
        self.routes = [(re.compile(pattern), url.rstrip("/")) for pattern, url in routes]
        self.timeout = timeout
        self.cache = {}

    def repository_for(self, group):
        for pattern, url in self.routes:
            if pattern.fullmatch(group):
                return url
        raise GateError(f"no repository route matches group {group}")

    def fetch(self, group, name, version):
        key = (group, name, version)
        if key in self.cache:
            return self.cache[key]
        base = self.repository_for(group)
        url = f"{base}/{group.replace('.', '/')}/{name}/{version}/{name}-{version}.pom"
        data = None
        if url.startswith("file://"):
            path = urllib.request.url2pathname(url[len("file://"):])
            if os.path.isfile(path):
                with open(path, "rb") as handle:
                    data = handle.read()
        else:
            request = urllib.request.Request(url, headers={"User-Agent": "obhijatra-licencegate"})
            try:
                with urllib.request.urlopen(request, timeout=self.timeout) as response:
                    data = response.read()
            except urllib.error.HTTPError as error:
                if error.code != 404:
                    raise GateError(f"could not read {url}: HTTP {error.code}") from error
            except urllib.error.URLError as error:
                raise GateError(f"could not read {url}: {error.reason}") from error
        root = parse_pom(data) if data is not None else None
        self.cache[key] = root
        return root


def parse_pom(data):
    root = ET.fromstring(data)
    for element in root.iter():
        if isinstance(element.tag, str) and "}" in element.tag:
            element.tag = element.tag.split("}", 1)[1]
    return root


def child_text(element, tag):
    child = element.find(tag)
    if child is None or child.text is None:
        return None
    text = child.text.strip()
    return text or None


def pom_licences(root):
    entries = []
    for licence in root.findall("./licenses/license"):
        entries.append({"name": child_text(licence, "name"), "url": child_text(licence, "url")})
    return entries


def pom_parent(root):
    parent = root.find("./parent")
    if parent is None:
        return None
    coords = tuple(child_text(parent, tag) for tag in ("groupId", "artifactId", "version"))
    return coords if all(coords) else None


def reported_licences(reader, group, name, version):
    """Return (licence entries, where they were found). Raises GateError if the POM is missing."""
    current = (group, name, version)
    for _ in range(MAX_PARENT_DEPTH + 1):
        root = reader.fetch(*current)
        if root is None:
            if current == (group, name, version):
                raise GateError(f"no POM found for {group}:{name}:{version}")
            return [], None
        entries = pom_licences(root)
        if entries:
            return entries, ":".join(current)
        parent = pom_parent(root)
        if parent is None:
            return [], None
        current = parent
    return [], None


def exception_matches(entry, group, name, version):
    return (
        fnmatch.fnmatchcase(group, entry["group"])
        and fnmatch.fnmatchcase(name, entry["name"])
        and fnmatch.fnmatchcase(version, str(entry.get("versions", "*")))
    )


def same_reported(found, expected):
    def key(entries):
        return sorted(((item.get("name") or ""), (item.get("url") or "")) for item in entries)

    return key(found) == key(expected)


def judge(policy, aliases, coordinate, entries):
    """Return (verdict, reason) for one library."""
    group, name, version = coordinate
    for pattern, ban_name, reason in policy.named_bans:
        if coordinate_matches(pattern, group, name, version):
            return "NAMED-BAN", f"{ban_name}: {reason}"
    for entry in policy.exceptions:
        if exception_matches(entry, group, name, version):
            resolved = " AND ".join(entry["resolved_as"])
            if same_reported(entries, entry["expected_reported"]):
                return "REVIEWED", f"{entry['policy_id']} (reviewed): {resolved}"
            return "CHANGED", (
                f"{entry['policy_id']} was reviewed for a different licence; the POM now reports "
                f"{describe(entries)}. Re-review before use."
            )
    if not entries:
        return "NO-LICENCE", "no licence in the POM or its parent POMs"
    extra_ids = policy.allow | policy.owner_approved | policy.review_b
    verdicts = []
    for item in entries:
        spdx = aliases.to_spdx(item.get("name"), item.get("url"), extra_ids)
        verdict = policy.classify(spdx)
        verdicts.append((verdict, spdx or f"unrecognised '{item.get('name') or item.get('url')}'"))
    verdicts.sort(key=lambda pair: SEVERITY.index(pair[0]))
    worst = verdicts[0][0]
    reason = " AND ".join(label for _, label in verdicts)
    return worst, reason


def describe(entries):
    if not entries:
        return "no licence"
    return "; ".join(f"{item.get('name') or '(no name)'} <{item.get('url') or 'no address'}>" for item in entries)


def load_components(path):
    with open(path, encoding="utf-8") as handle:
        data = json.load(handle)
    coordinates = set()
    for items in data["configurations"].values():
        for text in items:
            parts = text.split(":")
            if len(parts) != 3:
                raise GateError(f"not a group:name:version coordinate: {text}")
            coordinates.add(tuple(parts))
    return sorted(coordinates), sorted(data["configurations"])


def run(args):
    with open(args.policy, encoding="utf-8") as handle:
        policy_data = yaml.safe_load(handle)
    with open(args.exceptions, encoding="utf-8") as handle:
        exception_data = yaml.safe_load(handle)
    with open(args.aliases, encoding="utf-8") as handle:
        alias_data = json.load(handle)
    policy = Policy(policy_data, exception_data)
    aliases = Aliases(alias_data)
    routes = []
    for item in args.repo:
        pattern, _, url = item.partition("=")
        if not url:
            raise GateError(f"--repo must be PATTERN=URL, got {item}")
        routes.append((pattern, url))
    reader = PomReader(routes)
    coordinates, configurations = load_components(args.components)
    if len(coordinates) < args.min_components:
        raise GateError(
            f"only {len(coordinates)} libraries listed; expected at least {args.min_components} "
            "(is the component export broken?)"
        )
    results = []
    for coordinate in coordinates:
        try:
            entries, source = reported_licences(reader, *coordinate)
            verdict, reason = judge(policy, aliases, coordinate, entries)
        except GateError as error:
            entries, source = [], None
            verdict, reason = "FETCH-FAILED", str(error)
        results.append({
            "component": ":".join(coordinate),
            "verdict": verdict,
            "reason": reason,
            "reported": entries,
            "licence_found_in": source,
        })
    return results, configurations


def markdown(results, configurations):
    failed = [item for item in results if item["verdict"] not in PASSING]
    lines = [
        "### Licence gate",
        "",
        f"Checked {len(results)} libraries from {', '.join(configurations)}: "
        + ("**all passed**." if not failed else f"**{len(failed)} failed**."),
        "",
        "| Library | Verdict | Reason |",
        "|---|---|---|",
    ]
    ordered = sorted(results, key=lambda item: (SEVERITY.index(item["verdict"]), item["component"]))
    for item in ordered:
        reason = item["reason"].replace("|", "\\|")
        lines.append(f"| `{item['component']}` | {item['verdict']} | {reason} |")
    return "\n".join(lines) + "\n"


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("--components", required=True, help="runtime-components.json from Gradle")
    parser.add_argument("--policy", default="licensing/policy.yaml")
    parser.add_argument("--exceptions", default="licensing/exceptions.yaml")
    parser.add_argument("--aliases", default=os.path.join(HERE, "licence_aliases.json"))
    parser.add_argument("--repo", action="append", required=True,
                        help="GROUP_REGEX=REPOSITORY_URL; the first matching route is used for a group")
    parser.add_argument("--min-components", type=int, default=1)
    parser.add_argument("--report", help="write a Markdown report here")
    parser.add_argument("--json", help="write the verdicts as JSON here")
    args = parser.parse_args(argv)
    try:
        results, configurations = run(args)
    except GateError as error:
        print(f"Licence gate could not run: {error}", file=sys.stderr)
        return 2
    report = markdown(results, configurations)
    print(report)
    if args.report:
        with open(args.report, "w", encoding="utf-8") as handle:
            handle.write(report)
    if args.json:
        with open(args.json, "w", encoding="utf-8") as handle:
            json.dump(results, handle, indent=2)
    return 1 if any(item["verdict"] not in PASSING for item in results) else 0


if __name__ == "__main__":
    sys.exit(main())
