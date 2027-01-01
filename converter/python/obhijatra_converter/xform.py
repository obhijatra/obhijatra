# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Reads back what the person needs to know from the finished XForm."""

import re
from functools import lru_cache
from typing import Any
from xml.etree.ElementTree import Element, ParseError

from defusedxml.ElementTree import fromstring

from .report import Report
from .source import Source
from .vocabulary import MEDIA_KEYS

_XFORMS = "{http://www.w3.org/2002/xforms}"
_XHTML = "{http://www.w3.org/1999/xhtml}"
_FILE_ADDRESS = re.compile(r"^jr://(images|audio|video|file-csv|file)/(.+)$")
_KINDS = {"images": "image", "audio": "audio", "video": "video", "file-csv": "csv"}
_LANGUAGE_CODE = re.compile(r"\(([A-Za-z]{2,3}(?:-[A-Za-z0-9]{2,8})*)\)\s*$")
_ITEMSETS = "itemsets.csv"
_ATTRIBUTES = {
    "submission_url": "action",
    "auto_send": "{http://openrosa.org/xforms}auto-send",
    "auto_delete": "{http://openrosa.org/xforms}auto-delete",
}


def parse(xform: str) -> Element:
    """Parse the XForm; this is also the check that it is well formed."""
    return fromstring(xform.encode("utf-8"), forbid_dtd=True)


def unreadable_in_name(name: str) -> str | None:
    """
    The first letter of a name that our own programs cannot read in an XML name, or None.

    pyxform follows the newest rules for names. The XML readers of Python and Go, which our server
    uses, follow older ones. They refuse emoji and also a few letters of real words, such as the
    Bangla khanda ta.
    """
    if name.isascii():
        return None
    if not _is_readable(name[0]):
        return name[0]
    return next((letter for letter in name[1:] if not _is_readable(f"_{letter}")), None)


@lru_cache(maxsize=1024)
def _is_readable(name: str) -> bool:
    try:
        parse(f"<{name}/>")
    except ParseError:
        return False
    return True


def settings_of(root: Element) -> dict[str, Any]:
    """The settings the form really has, whether they were typed or filled in."""
    instance = root.find(f".//{_XFORMS}model/{_XFORMS}instance")
    primary = instance[0] if instance is not None and len(instance) else None
    title = root.find(f"{_XHTML}head/{_XHTML}title")
    settings = {
        "formId": primary.get("id", "") if primary is not None else "",
        "version": primary.get("version", "") if primary is not None else "",
        "title": (title.text or "") if title is not None else "",
    }
    submission = root.find(f".//{_XFORMS}model/{_XFORMS}submission")
    if submission is not None and submission.get("base64RsaPublicKey"):
        settings["encrypted"] = True
    default = root.find(f".//{_XFORMS}itext/{_XFORMS}translation[@default]")
    if default is not None:
        settings["defaultLanguage"] = default.get("lang", "")
    return settings


def languages_of(root: Element) -> list[dict[str, Any]]:
    languages = []
    for translation in root.iterfind(f".//{_XFORMS}itext/{_XFORMS}translation"):
        name = translation.get("lang", "")
        language: dict[str, Any] = {"name": name, "default": "default" in translation.attrib}
        code = _LANGUAGE_CODE.search(name)
        if code:
            language["code"] = code[1]
        languages.append(language)
    return languages


def lists_written(root: Element) -> set[str]:
    """The shared lists that the form adds rows to or changes."""
    return {entity.get("dataset", "") for entity in root.iter(f"{_XFORMS}entity")}


def expected_files(root: Element, source: Source, itemsets: bool) -> list[dict[str, Any]]:
    """Every file the form will ask for, and the first cell that names it."""
    cells = _cells_with_files(source)
    files: dict[str, dict[str, Any]] = {}
    for element in root.iter():
        for text in (element.get("src"), element.text):
            match = _FILE_ADDRESS.match(text.strip()) if text and "jr://" in text else None
            if match and match[2] not in files:
                name = match[2]
                kind = _KINDS.get(match[1]) or name.rsplit(".", 1)[-1].lower()
                files[name] = {"name": name, "kind": kind}
                at = cells.get(name) or cells.get(name.rsplit(".", 1)[0])
                if at:
                    files[name]["at"] = at
    if itemsets:
        # The converter makes this one itself.
        files[_ITEMSETS] = {"name": _ITEMSETS, "kind": "csv", "made": True}
    return list(files.values())


def _cells_with_files(source: Source) -> dict[str, Any]:
    places: dict[str, Any] = {}
    for role in ("survey", "choices"):
        table = source.get(role)
        if table is None:
            continue
        for row in table.filled():
            for column in table.columns.values():
                text = row.cells.get(column.header)
                if not text:
                    continue
                if column.key in (*MEDIA_KEYS, "default"):
                    places.setdefault(text, table.at(row, column))
                elif column.key == "type" and role == "survey" and "." in text:
                    places.setdefault(text.split(" ")[-1], table.at(row, column))
                elif column.key == "type" and text.endswith("-external"):
                    places.setdefault(table.value(row, "name"), table.at(row, column))
                elif "pulldata(" in text:
                    for name in re.findall(r"pulldata\(\s*['\"]([^'\"]+)['\"]", text):
                        places.setdefault(name, table.at(row, column))
    return places


def check_files(expected: list[dict[str, Any]], given: list[str], report: Report) -> None:
    """Compare the files the form asks for with the files the person has added."""
    have = set(given)
    folded = {name.casefold(): name for name in given}
    asked = set()
    for file in expected:
        name = file["name"]
        asked.add(name)
        if name in have or file.get("made"):
            continue
        other = folded.get(name.casefold())
        if other:
            asked.add(other)
            report.warning("media_file_case", file.get("at"), file=name, found=other)
        else:
            report.warning("media_file_missing", file.get("at"), file=name)
    for name in sorted(have - asked):
        report.hint("media_file_unused", None, file=name)
