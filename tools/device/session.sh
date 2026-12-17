#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# One measuring session on the test phone, start to finish, with every result saved on the HDD.
#
# Plain English, in order:
#   1. read the phone's facts and check its heap limit has not changed (device-facts.sh);
#   2. install the given Obhijatra TEST build (install.sh);
#   3. record how Android has prepared (compiled) the app's code, which affects start-up time;
#   4. measure cold start, several runs and the median (cold-start.sh);
#   5. wait for the app to settle, then record its memory three times, 5 s apart (meminfo.sh);
#   6. save the filtered log of the session (logcat.sh);
#   7. remove the phone's serial number from every saved file, and check none is left.
# The test build stays installed afterwards; remove it with uninstall.sh.
#
# Usage: session.sh [--runs N] [--settle SECONDS] APK
# Results: /mnt/hdd/obhijatra-builds/sessions/<date-time>/ (printed at the end).
# Exit status: 0 = done, 1 = done but something needs a look (see the warnings), 2 = stopped.
set -euo pipefail
here="$(dirname "$0")"
# shellcheck source=tools/device/lib.sh
. "$here/lib.sh"

runs=10
settle=10
apk=""
while [ $# -gt 0 ]; do
    case "$1" in
        --runs)
            runs="${2:?--runs needs a number}"
            shift 2
            ;;
        --settle)
            settle="${2:?--settle needs a number of seconds}"
            shift 2
            ;;
        -h | --help)
            show_help
            exit 0
            ;;
        -*) die "unknown option '$1' (see --help)" ;;
        *)
            apk="$1"
            shift
            ;;
    esac
done
[ -n "$apk" ] || die "give the APK to install (see --help)"
[[ "$settle" =~ ^[0-9]+$ ]] || die "--settle must be a whole number of seconds"
need_one_device

dir="$OBH_BUILDS/sessions/$(date '+%Y-%m-%d_%H%M%S')"
ensure_off_ssd "$dir"
status=0
since="$(ashell "date '+%m-%d %H:%M:%S.000'")"

note "== 1. Phone facts"
"$here/device-facts.sh" --out "$dir/device-facts.md" >/dev/null
grep -q 'CHANGED' "$dir/device-facts.md" && status=1

note "== 2. Install"
"$here/install.sh" "$apk" | tee "$dir/install.txt"
[ ! -f "$(dirname "$apk")/SOURCE.txt" ] || cp "$(dirname "$apk")/SOURCE.txt" "$dir/apk-source.txt"
sha256sum "$apk" | awk '{ print "APK SHA-256: " $1 }' >>"$dir/install.txt"

note "== 3. How Android prepared the app's code"
ashell dumpsys package "$OBH_APP_ID" |
    grep -E '^ +(versionName|versionCode|flags|pkgFlags)=|Dexopt state|\[status=|path: ' |
    sed 's/^ *//' >"$dir/compile-state.txt" || true

note "== 4. Cold start ($runs runs)"
"$here/cold-start.sh" --runs "$runs" --out "$dir/cold-start.md" >/dev/null || status=1

note "== 5. Memory (after $settle s, then three readings 5 s apart)"
sleep "$settle"
for n in 1 2 3; do
    "$here/meminfo.sh" --out "$dir/meminfo-$n.txt" | tee -a "$dir/meminfo-summary.txt"
    [ "$n" -eq 3 ] || sleep 5
done

note "== 6. Filtered log"
"$here/logcat.sh" --since "$since" --out "$dir/logcat.txt"

note "== 7. Serial-number check"
scrub_serial "$dir"/*
leftover=0
while IFS= read -r serial; do
    if grep -rqF -- "$serial" "$dir"; then leftover=1; fi
done < <(device_serials)
[ "$leftover" -eq 0 ] || die "a serial number is still in $dir; do not share it"
echo "No serial number in the saved files."

echo
cat "$dir/device-facts.md"
echo
cat "$dir/cold-start.md"
echo
cat "$dir/meminfo-summary.txt"
echo
echo "Session saved in $dir"
exit "$status"
