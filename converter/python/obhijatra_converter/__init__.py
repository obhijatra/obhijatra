# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Obhijatra's XLSForm converter: a spreadsheet in, an ODK XForm out, with help for beginners.

ODK's pyxform does the conversion itself, unmodified. This package reads the spreadsheet without
losing anything, translates KoboToolbox and SurveyCTO spreadsheets into ODK's dialect, checks what
pyxform does not check, and turns every message into a code with the cell it belongs to.
"""
