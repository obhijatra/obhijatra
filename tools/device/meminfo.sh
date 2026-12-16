#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Records how much memory a running Obhijatra TEST build uses (Android's "dumpsys meminfo").
#
# Plain English: PSS ("proportional set size") is the app's fair share of the phone's memory,
# counting shared parts in proportion; it is the figure the memory pass marks use. "Java Heap"
# is the memory for the app's Java/Kotlin objects, which must stay under the heap limit read by
# device-facts.sh. The full Android output is saved; a short summary is printed.
#
# Usage: meminfo.sh [--out FILE] [APP_ID]     (default APP_ID: io.github.obhijatra.app.debug)
# The app must be running (open it first, for example with cold-start.sh).
# Exit status: 0 = recorded, 2 = not running or no phone.
set -euo pipefail
# shellcheck source=tools/device/lib.sh
. "$(dirname "$0")/lib.sh"

out=""
app_id="$OBH_APP_ID"
while [ $# -gt 0 ]; do
    case "$1" in
        --out)
            out="${2:?--out needs a file name}"
            shift 2
            ;;
        -h | --help)
            show_help
            exit 0
            ;;
        -*) die "unknown option '$1' (see --help)" ;;
        *)
            app_id="$1"
            shift
            ;;
    esac
done
require_test_id "$app_id"
need_one_device
pid="$(app_pid "$app_id")"
[ -n "$pid" ] || die "$app_id is not running; open it first"

raw="$(ashell dumpsys meminfo "$app_id")"
if [ -n "$out" ]; then
    printf '%s\n' "$raw" >"$out"
    scrub_serial "$out"
fi

# The "App Summary" block: PSS and RSS in kB for each kind of memory.
awk -v when="$(date '+%H:%M:%S')" '
    /App Summary/ { in_summary = 1; next }
    in_summary && /TOTAL PSS:/ {
        for (i = 1; i <= NF; i++) {
            if ($i == "PSS:" && $(i - 1) == "TOTAL") pss = $(i + 1)
            if ($i == "RSS:" && $(i - 1) == "TOTAL") rss = $(i + 1)
        }
        in_summary = 0
    }
    in_summary && /:/ {
        split($0, parts, ":"); name = parts[1]; gsub(/^ +| +$/, "", name)
        split(parts[2], v, " "); if (v[1] ~ /^[0-9]+$/) kb[name] = v[1]
    }
    END {
        printf "%s  TOTAL PSS %.1f MB | Java heap %.1f MB | native heap %.1f MB | code %.1f MB | graphics %.1f MB | TOTAL RSS %.1f MB\n",
            when, pss / 1024, kb["Java Heap"] / 1024, kb["Native Heap"] / 1024, kb["Code"] / 1024,
            kb["Graphics"] / 1024, rss / 1024
    }' <<<"$raw"
