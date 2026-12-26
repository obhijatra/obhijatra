#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Writes DsIcons.kt from the web app's icons, so that both apps show the same signs.

    python3 -I core/designsystem/tools/icons.py [path of web/src/ui/icons/icons.ts]

To use another icon, add its name to NAMES below; if the web app does not have it yet, add it there first.
"""

import re
import sys
from pathlib import Path

MODULE = Path(__file__).resolve().parents[1]
SOURCE = MODULE.parents[2] / "web" / "src" / "ui" / "icons" / "icons.ts"
TARGET = MODULE / "src/main/kotlin/io/github/obhijatra/app/core/designsystem/DsIcons.kt"

NAMES = """
Add ArrowBack ArrowDownward ArrowForward ArrowUpward AttachFile Backspace BarcodeScanner Block CalendarToday
Check CheckCircle ChevronLeft ChevronRight Close CloudDone CloudOff CloudUpload Contrast DarkMode Delete
Description DoneAll Download DragIndicator Draw Edit EditNote Error Event ExpandMore Flag FlashOn FormatSize
Group GroupAdd Help History HourglassEmpty Image Info Key KeyboardArrowUp Language LightMode Link ListAlt
LocationOn Lock Login Logout Mail Map MarkEmailUnread Mic MoreHoriz MoreVert MyLocation OpenInNew Outbox
Palette Pause Person PersonAdd PhotoCamera Pin PlayArrow QrCodeScanner Refresh Remove Replay Route Save
Schedule Search Send Settings Shield SignalCellularAlt Smartphone Sort StarRate Star Stylus Sync SystemUpdate
Table TextFields Toc Translate Undo Verified Videocam Visibility VisibilityOff Warning Wifi
""".split()

HEAD = """{owner_and_licence}
// {origin}
// Taken from web/src/ui/icons/icons.ts and written out as Kotlin by core/designsystem/tools/icons.py; do not edit.

package io.github.obhijatra.app.core.designsystem

/** Every sign that the app draws. The words beside it or its button's label say what it means. */
object DsIcons {{
"""


def main() -> int:
    text = (Path(sys.argv[1]) if len(sys.argv) > 1 else SOURCE).read_text(encoding="utf-8")
    origin = " ".join(re.findall(r"Material Symbols Rounded.*|(?<=^// )[0-9a-f]{40}\.", text, re.MULTILINE))
    owner_and_licence = "\n".join(re.findall(r"^// SPDX-.*", text, re.MULTILINE))
    found = {}
    for name, body in re.findall(r"^export const icon(\w+): IconShape = \{(.*?)\};$", text, re.MULTILINE | re.DOTALL):
        found[name] = dict(re.findall(r"\b(d|on): '([^']+)'", body)) | {"mirror": "mirror: true" in body}
    missing = [name for name in NAMES if name not in found]
    if missing or not origin or not owner_and_licence:
        print(f"icons.py: the web app has no {', '.join(missing) or 'note of origin'}", file=sys.stderr)
        return 1

    icons = []
    for name in sorted(NAMES):
        icon = found[name]
        parts = [f'"{icon["d"]}"']
        if "on" in icon:
            parts.append(f'chosen =\n            "{icon["on"]}"')
        if icon["mirror"]:
            parts.append("mirrored = true")
        icons.append(f"    val {name} = DsIcon(\n        " + ",\n        ".join(parts) + "\n    )\n")
    origin = origin.replace(", from google", ",\n// from google")
    TARGET.write_text(HEAD.format(owner_and_licence=owner_and_licence, origin=origin) + "".join(icons) + "}\n", encoding="utf-8")
    print(f"{len(icons)} icons, {TARGET.stat().st_size:,} bytes")
    return 0


if __name__ == "__main__":
    sys.exit(main())
