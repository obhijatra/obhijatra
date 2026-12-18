# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Seeded traps for the APK checks: badly aligned native libraries, a wrong ABI, an APK over budget,
and a manifest that uses android:largeHeap, cannot be read, or is not there exactly once.

The "native libraries" and manifests here are tiny made-up files built in memory; nothing real is used.
tools/apkcheck/traps.py runs the large-heap trap on a real CI-built APK's manifest.
"""

import contextlib
import io
import os
import pathlib
import struct
import sys
import tempfile
import unittest
import warnings
import zipfile
import zlib

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

import apkcheck  # noqa: E402


def fake_elf(align, bits=64):
    """A minimal ELF file with one PT_LOAD program header whose alignment is `align`."""
    if bits == 64:
        header = bytearray(64)
        header[:6] = b"\x7fELF\x02\x01"
        struct.pack_into("<Q", header, 0x20, 64)  # e_phoff
        struct.pack_into("<HH", header, 0x36, 56, 1)  # e_phentsize, e_phnum
        program = struct.pack("<IIQQQQQQ", 1, 5, 0, 0, 0, 120, 120, align)
    else:
        header = bytearray(52)
        header[:6] = b"\x7fELF\x01\x01"
        struct.pack_into("<I", header, 0x1C, 52)
        struct.pack_into("<HH", header, 0x2A, 32, 1)
        program = struct.pack("<IIIIIIII", 1, 0, 0, 0, 84, 84, 5, align)
    return bytes(header) + program


NAME, VERSION_CODE, MIN_SDK = 0x01010003, 0x0101021B, 0x0101020C  # android:name, versionCode, minSdkVersion


def chunk(kind, body, header_size=8):
    """One chunk of a compiled Android XML file: a `header_size`-byte header (type, header size, total
    size, then zero padding), then the body."""
    header = struct.pack("<HHI", kind, header_size, header_size + len(body))
    return header + b"\x00" * (header_size - len(header)) + body


def axml(ids=(NAME, VERSION_CODE, MIN_SDK), before=b""):
    """A minimal compiled manifest: the file header, optional chunks, then a resource map of `ids`."""
    body = before + chunk(apkcheck.XML_RESOURCE_MAP, struct.pack(f"<{len(ids)}I", *ids))
    return chunk(apkcheck.XML_FILE, body)


def write_apk(path, entries, align_stored=True, manifests=None):
    """Write a zip with (name, data, stored) entries; stored .so files are 16 KB-aligned on request.

    `manifests` is the list of AndroidManifest.xml contents to write (default: one valid manifest).
    """
    with zipfile.ZipFile(path, "w") as archive:
        for manifest in [axml()] if manifests is None else manifests:
            archive.writestr("AndroidManifest.xml", manifest)
        for name, data, stored in entries:
            info = zipfile.ZipInfo(name)
            info.compress_type = zipfile.ZIP_STORED if stored else zipfile.ZIP_DEFLATED
            if stored and align_stored:
                archive.fp.seek(0, os.SEEK_END)
                start = archive.fp.tell() + 30 + len(name.encode())
                padding = (-(start + 4)) % apkcheck.PAGE_16K
                info.extra = struct.pack("<HH", 0xD935, padding) + b"\x00" * padding
            archive.writestr(info, data)


class ApkCheckTests(unittest.TestCase):
    def check(self, entries, align_stored=True, manifests=None, **budgets):
        with tempfile.TemporaryDirectory() as workdir:
            path = os.path.join(workdir, "made-up.apk")
            with warnings.catch_warnings():
                warnings.simplefilter("ignore")  # zipfile warns about a duplicate name, which one trap needs
                write_apk(path, entries, align_stored, manifests)
            return apkcheck.check_apk(path, ["arm64-v8a", "armeabi-v7a"],
                                      budgets.get("per_abi", 25), budgets.get("total", 40))

    def test_no_native_code_passes(self):
        self.assertEqual(self.check([])["problems"], [])

    def test_16k_aligned_libraries_pass(self):
        result = self.check([("lib/arm64-v8a/libgood.so", fake_elf(0x4000), True),
                             ("lib/armeabi-v7a/libgood.so", fake_elf(0x4000, bits=32), True)])
        self.assertEqual(result["problems"], [])
        self.assertEqual(result["native_libraries"], 2)

    def test_trap_4k_segment_alignment_fails(self):
        result = self.check([("lib/arm64-v8a/libold.so", fake_elf(0x1000), True)])
        self.assertTrue(any("aligned to 4096 bytes" in item for item in result["problems"]), result)

    def test_trap_4k_segment_alignment_fails_32_bit(self):
        result = self.check([("lib/armeabi-v7a/libold.so", fake_elf(0x1000, bits=32), False)])
        self.assertTrue(any("aligned to 4096 bytes" in item for item in result["problems"]), result)

    def test_trap_stored_library_off_boundary_fails(self):
        result = self.check([("lib/arm64-v8a/libgood.so", fake_elf(0x4000), True)], align_stored=False)
        self.assertTrue(any("not on a 16 KB boundary" in item for item in result["problems"]), result)

    def test_trap_unexpected_abi_fails(self):
        result = self.check([("lib/x86_64/libgood.so", fake_elf(0x4000), True)])
        self.assertTrue(any("x86_64 is not allowed" in item for item in result["problems"]), result)

    def test_trap_not_an_elf_fails(self):
        result = self.check([("lib/arm64-v8a/libfake.so", b"not a library", False)])
        self.assertTrue(any("cannot read it" in item for item in result["problems"]), result)

    def test_trap_size_budget(self):
        big = os.urandom(200 * 1024)
        result = self.check([("assets/big.bin", big, True)], align_stored=False, per_abi=0.1, total=1)
        self.assertTrue(any("over the 0.1 MB budget" in item for item in result["problems"]), result)
        result = self.check([("assets/big.bin", big, True)], align_stored=False, per_abi=1, total=0.1)
        self.assertTrue(any("over the 0.1 MB budget" in item for item in result["problems"]), result)

    def test_no_size_budget_still_checks_alignment(self):
        big = os.urandom(200 * 1024)
        result = self.check([("assets/big.bin", big, True)], align_stored=False, per_abi=None, total=None)
        self.assertEqual(result["problems"], [])
        result = self.check([("assets/big.bin", big, True), ("lib/arm64-v8a/libold.so", fake_elf(0x1000), False)],
                            align_stored=False, per_abi=None, total=None)
        self.assertTrue(any("aligned to 4096 bytes" in item for item in result["problems"]), result)

    def test_command_line_no_size_budget_option(self):
        with tempfile.TemporaryDirectory() as workdir:
            path = os.path.join(workdir, "made-up.apk")
            write_apk(path, [("assets/big.bin", os.urandom(200 * 1024), True)], False)
            with contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(apkcheck.main([path, "--budget-total-mb", "0.1"]), 1)
                self.assertEqual(apkcheck.main([path, "--budget-total-mb", "0.1", "--no-size-budget"]), 0)

    def test_manifest_without_large_heap_passes(self):
        string_pool = chunk(0x0001, b"\x00" * 20, header_size=28)
        self.assertEqual(self.check([], manifests=[axml(before=string_pool)])["problems"], [])

    def test_trap_large_heap_fails(self):
        result = self.check([], manifests=[axml((NAME, apkcheck.LARGE_HEAP, VERSION_CODE))])
        self.assertTrue(any("uses android:largeHeap" in item for item in result["problems"]), result)

    def test_trap_large_heap_fails_with_a_size_budget_off(self):
        result = self.check([], manifests=[axml((apkcheck.LARGE_HEAP,))], per_abi=None, total=None)
        self.assertTrue(any("uses android:largeHeap" in item for item in result["problems"]), result)

    def test_trap_missing_manifest_fails(self):
        result = self.check([], manifests=[])
        self.assertTrue(any("0 AndroidManifest.xml entries" in item for item in result["problems"]), result)

    def test_trap_two_manifests_fail(self):
        result = self.check([], manifests=[axml(), axml((apkcheck.LARGE_HEAP,))])
        self.assertTrue(any("2 AndroidManifest.xml entries" in item for item in result["problems"]), result)

    def test_trap_unreadable_manifests_fail(self):
        good = axml()
        cases = {
            "text instead of compiled XML": b"<manifest/>",
            "too short": good[:6],
            "cut off": good[:-4],
            "chunk larger than the file": good[:8] + struct.pack("<HHI", 0x0180, 8, 4096) + good[16:],
            "chunk header too small": good[:8] + struct.pack("<HHI", 0x0180, 4, 12) + good[16:],
            "map size not a multiple of 4": chunk(apkcheck.XML_FILE, chunk(apkcheck.XML_RESOURCE_MAP, b"\x00" * 6)),
            "no resource map": chunk(apkcheck.XML_FILE, chunk(0x0001, b"\x00" * 20, header_size=28)),
            "two resource maps": chunk(apkcheck.XML_FILE, good[8:] + good[8:]),
        }
        for label, manifest in cases.items():
            with self.subTest(label):
                result = self.check([], manifests=[manifest])
                self.assertTrue(any("AndroidManifest.xml: cannot read it" in item for item in result["problems"]),
                                result)

    def test_large_heap_id_is_androids_own(self):
        # Independent of apkcheck: android.R.attr.largeHeap is 16843610 (0x0101035a) in Android's API
        # reference, and `aapt2 dump resources android.jar` lists "0x0101035a attr/largeHeap PUBLIC".
        self.assertEqual(apkcheck.LARGE_HEAP, 16843610)

    def test_app_attribute_ids_pass(self):
        self.assertEqual(self.check([], manifests=[axml((NAME, 0x7F010000))])["problems"], [])

    def test_trap_attribute_id_from_another_package_fails(self):
        # A shared-library ID (package byte 0x05) that Android could remap to largeHeap.
        result = self.check([], manifests=[axml((NAME, 0x0501035A))])
        self.assertTrue(any("0x0501035A, from neither Android nor the app" in item for item in result["problems"]),
                        result)

    def test_trap_renamed_zip_entry_fails(self):
        # The real manifest is renamed for Python by a "Unicode path" field (0x7075), and a clean decoy
        # takes its name; Android reads entries by their raw names, so it would see the real one.
        def renamed(raw, shown):
            data = struct.pack("<BL", 1, zlib.crc32(raw.encode())) + shown.encode()
            info = zipfile.ZipInfo(raw)
            info.extra = struct.pack("<HH", 0x7075, len(data)) + data
            return info

        with tempfile.TemporaryDirectory() as workdir:
            path = os.path.join(workdir, "made-up.apk")
            with zipfile.ZipFile(path, "w") as archive:
                archive.writestr(renamed("AndroidManifest.xml", "res/hidden.xml"), axml((apkcheck.LARGE_HEAP,)))
                archive.writestr(renamed("res/raw/x.xml", "AndroidManifest.xml"), axml())
            with zipfile.ZipFile(path) as archive:
                if all(info.filename == info.orig_filename for info in archive.infolist()):
                    self.skipTest("this Python ignores the Unicode path field, so the trick cannot work here")
            result = apkcheck.check_apk(path, ["arm64-v8a", "armeabi-v7a"], 25, 40)
        problems = result["problems"]
        self.assertTrue(any("2 AndroidManifest.xml entries" in item for item in problems), result)
        self.assertTrue(any("also carries the name 'res/hidden.xml'" in item for item in problems), result)

    def test_resource_map_reports_where_the_ids_are(self):
        data = axml((NAME, MIN_SDK))
        start, ids = apkcheck.resource_map(data)
        self.assertEqual(ids, [NAME, MIN_SDK])
        self.assertEqual(struct.unpack_from("<I", data, start)[0], NAME)

    def test_per_abi_share_excludes_the_other_abi(self):
        other = os.urandom(300 * 1024)
        result = self.check([("lib/armeabi-v7a/libbig.so", fake_elf(0x4000, bits=32) + other, False)],
                            per_abi=0.25, total=1)
        problems = result["problems"]
        self.assertTrue(any(item.startswith("armeabi-v7a share") for item in problems), result)
        self.assertFalse(any(item.startswith("arm64-v8a share") for item in problems), result)


if __name__ == "__main__":
    unittest.main()
