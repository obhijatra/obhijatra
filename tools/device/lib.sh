# shellcheck shell=bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Shared helpers for the device harness (build plan section 4.1, "Device harness").
# Sourced by the other scripts in this folder; not run on its own.
#
# Plain English: finds adb, makes sure exactly one phone is connected, refuses to touch any app
# that is not one of Obhijatra's own TEST builds, keeps big files off the laptop's failing SSD,
# and removes the phone's serial number from anything saved.

set -euo pipefail

# Only these app IDs may be installed, measured or removed (CLAUDE.md, "Things Claude never does",
# rule 9). The real app ID (io.github.obhijatra.app) is deliberately NOT here.
readonly OBH_TEST_IDS=(
    io.github.obhijatra.app.debug
    io.github.obhijatra.app.benchmark
    io.github.obhijatra.app.testlab
)
OBH_APP_ID="${OBH_APP_ID:-io.github.obhijatra.app.debug}"
# Where APKs and readings go. Must be on the HDD, never the system SSD.
OBH_BUILDS="${OBH_BUILDS:-/mnt/hdd/obhijatra-builds}"
OBH_REPO="${OBH_REPO:-obhijatra/obhijatra}"

die() {
    echo "ERROR: $*" >&2
    exit 2
}
warn() { echo "WARNING: $*" >&2; }
note() { echo "$*" >&2; }

# ---- adb ----

find_adb() {
    local sdk
    if [ -n "${ADB:-}" ]; then
        printf '%s\n' "$ADB"
        return
    fi
    for sdk in "${ANDROID_HOME:-}" "${ANDROID_SDK_ROOT:-}" "$HOME/Android/Sdk"; do
        if [ -n "$sdk" ] && [ -x "$sdk/platform-tools/adb" ]; then
            printf '%s\n' "$sdk/platform-tools/adb"
            return
        fi
    done
    command -v adb || die "adb not found: install the Android SDK platform-tools or set ADB"
}
ADB_BIN="$(find_adb)"
readonly ADB_BIN

adb() { "$ADB_BIN" "$@"; }

# Runs a command on the phone and strips the carriage returns some phones add.
ashell() { "$ADB_BIN" shell "$@" | tr -d '\r'; }

# Exactly one phone, connected and allowed (USB debugging "Allow" tapped). Never prints its serial.
need_one_device() {
    local state count
    if [ -n "${ANDROID_SERIAL:-}" ]; then
        state="$(adb get-state 2>/dev/null)" || die "the phone chosen by ANDROID_SERIAL is not connected"
        [ "$state" = device ] || die "the chosen phone is '$state', not ready (allow USB debugging on it)"
        return
    fi
    if adb devices | awk 'NR > 1 && $2 == "unauthorized"' | grep . >/dev/null; then
        die "a phone is connected but USB debugging is not allowed yet: tap Allow on the phone"
    fi
    count="$(adb devices | awk 'NR > 1 && $2 == "device"' | wc -l)"
    case "$count" in
        1) ;;
        0) die "no phone connected: check the USB cable and that USB debugging is on" ;;
        *) die "$count phones connected: choose one by setting ANDROID_SERIAL" ;;
    esac
}

# ---- Obhijatra's test app IDs only ----

is_test_id() {
    local id="$1" t
    for t in "${OBH_TEST_IDS[@]}"; do
        [ "$id" = "$t" ] && return 0
    done
    return 1
}

require_test_id() {
    is_test_id "$1" || die "'$1' is not one of Obhijatra's test app IDs (${OBH_TEST_IDS[*]}); this harness never touches other apps"
}

is_installed() {
    ashell pm path "$1" 2>/dev/null | grep '^package:' >/dev/null
}

app_pid() {
    ashell pidof "$1" 2>/dev/null | awk '{ print $1 }'
}

# ---- Files: HDD only, no serial numbers ----

# Refuses a folder on the same disk as / (the failing SSD). Checks before creating anything, so an
# unmounted HDD is caught instead of silently writing to the SSD's empty /mnt/hdd.
ensure_off_ssd() {
    local dir="$1" probe="$1"
    while [ ! -e "$probe" ]; do
        probe="$(dirname "$probe")"
    done
    if [ "$(stat -c %d "$probe")" = "$(stat -c %d /)" ]; then
        die "$dir is on the system SSD (or the HDD is not mounted); use a folder on /mnt/hdd"
    fi
    mkdir -p "$dir"
}

# The phone's serial numbers, read only so they can be removed from saved files. Never printed.
device_serials() {
    {
        adb get-serialno 2>/dev/null || true
        ashell getprop ro.serialno 2>/dev/null || true
        ashell getprop ro.boot.serialno 2>/dev/null || true
    } | tr -d '\r' | awk 'length($0) >= 6 && $0 != "unknown"' | sort -u
}

# scrub_serial FILE... : replaces the phone's serial numbers with "[serial removed]".
scrub_serial() {
    local serial file
    while IFS= read -r serial; do
        for file in "$@"; do
            [ -f "$file" ] || continue
            if grep -qF -- "$serial" "$file"; then
                awk -v s="$serial" '{
                    while ((i = index($0, s)) > 0) {
                        $0 = substr($0, 1, i - 1) "[serial removed]" substr($0, i + length(s))
                    }
                    print
                }' "$file" >"$file.scrub" && mv "$file.scrub" "$file"
                note "Removed the phone's serial number from $file"
            fi
        done
    done < <(device_serials)
}

# median of whole numbers read from standard input, one per line.
median() {
    sort -n | awk '{ v[NR] = $1 } END {
        if (NR == 0) { print "n/a"; exit }
        if (NR % 2) print v[(NR + 1) / 2]; else printf "%.1f\n", (v[NR / 2] + v[NR / 2 + 1]) / 2
    }'
}

# Prints the comment block at the top of the calling script (its plain-English help).
show_help() {
    awk 'NR > 3 && /^#/ { sub(/^# ?/, ""); print; next } NR > 3 { exit }' "$0"
}
