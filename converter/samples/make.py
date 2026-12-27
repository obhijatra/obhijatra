# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Makes the golden XForms with plain pyxform, as installed from PyPI, without any code of ours.

python -m samples.make            write converter/samples/golden/
python -m samples.make --check    only compare, and fail when a file is out of date

Run it in converter/, in a Python that has the packages of bundle.json (see converter/README.md).
Kobo and SurveyCTO samples are written out by hand for ODK first: pyxform converts that twin.
"""

import json
import sys
import tempfile
from importlib.metadata import version
from pathlib import Path

from pyxform.xls2xform import convert

from . import GOLDEN, GOOD, Sample, spreadsheet, with_settings

_BUNDLE = Path(__file__).parent.parent / "bundle.json"


def main() -> int:
    pinned = next(w["version"] for w in json.loads(_BUNDLE.read_text("utf-8"))["wheels"] if w["name"] == "pyxform")
    if version("pyxform") != pinned:
        print(f"The golden files belong to pyxform {pinned}; this is {version('pyxform')}")
        return 1
    files: dict[str, bytes] = {}
    for sample in GOOD:
        files |= _golden(sample)
    on_disk = {path.name for path in GOLDEN.glob("[!.]*")}
    if "--check" in sys.argv[1:]:
        old = sorted(on_disk - set(files))
        old += [n for n, content in files.items() if n not in on_disk or (GOLDEN / n).read_bytes() != content]
        print("\n".join(f"out of date: {name}" for name in old) or f"{len(files)} golden files are right")
        return 1 if old else 0
    GOLDEN.mkdir(exist_ok=True)
    for name in on_disk - set(files):
        (GOLDEN / name).unlink()
    for name, content in files.items():
        (GOLDEN / name).write_bytes(content)
    print(f"Wrote {len(files)} golden files")
    return 0


def _golden(sample: Sample) -> dict[str, bytes]:
    sheets = with_settings(sample, sample.twin) if sample.twin else None
    with tempfile.TemporaryDirectory() as folder:
        # pyxform names a form after its file, so the sample gets a real one.
        path = Path(folder) / f"{sample.name}.xlsx"
        path.write_bytes(spreadsheet(sample, sheets))
        made = convert(path)
    files = {f"{sample.name}.xml": made.xform.encode()}
    if made.itemsets:
        files[f"{sample.name}.itemsets.csv"] = made.itemsets.encode()
    return files


if __name__ == "__main__":
    sys.exit(main())
