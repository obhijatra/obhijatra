# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Our own sample spreadsheets. golden/ holds what plain pyxform makes of the good ones."""

from pathlib import Path

from . import broken_forms, dialect_forms, odk_forms
from .sample import Sample, spreadsheet, with_settings

GOOD: tuple[Sample, ...] = (*odk_forms.FORMS, *dialect_forms.FORMS)
BROKEN: tuple[Sample, ...] = tuple(broken_forms.FORMS)
GOLDEN = Path(__file__).parent / "golden"

__all__ = ["BROKEN", "GOLDEN", "GOOD", "Sample", "spreadsheet", "with_settings"]
