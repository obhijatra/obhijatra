# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""The converter's own tests. They run twice: in plain Python with

    python -m unittest discover -s converter/tests -t converter

and, from web/tests/unit/converter/python.test.ts, in the Python that the browser gets.
"""

import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
# At the end, so that the compiled package is the one tested where there is one.
sys.path.append(str(ROOT / "python"))
