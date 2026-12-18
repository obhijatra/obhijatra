#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Seeded trap for the large-heap check, on the manifest of a real APK built by CI.

Plain English: the unit tests use tiny made-up manifests. This trap proves the check also reads the
real compiled manifest that the Android build tools write. For each APK given:
1. control: a copy holding only the real manifest must pass apkcheck (so the real manifest is
   readable and does not use android:largeHeap);
2. trap: in a second copy, exactly one entry of the manifest's resource map, android:name, is changed
   to android:largeHeap; apkcheck must then refuse it with the large-heap message.
Only the manifest is copied, so nothing else in the APK is disturbed. Exits with status 1 if either
part fails for any APK.
"""

import os
import struct
import sys
import tempfile
import zipfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import apkcheck  # noqa: E402

ANDROID_NAME = 0x01010003  # android.R.attr.name, used by every manifest that declares a component


def manifest_only_apk(path, manifest):
    with zipfile.ZipFile(path, "w") as archive:
        archive.writestr(apkcheck.MANIFEST, manifest)


def problems_of(manifest, workdir, label):
    path = os.path.join(workdir, f"{label}.apk")
    manifest_only_apk(path, manifest)
    return apkcheck.check_apk(path, ["arm64-v8a", "armeabi-v7a"], None, None)["problems"]


def run(apk):
    """Return a list of failures for one APK (empty if the control passed and the trap was caught)."""
    with zipfile.ZipFile(apk) as archive:
        entries = [info for info in archive.infolist() if info.filename == apkcheck.MANIFEST]
        if len(entries) != 1:
            return [f"{apk}: {len(entries)} {apkcheck.MANIFEST} entries, expected exactly 1"]
        manifest = archive.read(entries[0])
    start, ids = apkcheck.resource_map(manifest)
    if ids.count(ANDROID_NAME) != 1:
        return [f"{apk}: android:name appears {ids.count(ANDROID_NAME)} times in the resource map, expected 1"]
    failures = []
    with tempfile.TemporaryDirectory() as workdir:
        control = problems_of(manifest, workdir, "control")
        if control:
            failures.append(f"{apk}: control failed: {control}")
        changed = bytearray(manifest)
        position = start + 4 * ids.index(ANDROID_NAME)
        assert struct.unpack_from("<I", changed, position)[0] == ANDROID_NAME
        struct.pack_into("<I", changed, position, apkcheck.LARGE_HEAP)
        _, changed_ids = apkcheck.resource_map(bytes(changed))
        if [i for i, (a, b) in enumerate(zip(ids, changed_ids)) if a != b] != [ids.index(ANDROID_NAME)]:
            failures.append(f"{apk}: the trap must change exactly one resource-map entry")
        trap = problems_of(bytes(changed), workdir, "trap")
        if not any("uses android:largeHeap" in item for item in trap):
            failures.append(f"{apk}: trap not caught; apkcheck said {trap}")
    if not failures:
        print(f"Trap caught: {os.path.basename(apk)}'s real manifest passes, and with android:largeHeap "
              f"it is refused ({len(ids)} resource IDs read).")
    return failures


def main(argv):
    if not argv:
        print("usage: traps.py APK [APK ...]", file=sys.stderr)
        return 2
    failures = []
    for apk in argv:
        try:
            failures += run(apk)
        except (OSError, ValueError, struct.error, zipfile.BadZipFile) as error:
            failures.append(f"{apk}: cannot run the trap ({error})")
    for line in failures:
        print(f"::error::{line}")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
