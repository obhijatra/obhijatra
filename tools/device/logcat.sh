#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Saves a FILTERED copy of the phone's log ("logcat") for an Obhijatra TEST build.
#
# Plain English: the phone keeps one shared log for every app. This keeps only (1) the lines
# written by the Obhijatra test app itself and (2) the system's lines that name it (start,
# stop, crash). The filtering happens ON THE PHONE, so other apps' log lines never reach the
# laptop. Nothing is cleared or changed on the phone.
#
# Usage: logcat.sh --out FILE [--since 'MM-DD HH:MM:SS.mmm'] [APP_ID]
#   --since   only lines from this phone time onwards (phone clock); default: everything kept
# Exit status: 0 = saved, 2 = not installed or no phone.
set -euo pipefail
# shellcheck source=tools/device/lib.sh
. "$(dirname "$0")/lib.sh"

out=""
since=""
app_id="$OBH_APP_ID"
while [ $# -gt 0 ]; do
    case "$1" in
        --out)
            out="${2:?--out needs a file name}"
            shift 2
            ;;
        --since)
            since="${2:?--since needs a phone time such as 12-16 20:40:00.000}"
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
[ -n "$out" ] || die "--out FILE is required"
require_test_id "$app_id"
[[ -z "$since" || "$since" =~ ^[0-9]{2}-[0-9]{2}\ [0-9]{2}:[0-9]{2}:[0-9]{2}\.[0-9]{3}$ ]] ||
    die "--since must look like '12-16 20:40:00.000'"
need_one_device
is_installed "$app_id" || die "$app_id is not installed"

# The app's user ID on the phone; every process of the app runs under it.
uid="$(ashell pm list packages -U "$app_id" | awk -v id="$app_id" '
    { split($1, p, ":"); if (p[2] == id) { sub(/^uid:/, "", $2); print $2 } }' | cut -d, -f1)"
[[ "$uid" =~ ^[0-9]+$ ]] || die "could not read the user ID of $app_id"

since_arg=()
[ -z "$since" ] || since_arg=(-T "'$since'")
# $app_id and $since are checked above (fixed app IDs; digits and separators only), so they are
# safe inside the phone's shell command.
{
    ashell logcat -d -v threadtime "${since_arg[@]}" --uid="$uid" || true
    ashell "logcat -d -v threadtime ${since_arg[*]} | grep -F '$app_id'" || true
} | grep -v '^--------- beginning of' | sort -s -k1,2 | awk '!seen[$0]++' >"$out"
scrub_serial "$out"
echo "Saved $(wc -l <"$out") log lines for $app_id (user ID $uid) to $out"
