#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""APK checks: 16 KB page alignment of native libraries, allowed ABIs, the size budget, no large heap, and not
debuggable or profileable.

Plain English:
- 16 KB pages: newer Android phones use 16 KB memory pages. Every native library (.so file)
  in the APK must have its loadable parts aligned to 16 KB, and, when stored uncompressed, must
  start at a 16 KB boundary inside the APK, or the app will not load on those phones
  (build plan section 2.3; ADR-18 E-C8).
- ABIs: only arm64-v8a and armeabi-v7a (the two kinds of phone processor ADR-18 D4 supports)
  may carry native code.
- Size budget: at most 25 MB for each processor type (the APK minus the other type's native
  libraries) and at most 40 MB for the APK as a whole (build plan section 2.3). The budget is
  for builds that ship (release builds); `--no-size-budget` skips it for test builds, which are
  not shrunk and are much larger.
- No large heap: the APK's manifest must not use `android:largeHeap` at all, set to true or false
  (ADR-18 D20, IC-96: Obhijatra stays under the normal per-app Java heap, 256 MB on the A03s). The
  check reads the resource IDs the compiled manifest uses, which is how Android itself recognises the
  attribute, so it cannot be hidden behind another prefix or a resource reference. An attribute ID that
  belongs to neither Android (0x01) nor the app (0x7f) is refused too, because Android can remap such
  an ID to any attribute, largeHeap included. An APK must hold exactly one AndroidManifest.xml, no zip
  entry may carry a second name (a zip "Unicode path" field can rename an entry for Python but not for
  Android), and a manifest that cannot be read fails.
- Not debuggable (test plan SE-02): the manifest must not use `android:debuggable` at all, read by its
  resource ID as for largeHeap, unless `--allow-debuggable` is given. CI gives it only for the debug test
  APK. This is the second check behind the build's manifest rules (OBHIJATRA_MANIFEST_RULES), and it also
  sees what aapt2's `--debug-mode` writes into the APK after those rules have run.
- Not profileable (test plan SE-02): the manifest must hold no element named `profileable`, in any
  namespace, even with `--allow-debuggable`. Names are read from the manifest's own string pool, as
  Android reads them. Only a benchmark build may be profileable, and benchmark APKs are not checked here.
Exits with status 1 if any APK fails.
"""

import argparse
import os
import struct
import sys
import zipfile

PAGE_16K = 16384
PT_LOAD = 1
MB = 1024 * 1024
MANIFEST = "AndroidManifest.xml"
LARGE_HEAP = 0x0101035A  # android.R.attr.largeHeap
DEBUGGABLE = 0x0101000F  # android.R.attr.debuggable
PROFILEABLE = "profileable"  # the element that lets profiling tools attach to a non-debuggable app
KNOWN_PACKAGES = (0x01, 0x7F)  # resource IDs from Android itself, or from the app
XML_FILE = 0x0003  # compiled (binary) Android XML: RES_XML_TYPE
XML_RESOURCE_MAP = 0x0180  # the resource IDs of the attributes the file uses: RES_XML_RESOURCE_MAP_TYPE
XML_STRING_POOL = 0x0001  # every name and text in the file: RES_STRING_POOL_TYPE
XML_START_ELEMENT = 0x0102  # the start of one element: RES_XML_START_ELEMENT_TYPE
UTF8_POOL = 0x0100  # string pool flag: strings are UTF-8 (otherwise UTF-16): ResStringPool_header::UTF8_FLAG
STRING_POOL_HEADER = 28  # chunk header, then string and style counts, flags, strings and styles starts
ELEMENT_EXTENSION = 20  # namespace, name, then six 16-bit attribute fields: ResXMLTree_attrExt


def elf_load_alignments(data):
    """Return the p_align value of every PT_LOAD segment of an ELF file."""
    if len(data) < 52 or data[:4] != b"\x7fELF":
        raise ValueError("not an ELF file")
    elf_class, endian = data[4], data[5]
    order = "<" if endian == 1 else ">"
    if elf_class == 2:  # 64-bit
        phoff = struct.unpack_from(order + "Q", data, 0x20)[0]
        phentsize, phnum = struct.unpack_from(order + "HH", data, 0x36)
        fmt, align_index = order + "IIQQQQQQ", 7
    elif elf_class == 1:  # 32-bit
        phoff = struct.unpack_from(order + "I", data, 0x1C)[0]
        phentsize, phnum = struct.unpack_from(order + "HH", data, 0x2A)
        fmt, align_index = order + "IIIIIIII", 7
    else:
        raise ValueError("unknown ELF class")
    alignments = []
    for index in range(phnum):
        offset = phoff + index * phentsize
        if offset + struct.calcsize(fmt) > len(data):
            raise ValueError("program header outside the file")
        fields = struct.unpack_from(fmt, data, offset)
        if fields[0] == PT_LOAD:
            alignments.append(fields[align_index])
    return alignments


def chunks(data):
    """(byte offset, type, header size, total size) of every chunk of a compiled Android XML file.

    The file is a chain of chunks, each starting (type: u16, header size: u16, total size: u32). Every
    size is checked against the file, so a damaged or crafted manifest raises ValueError, never passes.
    """
    if len(data) < 8:
        raise ValueError("too short")
    file_type, header_size, file_size = struct.unpack_from("<HHI", data, 0)
    if file_type != XML_FILE or header_size < 8 or file_size < header_size or file_size > len(data):
        raise ValueError("not a compiled Android XML file")
    found = []
    offset = header_size
    while offset < file_size:
        if offset + 8 > file_size:
            raise ValueError(f"chunk header at byte {offset} runs past the end")
        chunk_type, chunk_header, chunk_size = struct.unpack_from("<HHI", data, offset)
        if chunk_header < 8 or chunk_size < chunk_header or offset + chunk_size > file_size:
            raise ValueError(f"bad chunk at byte {offset}")
        found.append((offset, chunk_type, chunk_header, chunk_size))
        offset += chunk_size
    return found


def resource_map(data):
    """(byte offset, resource IDs) of the one resource map in a compiled Android XML file."""
    maps = []
    for offset, chunk_type, chunk_header, chunk_size in chunks(data):
        if chunk_type == XML_RESOURCE_MAP:
            body = chunk_size - chunk_header
            if body % 4:
                raise ValueError("resource map size is not a multiple of 4")
            start = offset + chunk_header
            maps.append((start, list(struct.unpack_from(f"<{body // 4}I", data, start))))
    if len(maps) != 1:
        raise ValueError(f"{len(maps)} resource maps, expected 1")
    return maps[0]


def pool_length(data, position, end, unit):
    """A string-pool length field and the byte after it. In UTF-8 pools a unit is 1 byte, in UTF-16 pools
    2 bytes; a first unit with its top bit set holds the high bits of a long length, and the next unit
    the low bits (as Android's ResStringPool reads it)."""
    form, top = ("<B", 0x80) if unit == 1 else ("<H", 0x8000)
    if position + unit > end:
        raise ValueError("a string runs past the end of the string pool")
    value = struct.unpack_from(form, data, position)[0]
    position += unit
    if value & top:
        if position + unit > end:
            raise ValueError("a string runs past the end of the string pool")
        value = ((value & (top - 1)) << (8 * unit)) | struct.unpack_from(form, data, position)[0]
        position += unit
    return value, position


def pool_string(data, pool, index):
    """String `index` of a string pool chunk (`pool` is its entry from chunks()). Anything that does not
    read exactly, such as an index outside the pool, a length past its end, a missing end mark, a length
    that does not match the text, text that is not valid UTF-8 or UTF-16, or an end mark inside the text
    (Android reads a UTF-8 string only up to its first zero byte), raises ValueError."""
    offset, _, header, size = pool
    end = offset + size
    if header < STRING_POOL_HEADER:
        raise ValueError("string pool header too small")
    count, _, flags, strings_start, _ = struct.unpack_from("<5I", data, offset + 8)
    if index >= count or header + 4 * (index + 1) > size:
        raise ValueError(f"string {index} is not in the string pool")
    position = offset + strings_start + struct.unpack_from("<I", data, offset + header + 4 * index)[0]
    if position >= end:
        raise ValueError(f"string {index} starts outside the string pool")
    if flags & UTF8_POOL:
        characters, position = pool_length(data, position, end, 1)
        length, position = pool_length(data, position, end, 1)
        if position + length >= end or data[position + length] != 0:
            raise ValueError(f"string {index} runs past the end of the string pool or is not terminated")
        text = data[position:position + length].decode("utf-8")
        if len(text.encode("utf-16-le")) // 2 != characters:
            raise ValueError(f"string {index} does not have its stated length")
    else:
        characters, position = pool_length(data, position, end, 2)
        stop = position + 2 * characters
        if stop + 2 > end or data[stop:stop + 2] != b"\x00\x00":
            raise ValueError(f"string {index} runs past the end of the string pool or is not terminated")
        text = data[position:stop].decode("utf-16-le")
    if "\x00" in text:
        raise ValueError(f"string {index} has an end mark inside it")
    return text


def element_names(data):
    """The name of every element (start tag) of a compiled Android XML file, in order. Android reads an
    element's name from the file's one string pool and ignores its namespace for the manifest's own
    elements, so this does the same. A damaged or crafted file raises ValueError."""
    found = chunks(data)
    pools = [item for item in found if item[1] == XML_STRING_POOL]
    starts = [item for item in found if item[1] == XML_START_ELEMENT]
    if len(pools) > 1:
        raise ValueError(f"{len(pools)} string pools, expected 1")
    if starts and not pools:
        raise ValueError("elements but no string pool")
    names = []
    for offset, _, header, size in starts:
        if size - header < ELEMENT_EXTENSION:
            raise ValueError(f"element at byte {offset} is too short")
        names.append(pool_string(data, pools[0], struct.unpack_from("<I", data, offset + header + 4)[0]))
    return names


def manifest_problems(archive, allow_debuggable=False):
    """Problems with the APK's manifest: not exactly one, unreadable, using android:largeHeap, using
    android:debuggable (unless `allow_debuggable`), holding a <profileable> element, or using an attribute
    ID from an unknown package."""
    entries = [info for info in archive.infolist() if MANIFEST in (info.filename, info.orig_filename)]
    if len(entries) != 1:
        return [f"{len(entries)} {MANIFEST} entries, expected exactly 1"]
    try:
        manifest = archive.read(entries[0])
        _, ids = resource_map(manifest)
        names = element_names(manifest)
    except (ValueError, struct.error) as error:
        return [f"{MANIFEST}: cannot read it ({error})"]
    problems = [
        f"{MANIFEST} uses attribute ID 0x{value:08X}, from neither Android nor the app; Android could map it "
        "to any attribute, so it is refused"
        for value in ids
        if value >> 24 not in KNOWN_PACKAGES
    ]
    if LARGE_HEAP in ids:
        problems.append(
            f"{MANIFEST} uses android:largeHeap; Obhijatra never asks for the large heap (ADR-18 D20, IC-96)"
        )
    if DEBUGGABLE in ids and not allow_debuggable:
        problems.append(
            f"{MANIFEST} uses android:debuggable; only the debug test APK may be debuggable, and only it is "
            "checked with --allow-debuggable (SE-02)"
        )
    if PROFILEABLE in names:
        problems.append(
            f"{MANIFEST} has a <profileable> element; only a benchmark build may be profileable, and no APK "
            "checked here is one (SE-02)"
        )
    return problems


def data_offset(handle, info):
    """Where an entry's data starts inside the zip file (read from its local header)."""
    handle.seek(info.header_offset)
    header = handle.read(30)
    if header[:4] != b"PK\x03\x04":
        raise ValueError(f"bad local header for {info.filename}")
    name_length, extra_length = struct.unpack("<HH", header[26:30])
    return info.header_offset + 30 + name_length + extra_length


def check_apk(path, abis, budget_per_abi_mb, budget_total_mb, allow_debuggable=False):
    problems = []
    notes = []
    libraries = 0
    abi_bytes = {}
    size = os.path.getsize(path)
    with zipfile.ZipFile(path) as archive, open(path, "rb") as raw:
        problems += manifest_problems(archive, allow_debuggable)
        for info in archive.infolist():
            if info.filename != info.orig_filename:
                problems.append(
                    f"zip entry {info.orig_filename!r} also carries the name {info.filename!r}; "
                    "an APK entry must have one name"
                )
            parts = info.filename.split("/")
            if len(parts) < 3 or parts[0] != "lib":
                continue
            abi = parts[1]
            abi_bytes[abi] = abi_bytes.get(abi, 0) + info.compress_size
            if abi not in abis:
                problems.append(f"{info.filename}: processor type {abi} is not allowed (allowed: {', '.join(abis)})")
            if not info.filename.endswith(".so"):
                continue
            libraries += 1
            try:
                alignments = elf_load_alignments(archive.read(info))
            except (ValueError, struct.error) as error:
                problems.append(f"{info.filename}: cannot read it as a native library ({error})")
                continue
            small = [value for value in alignments if value < PAGE_16K]
            if not alignments:
                problems.append(f"{info.filename}: no loadable segments")
            elif small:
                problems.append(f"{info.filename}: loadable segments aligned to {min(small)} bytes, not 16 KB")
            if info.compress_type == zipfile.ZIP_STORED:
                offset = data_offset(raw, info)
                if offset % PAGE_16K:
                    problems.append(f"{info.filename}: stored at byte {offset}, not on a 16 KB boundary in the APK")
    if budget_total_mb is not None and size > budget_total_mb * MB:
        problems.append(f"whole APK is {size / MB:.2f} MB, over the {budget_total_mb} MB budget")
    for abi in abis:
        others = sum(value for key, value in abi_bytes.items() if key != abi)
        estimate = size - others
        notes.append(f"{abi}: {estimate / MB:.2f} MB")
        if budget_per_abi_mb is not None and estimate > budget_per_abi_mb * MB:
            problems.append(f"{abi} share is {estimate / MB:.2f} MB, over the {budget_per_abi_mb} MB budget")
    return {
        "apk": os.path.basename(path),
        "size_mb": round(size / MB, 2),
        "native_libraries": libraries,
        "per_abi": notes,
        "problems": problems,
    }


def main(argv=None):
    parser = argparse.ArgumentParser(
        description="16 KB alignment, ABI, size, no-large-heap, not-debuggable and not-profileable checks for APKs")
    parser.add_argument("apks", nargs="+")
    parser.add_argument("--abis", default="arm64-v8a,armeabi-v7a")
    parser.add_argument("--budget-per-abi-mb", type=float, default=25)
    parser.add_argument("--budget-total-mb", type=float, default=40)
    parser.add_argument("--no-size-budget", action="store_true",
                        help="skip the size budget (for test builds, which do not ship); every other check still runs")
    parser.add_argument("--allow-debuggable", action="store_true",
                        help="allow android:debuggable (for the debug test APK only); every other check still runs, "
                             "and a <profileable> element is still refused")
    parser.add_argument("--summary", help="append a Markdown table here (for example $GITHUB_STEP_SUMMARY)")
    args = parser.parse_args(argv)
    abis = [item.strip() for item in args.abis.split(",") if item.strip()]
    per_abi = None if args.no_size_budget else args.budget_per_abi_mb
    total = None if args.no_size_budget else args.budget_total_mb
    results = [check_apk(path, abis, per_abi, total, args.allow_debuggable) for path in args.apks]
    budgets = ("no size budget (test build)" if args.no_size_budget else
               f"{args.budget_per_abi_mb:g} MB per processor type, {args.budget_total_mb:g} MB in total")
    debuggable = "allowed (debug test build)" if args.allow_debuggable else "refused"
    lines = ["### APK checks (16 KB pages, processor types, size budget, no large heap, debuggable, profileable)",
             "", f"Budgets: {budgets}. Debuggable: {debuggable}. Profileable: refused.", "",
             "| APK | Size | Native libraries | Per processor type | Result |", "|---|---|---|---|---|"]
    for item in results:
        verdict = "passed" if not item["problems"] else "**failed**: " + "; ".join(item["problems"])
        lines.append(f"| `{item['apk']}` | {item['size_mb']} MB | {item['native_libraries']} | "
                     f"{', '.join(item['per_abi'])} | {verdict} |")
    text = "\n".join(lines) + "\n"
    print(text)
    if args.summary:
        with open(args.summary, "a", encoding="utf-8") as handle:
            handle.write(text)
    return 1 if any(item["problems"] for item in results) else 0


if __name__ == "__main__":
    sys.exit(main())
