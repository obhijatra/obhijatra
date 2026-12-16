#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""APK checks: 16 KB page alignment of native libraries, allowed ABIs and the size budget.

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


def data_offset(handle, info):
    """Where an entry's data starts inside the zip file (read from its local header)."""
    handle.seek(info.header_offset)
    header = handle.read(30)
    if header[:4] != b"PK\x03\x04":
        raise ValueError(f"bad local header for {info.filename}")
    name_length, extra_length = struct.unpack("<HH", header[26:30])
    return info.header_offset + 30 + name_length + extra_length


def check_apk(path, abis, budget_per_abi_mb, budget_total_mb):
    problems = []
    notes = []
    libraries = 0
    abi_bytes = {}
    size = os.path.getsize(path)
    with zipfile.ZipFile(path) as archive, open(path, "rb") as raw:
        for info in archive.infolist():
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
    parser = argparse.ArgumentParser(description="16 KB alignment, ABI and size checks for APKs")
    parser.add_argument("apks", nargs="+")
    parser.add_argument("--abis", default="arm64-v8a,armeabi-v7a")
    parser.add_argument("--budget-per-abi-mb", type=float, default=25)
    parser.add_argument("--budget-total-mb", type=float, default=40)
    parser.add_argument("--no-size-budget", action="store_true",
                        help="check 16 KB alignment and processor types only (for test builds, which do not ship)")
    parser.add_argument("--summary", help="append a Markdown table here (for example $GITHUB_STEP_SUMMARY)")
    args = parser.parse_args(argv)
    abis = [item.strip() for item in args.abis.split(",") if item.strip()]
    per_abi = None if args.no_size_budget else args.budget_per_abi_mb
    total = None if args.no_size_budget else args.budget_total_mb
    results = [check_apk(path, abis, per_abi, total) for path in args.apks]
    budgets = ("no size budget (test build)" if args.no_size_budget else
               f"{args.budget_per_abi_mb:g} MB per processor type, {args.budget_total_mb:g} MB in total")
    lines = ["### APK checks (16 KB pages, processor types, size budget)", "",
             f"Budgets: {budgets}.", "",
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
