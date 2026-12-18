#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Seeded traps for the manifest checks (large heap, debuggable, profileable), on the manifest of a real APK
built by CI.

Plain English: the unit tests use tiny made-up manifests. These traps prove the checks also read the
real compiled manifest that the Android build tools write. For each APK given:
1. control: a copy holding only the real manifest must pass apkcheck (so the real manifest is
   readable, and uses neither android:largeHeap nor a <profileable> element). An APK given with
   --debuggable (the debug test APK) must pass only with --allow-debuggable, and its real manifest must
   be refused without it: the debuggable check reads what the build tools write for a debuggable build;
2. large heap: in a second copy, exactly one entry of the manifest's resource map, android:name, is changed
   to android:largeHeap; apkcheck must then refuse it with the large-heap message;
3. debuggable: in a third copy, the same entry is changed to android:debuggable instead; apkcheck must
   refuse it with the debuggable message, and pass it with --allow-debuggable;
4. profileable: in a fourth copy, the <application> element is renamed <profileable> (both names have 11
   letters, so only those letters in the manifest's string pool change); apkcheck must refuse it with the
   profileable message, even with --allow-debuggable.
Only the manifest is copied, so nothing else in the APK is disturbed. Exits with status 1 if any part
fails for any APK.
Usage: traps.py [APK ...] [--debuggable APK ...]
"""

import argparse
import os
import struct
import sys
import tempfile
import zipfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import apkcheck  # noqa: E402

ANDROID_NAME = 0x01010003  # android.R.attr.name, used by every manifest that declares a component
RENAMED = ("application", "profileable")  # every manifest has <application>; the names are the same length
LARGE_HEAP_MESSAGE = "uses android:largeHeap"
DEBUGGABLE_MESSAGE = "uses android:debuggable"
PROFILEABLE_MESSAGE = "has a <profileable> element"


def manifest_only_apk(path, manifest):
    with zipfile.ZipFile(path, "w") as archive:
        archive.writestr(apkcheck.MANIFEST, manifest)


def problems_of(manifest, workdir, label, allow_debuggable=False):
    path = os.path.join(workdir, f"{label}.apk")
    manifest_only_apk(path, manifest)
    return apkcheck.check_apk(path, ["arm64-v8a", "armeabi-v7a"], None, None, allow_debuggable)["problems"]


def with_name_id(manifest, start, ids, new_id):
    """A copy of the manifest whose one android:name entry in the resource map is `new_id` instead, or
    None unless exactly that one entry changed."""
    changed = bytearray(manifest)
    position = start + 4 * ids.index(ANDROID_NAME)
    assert struct.unpack_from("<I", changed, position)[0] == ANDROID_NAME
    struct.pack_into("<I", changed, position, new_id)
    _, changed_ids = apkcheck.resource_map(bytes(changed))
    if [i for i, (a, b) in enumerate(zip(ids, changed_ids)) if a != b] != [ids.index(ANDROID_NAME)]:
        return None
    return bytes(changed)


def stored_utf16(text):
    """A string as a UTF-16 string pool stores it: its length, its letters, then a 2-byte end mark."""
    return struct.pack("<H", len(text)) + text.encode("utf-16-le") + b"\x00\x00"


def stored_utf8(text):
    """A short ASCII string as a UTF-8 string pool stores it: its two lengths, its letters, then an end mark."""
    return bytes((len(text), len(text))) + text.encode("utf-8") + b"\x00"


def with_element_renamed(manifest, old, new):
    """A copy of the manifest whose string-pool entry `old` reads `new` (same length), so every element
    named `old` is named `new` and nothing else changes, or None unless exactly that happened."""
    names = apkcheck.element_names(manifest)
    for stored in (stored_utf16, stored_utf8):
        if manifest.count(stored(old)) == 1:
            changed = manifest.replace(stored(old), stored(new))
            expected = [new if name == old else name for name in names]
            if old in names and new not in names and apkcheck.element_names(changed) == expected:
                return changed
    return None


def run(apk, debuggable):
    """Return a list of failures for one APK (empty if the control passed and every trap was caught).
    `debuggable` is True for the debug test APK, which must be debuggable and pass with nothing else wrong."""
    with zipfile.ZipFile(apk) as archive:
        entries = [info for info in archive.infolist() if info.filename == apkcheck.MANIFEST]
        if len(entries) != 1:
            return [f"{apk}: {len(entries)} {apkcheck.MANIFEST} entries, expected exactly 1"]
        manifest = archive.read(entries[0])
    start, ids = apkcheck.resource_map(manifest)
    if ids.count(ANDROID_NAME) != 1:
        return [f"{apk}: android:name appears {ids.count(ANDROID_NAME)} times in the resource map, expected 1"]
    names = apkcheck.element_names(manifest)
    failures = []
    with tempfile.TemporaryDirectory() as workdir:
        control = problems_of(manifest, workdir, "control", allow_debuggable=debuggable)
        if control:
            failures.append(f"{apk}: control failed: {control}")
        if debuggable:
            real = problems_of(manifest, workdir, "control-without-option")
            if not any(DEBUGGABLE_MESSAGE in item for item in real):
                failures.append(f"{apk}: the debug test APK's real manifest must use android:debuggable and be "
                                f"refused without --allow-debuggable; apkcheck said {real}")

        large_heap = with_name_id(manifest, start, ids, apkcheck.LARGE_HEAP)
        if large_heap is None:
            failures.append(f"{apk}: the trap must change exactly one resource-map entry")
        else:
            trap = problems_of(large_heap, workdir, "large-heap", allow_debuggable=debuggable)
            if not any(LARGE_HEAP_MESSAGE in item for item in trap):
                failures.append(f"{apk}: trap not caught; apkcheck said {trap}")

        made_debuggable = with_name_id(manifest, start, ids, apkcheck.DEBUGGABLE)
        if made_debuggable is None:
            failures.append(f"{apk}: the debuggable trap must change exactly one resource-map entry")
        else:
            trap = problems_of(made_debuggable, workdir, "debuggable")
            if not any(DEBUGGABLE_MESSAGE in item for item in trap):
                failures.append(f"{apk}: debuggable trap not caught; apkcheck said {trap}")
            allowed = problems_of(made_debuggable, workdir, "debuggable-allowed", allow_debuggable=True)
            if allowed:
                failures.append(f"{apk}: with --allow-debuggable, the debuggable copy must pass; "
                                f"apkcheck said {allowed}")

        profileable = with_element_renamed(manifest, *RENAMED)
        if profileable is None:
            failures.append(f"{apk}: the profileable trap must rename exactly the <{RENAMED[0]}> element, "
                            "stored once in the manifest's string pool")
        else:
            trap = problems_of(profileable, workdir, "profileable", allow_debuggable=True)
            if not any(PROFILEABLE_MESSAGE in item for item in trap):
                failures.append(f"{apk}: profileable trap not caught, even with --allow-debuggable; "
                                f"apkcheck said {trap}")
    if not failures:
        shown = "passes with --allow-debuggable, and is refused without it" if debuggable else "passes"
        print(f"Trap caught: {os.path.basename(apk)}'s real manifest {shown}; with android:largeHeap, with "
              "android:debuggable (unless allowed) or with a <profileable> element, it is refused "
              f"({len(ids)} resource IDs and {len(names)} elements read).")
    return failures


def main(argv):
    parser = argparse.ArgumentParser(description="Seeded traps for apkcheck's manifest checks, on real APKs")
    parser.add_argument("apks", nargs="*", metavar="APK", help="an APK that must not be debuggable (release)")
    parser.add_argument("--debuggable", action="append", default=[], metavar="APK",
                        help="the debug test APK, which must be debuggable (may be given more than once)")
    args = parser.parse_args(argv)
    jobs = [(apk, False) for apk in args.apks] + [(apk, True) for apk in args.debuggable]
    if not jobs:
        parser.print_usage(sys.stderr)
        return 2
    failures = []
    for apk, debuggable in jobs:
        try:
            failures += run(apk, debuggable)
        except (OSError, ValueError, struct.error, zipfile.BadZipFile) as error:
            failures.append(f"{apk}: cannot run the trap ({error})")
    for line in failures:
        print(f"::error::{line}")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
