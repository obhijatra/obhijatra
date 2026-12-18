# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Seeded traps for the APK checks: badly aligned native libraries, a wrong ABI, an APK over budget,
and a manifest that uses android:largeHeap or android:debuggable, holds a <profileable> element, cannot
be read, or is not there exactly once.

The "native libraries" and manifests here are tiny made-up files built in memory; nothing real is used.
tools/apkcheck/traps.py runs the large-heap, debuggable and profileable traps on real CI-built APKs' manifests.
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


def axml(ids=(NAME, VERSION_CODE, MIN_SDK), before=b"", after=b""):
    """A minimal compiled manifest: the file header, optional chunks, a resource map of `ids`, then
    optional chunks (elements)."""
    body = before + chunk(apkcheck.XML_RESOURCE_MAP, struct.pack(f"<{len(ids)}I", *ids)) + after
    return chunk(apkcheck.XML_FILE, body)


NO_NAMESPACE = 0xFFFFFFFF  # an element or attribute with no namespace


def stored(text, utf8=False):
    """One string as a string pool stores it: its length (UTF-8 pools also give the byte length first as
    UTF-16 units), its letters, then an end mark. Long lengths take two units, the first with its top bit set."""
    def length(value, unit):
        top = 0x80 if unit == 1 else 0x8000
        if value < top:
            return value.to_bytes(unit, "little")
        return (top | value >> (8 * unit)).to_bytes(unit, "little") + (value & (top * 2 - 1)).to_bytes(unit, "little")

    if utf8:
        raw = text.encode("utf-8")
        return length(len(text.encode("utf-16-le")) // 2, 1) + length(len(raw), 1) + raw + b"\x00"
    raw = text.encode("utf-16-le")
    return length(len(raw) // 2, 2) + raw + b"\x00\x00"


def pool(entries, utf8=False, header_size=apkcheck.STRING_POOL_HEADER, offsets=None):
    """A string pool chunk holding already-stored `entries` (see stored()); `offsets` overrides where
    each one is said to start."""
    if offsets is None:
        offsets, position = [], 0
        for entry in entries:
            offsets.append(position)
            position += len(entry)
    data = b"".join(entries)
    data += b"\x00" * (-len(data) % 4)
    fields = struct.pack("<5I", len(offsets), 0, apkcheck.UTF8_POOL if utf8 else 0,
                         header_size + 4 * len(offsets), 0)
    body = struct.pack(f"<{len(offsets)}I", *offsets) + data
    header = struct.pack("<HHI", apkcheck.XML_STRING_POOL, header_size, header_size + len(body)) + fields
    return header[:header_size].ljust(header_size, b"\x00") + body


def strings(*texts, utf8=False):
    """A string pool chunk holding `texts`."""
    return pool([stored(text, utf8) for text in texts], utf8)


def element(name, namespace=NO_NAMESPACE, extension=apkcheck.ELEMENT_EXTENSION):
    """A start-element chunk (no attributes) whose name is string `name` of the pool."""
    fields = struct.pack("<IIHHHHHH", namespace, name, 20, 20, 0, 0, 0, 0)[:extension]
    return struct.pack("<HHIII", apkcheck.XML_START_ELEMENT, 16, 16 + len(fields), 1, NO_NAMESPACE) + fields


def manifest_with(*names, utf8=False, namespace=NO_NAMESPACE, extra=()):
    """A compiled manifest whose elements are `names`, in order; `extra` strings join the pool unused."""
    texts = list(dict.fromkeys(list(names) + list(extra)))
    return axml(before=strings(*texts, utf8=utf8),
                after=b"".join(element(texts.index(name), namespace) for name in names))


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
    def check(self, entries, align_stored=True, manifests=None, allow_debuggable=False, **budgets):
        with tempfile.TemporaryDirectory() as workdir:
            path = os.path.join(workdir, "made-up.apk")
            with warnings.catch_warnings():
                warnings.simplefilter("ignore")  # zipfile warns about a duplicate name, which one trap needs
                write_apk(path, entries, align_stored, manifests)
            return apkcheck.check_apk(path, ["arm64-v8a", "armeabi-v7a"],
                                      budgets.get("per_abi", 25), budgets.get("total", 40), allow_debuggable)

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

    def test_trap_debuggable_fails(self):
        result = self.check([], manifests=[axml((NAME, apkcheck.DEBUGGABLE, VERSION_CODE))])
        self.assertTrue(any("uses android:debuggable" in item for item in result["problems"]), result)

    def test_debuggable_passes_with_the_option(self):
        result = self.check([], manifests=[axml((NAME, apkcheck.DEBUGGABLE))], allow_debuggable=True)
        self.assertEqual(result["problems"], [])

    def test_option_allows_nothing_but_debuggable(self):
        cases = {
            "large heap": axml((NAME, apkcheck.DEBUGGABLE, apkcheck.LARGE_HEAP)),
            "profileable": manifest_with("manifest", "application", "profileable"),
            "unknown attribute ID": axml((apkcheck.DEBUGGABLE, 0x0501000F)),
        }
        for label, manifest in cases.items():
            with self.subTest(label):
                self.assertNotEqual(self.check([], manifests=[manifest], allow_debuggable=True)["problems"], [])

    def test_debuggable_id_is_androids_own(self):
        # Independent of apkcheck: android.R.attr.debuggable is 16842767 (0x0101000f) in Android's API
        # reference, and `aapt2 dump xmltree` of a debug APK shows "android:debuggable(0x0101000f)=true".
        self.assertEqual(apkcheck.DEBUGGABLE, 16842767)

    def test_command_line_allow_debuggable_option(self):
        with tempfile.TemporaryDirectory() as workdir:
            path = os.path.join(workdir, "made-up.apk")
            write_apk(path, [], manifests=[axml((NAME, apkcheck.DEBUGGABLE))])
            with contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(apkcheck.main([path]), 1)
                self.assertEqual(apkcheck.main([path, "--allow-debuggable"]), 0)

    def test_manifest_with_elements_passes(self):
        for utf8 in (False, True):
            with self.subTest(utf8=utf8):
                manifest = manifest_with("manifest", "application", "activity", utf8=utf8)
                self.assertEqual(self.check([], manifests=[manifest])["problems"], [])

    def test_trap_profileable_element_fails(self):
        for utf8 in (False, True):
            for namespace in (NO_NAMESPACE, 0):
                with self.subTest(utf8=utf8, namespace=namespace):
                    # namespace 0: a made-up namespace (string 0); Android reads the element by its name alone.
                    manifest = manifest_with("manifest", "application", "profileable", utf8=utf8,
                                             namespace=namespace)
                    result = self.check([], manifests=[manifest], allow_debuggable=True)
                    self.assertTrue(any("has a <profileable> element" in item for item in result["problems"]),
                                    result)

    def test_profileable_as_text_only_passes(self):
        # The word in the string pool (for example an attribute's value) is not an element.
        manifest = manifest_with("manifest", "application", extra=("profileable",))
        self.assertEqual(self.check([], manifests=[manifest])["problems"], [])

    def test_element_names_read_long_strings(self):
        long_utf8 = "x" * 200  # its lengths need two bytes each
        long_utf16 = "y" * 40000  # its length needs two 16-bit units
        self.assertEqual(apkcheck.element_names(manifest_with("manifest", long_utf8, utf8=True)),
                         ["manifest", long_utf8])
        self.assertEqual(apkcheck.element_names(manifest_with("manifest", long_utf16)), ["manifest", long_utf16])
        self.assertEqual(apkcheck.element_names(manifest_with("manifest", "অভিযাত্রা", utf8=True)),
                         ["manifest", "অভিযাত্রা"])

    def test_trap_unreadable_element_names_fail(self):
        good = stored("profileable")
        cases = {
            "elements but no string pool": axml(after=element(0)),
            "two string pools": axml(before=strings("manifest") + strings("profileable"), after=element(0)),
            "name outside the pool": axml(before=strings("manifest"), after=element(1)),
            "element with no name": axml(before=strings("manifest"), after=element(NO_NAMESPACE)),
            "string starts outside the pool": axml(before=pool([good], offsets=[4096]), after=element(0)),
            "string runs past the pool": axml(before=pool([good[:-6]]), after=element(0)),
            "UTF-16 string without its end mark": axml(before=pool([good[:-2] + b"xx"]), after=element(0)),
            "UTF-8 string without its end mark": axml(before=pool([stored("profileable", True)[:-1] + b"x"], True),
                                                      after=element(0)),
            "UTF-8 string with the wrong length": axml(before=pool([b"\x0a\x0bprofileable\x00"], True),
                                                       after=element(0)),
            "UTF-8 string that is not valid UTF-8 (an overlong letter)": axml(
                before=pool([b"\x0b\x0c\xc1\xb0rofileable\x00"], True), after=element(0)),
            "UTF-16 string that is not valid UTF-16 (half a pair)": axml(
                before=pool([b"\x01\x00\x00\xd8\x00\x00"]), after=element(0)),
            "UTF-8 string with an end mark inside it (Android would read profileable)": axml(
                before=pool([stored("profileable\x00x", True)], True), after=element(0)),
            "UTF-16 string with an end mark inside it": axml(before=pool([stored("profileable\x00x")]),
                                                             after=element(0)),
            "string pool header too small": axml(before=pool([good], header_size=20), after=element(0)),
            "element too short": axml(before=strings("profileable"), after=element(0, extension=6)),
        }
        for label, manifest in cases.items():
            with self.subTest(label):
                result = self.check([], manifests=[manifest], allow_debuggable=True)
                self.assertTrue(any("AndroidManifest.xml: cannot read it" in item for item in result["problems"]),
                                result)

    def test_per_abi_share_excludes_the_other_abi(self):
        other = os.urandom(300 * 1024)
        result = self.check([("lib/armeabi-v7a/libbig.so", fake_elf(0x4000, bits=32) + other, False)],
                            per_abi=0.25, total=1)
        problems = result["problems"]
        self.assertTrue(any(item.startswith("armeabi-v7a share") for item in problems), result)
        self.assertFalse(any(item.startswith("arm64-v8a share") for item in problems), result)


if __name__ == "__main__":
    unittest.main()
