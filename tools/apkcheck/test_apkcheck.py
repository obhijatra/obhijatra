# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Seeded traps for the APK checks: badly aligned native libraries, a wrong ABI, an APK over budget.

The "native libraries" here are tiny made-up ELF headers built in memory; nothing real is used.
"""

import contextlib
import io
import os
import pathlib
import struct
import sys
import tempfile
import unittest
import zipfile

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


def write_apk(path, entries, align_stored=True):
    """Write a zip with (name, data, stored) entries; stored .so files are 16 KB-aligned on request."""
    with zipfile.ZipFile(path, "w") as archive:
        archive.writestr("AndroidManifest.xml", b"made-up")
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
    def check(self, entries, align_stored=True, **budgets):
        with tempfile.TemporaryDirectory() as workdir:
            path = os.path.join(workdir, "made-up.apk")
            write_apk(path, entries, align_stored)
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

    def test_per_abi_share_excludes_the_other_abi(self):
        other = os.urandom(300 * 1024)
        result = self.check([("lib/armeabi-v7a/libbig.so", fake_elf(0x4000, bits=32) + other, False)],
                            per_abi=0.25, total=1)
        problems = result["problems"]
        self.assertTrue(any(item.startswith("armeabi-v7a share") for item in problems), result)
        self.assertFalse(any(item.startswith("arm64-v8a share") for item in problems), result)


if __name__ == "__main__":
    unittest.main()
