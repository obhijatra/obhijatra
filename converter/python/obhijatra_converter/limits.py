# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Limits on what the converter accepts. A spreadsheet comes from outside, so it is never trusted."""

MAX_FILE_BYTES = 20 * 1024 * 1024
# A zip file can unpack to thousands of times its size; these stop it before it is unpacked.
MAX_UNPACKED_BYTES = 120 * 1024 * 1024
MAX_ENTRIES = 5_000
MAX_SHEETS = 100
MAX_COLUMNS = 1_000
MAX_ROWS = 100_000
MAX_CELLS = 2_000_000
# Excel itself allows no longer text in one cell.
MAX_CELL_TEXT = 32_767
# Expressions are read by a small parser of our own; nesting deeper than this is refused.
MAX_EXPRESSION_DEPTH = 100
# Groups inside groups. pyxform calls itself for each level, and a browser gives it little room.
MAX_GROUP_DEPTH = 50
# After this many messages more of them help nobody.
MAX_MESSAGES = 300
# Words compared to find what a misspelt one was meant to be. In a form with thousands of mistakes
# the first ones get a suggestion, and the rest do not keep the person waiting.
MAX_COMPARISONS = 40_000
