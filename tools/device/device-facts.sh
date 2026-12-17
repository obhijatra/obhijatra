#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Reads the phone's facts that matter for testing, as a Markdown table, WITHOUT its serial number.
#
# Plain English: model, Android version, security patch, chip and processor types, memory, the
# Java heap limits (the most memory one app may use for its Java objects), screen size and
# density, and the battery's charge and temperature (heat slows phones down). Everything is read
# only: nothing on the phone is opened or changed. The serial number, phone numbers, IMEI, account
# names and the phone's own name are never read into the record.
#
# The heap limit is compared with the value expected from the reading of 16 December 2026
# (256m). A change is flagged loudly, because the memory pass marks depend on it.
#
# Usage: device-facts.sh [--expect-heap 256m] [--out FILE]
# Exit status: 0 = read (a changed heap limit is flagged in the output, not by the exit status),
#              2 = no phone.
set -euo pipefail
# shellcheck source=tools/device/lib.sh
. "$(dirname "$0")/lib.sh"

expect_heap="256m"
out=""
while [ $# -gt 0 ]; do
    case "$1" in
        --expect-heap)
            expect_heap="${2:?--expect-heap needs a value such as 256m}"
            shift 2
            ;;
        --out)
            out="${2:?--out needs a file name}"
            shift 2
            ;;
        -h | --help)
            show_help
            exit 0
            ;;
        *) die "unknown option '$1' (see --help)" ;;
    esac
done
need_one_device

prop() { ashell getprop "$1"; }

mem_total_kb="$(ashell cat /proc/meminfo | awk '/^MemTotal:/ { print $2 }')"
mem_avail_kb="$(ashell cat /proc/meminfo | awk '/^MemAvailable:/ { print $2 }')"
wm_size="$(ashell wm size)"
wm_density="$(ashell wm density)"
phys_size="$(awk -F': ' '/Physical size/ { print $2 }' <<<"$wm_size")"
over_size="$(awk -F': ' '/Override size/ { print $2 }' <<<"$wm_size")"
phys_dpi="$(awk -F': ' '/Physical density/ { print $2 }' <<<"$wm_density")"
over_dpi="$(awk -F': ' '/Override density/ { print $2 }' <<<"$wm_density")"
size="${over_size:-$phys_size}"
dpi="${over_dpi:-$phys_dpi}"
dp="$(awk -v s="$size" -v d="$dpi" 'BEGIN {
    split(s, wh, "x"); if (d > 0) printf "%d × %d dp", wh[1] * 160 / d, wh[2] * 160 / d; else print "n/a" }')"
page_size="$(ashell getconf PAGESIZE 2>/dev/null || echo unknown)"
battery="$(ashell dumpsys battery)"
battery_level="$(awk -F': ' '/^ *level:/ { print $2; exit }' <<<"$battery")"
battery_temp="$(awk -F': ' '/^ *temperature:/ { printf "%.1f", $2 / 10; exit }' <<<"$battery")"
heap_growth="$(prop dalvik.vm.heapgrowthlimit)"

if [ "$heap_growth" = "$expect_heap" ]; then
    heap_check="same as expected ($expect_heap)"
else
    heap_check="**CHANGED: expected $expect_heap, read ${heap_growth:-nothing}**"
    warn "the phone's heap limit (dalvik.vm.heapgrowthlimit) is '${heap_growth:-nothing}', expected '$expect_heap'"
fi

mb() { awk -v k="$1" 'BEGIN { if (k > 0) printf "%.0f MB (%s kB)", k / 1024, k; else print "unknown" }'; }

report="$(
    cat <<EOF
| Fact | Value | Read from |
|---|---|---|
| Read at | $(date '+%d %B %Y, %H:%M %Z') (phone clock $(ashell "date '+%H:%M %Z'")) | laptop and phone clocks |
| Model | $(prop ro.product.manufacturer) $(prop ro.product.model) (\`$(prop ro.product.name)\`, device \`$(prop ro.product.device)\`) | \`ro.product.*\` |
| Android | $(prop ro.build.version.release) (API $(prop ro.build.version.sdk)); launched on API $(prop ro.product.first_api_level) | \`ro.build.version.*\`, \`ro.product.first_api_level\` |
| Build | $(prop ro.build.display.id) | \`ro.build.display.id\` |
| Security patch | $(prop ro.build.version.security_patch) | \`ro.build.version.security_patch\` |
| Chip | $(prop ro.soc.manufacturer) $(prop ro.soc.model) (platform \`$(prop ro.board.platform)\`) | \`ro.soc.*\`, \`ro.board.platform\` |
| Processor types (ABIs) | $(prop ro.product.cpu.abilist) (zygote \`$(prop ro.zygote)\`) | \`ro.product.cpu.abilist\`, \`ro.zygote\` |
| Memory page size | $page_size bytes | \`getconf PAGESIZE\` |
| RAM in total | $(mb "$mem_total_kb") | \`/proc/meminfo\` MemTotal |
| RAM available now | $(mb "$mem_avail_kb") | \`/proc/meminfo\` MemAvailable |
| Java heap limit per app | \`dalvik.vm.heapgrowthlimit\` = $heap_growth; check: $heap_check | \`getprop\` |
| Java heap limit with largeHeap | \`dalvik.vm.heapsize\` = $(prop dalvik.vm.heapsize) (Obhijatra never sets largeHeap) | \`getprop\` |
| Java heap at start | \`dalvik.vm.heapstartsize\` = $(prop dalvik.vm.heapstartsize) | \`getprop\` |
| Low-RAM phone flag | \`ro.config.low_ram\` = $(prop ro.config.low_ram || true) (empty means not set) | \`getprop\` |
| Screen | ${size:-unknown} pixels at ${dpi:-unknown} dpi = $dp$([ -n "$over_size$over_dpi" ] && echo " (a size or density override is set)") | \`wm size\`, \`wm density\` |
| Battery | ${battery_level:-unknown}%, ${battery_temp:-unknown} °C | \`dumpsys battery\` |
EOF
)"

if [ -n "$out" ]; then
    printf '%s\n' "$report" >"$out"
    scrub_serial "$out"
    cat "$out"
else
    tmp="$(mktemp)"
    trap 'rm -f "$tmp"' EXIT
    printf '%s\n' "$report" >"$tmp"
    scrub_serial "$tmp"
    cat "$tmp"
fi
