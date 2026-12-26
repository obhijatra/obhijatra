# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Finds out which tool a spreadsheet was written for and brings it to ODK's dialect."""

from . import kobo, surveycto
from .report import Report
from .source import Source

ODK, KOBO, SURVEYCTO = "odk", "kobo", "surveycto"
DIALECTS = (ODK, KOBO, SURVEYCTO)


def detect(source: Source) -> str:
    counts = {SURVEYCTO: surveycto.signs(source), KOBO: kobo.signs(source)}
    best = max(counts, key=lambda dialect: counts[dialect])
    return best if counts[best] else ODK


def convert(dialect: str, source: Source, report: Report) -> None:
    if dialect == KOBO:
        kobo.convert(source, report)
    elif dialect == SURVEYCTO:
        surveycto.convert(source, report)
