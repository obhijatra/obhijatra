# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Used by converter/build.mjs only: packs the Python code the browser loads into one small zip.

The code is compiled here, with the very Python that will run it, because compiling in the browser
would cost every visitor more than a second. The order, the dates and the compiled files depend on
nothing but the sources, so the same sources always give the same bytes.
"""

import importlib.util
import marshal
import os
import zipfile
from io import BytesIO

_DATE = (1980, 1, 1, 0, 0, 0)
# "Hash-based, do not check": Python then never looks for a source file.
_UNCHECKED = (1).to_bytes(4, "little")


def pack(root: str, left_out: list[str]) -> bytes:
    """Every module under root as a compiled file, and everything else as it is."""
    target = BytesIO()
    with zipfile.ZipFile(target, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as archive:
        for path in sorted(_files(root)):
            name = os.path.relpath(path, root)
            if name.startswith(tuple(left_out)) or name.endswith((".pyi", "/RECORD", "/METADATA", "/WHEEL")):
                continue
            with open(path, "rb") as file:
                content = file.read()
            if name.endswith(".py"):
                name, content = name + "c", _compiled(name, content)
            entry = zipfile.ZipInfo(name, _DATE)
            entry.compress_type = zipfile.ZIP_DEFLATED
            entry.external_attr = 0o644 << 16
            archive.writestr(entry, content)
    return target.getvalue()


def _files(root: str) -> list[str]:
    return [os.path.join(folder, name) for folder, _, names in os.walk(root) for name in names]


def _compiled(name: str, source: bytes) -> bytes:
    code = compile(source, name, "exec", dont_inherit=True, optimize=0)
    return importlib.util.MAGIC_NUMBER + _UNCHECKED + importlib.util.source_hash(source) + marshal.dumps(code)
