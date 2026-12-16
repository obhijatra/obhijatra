#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Measures the cold start of an Obhijatra TEST build: several runs, then the median.
#
# Plain English: a "cold start" is opening the app when it is not running at all, the slowest
# kind of start. Each run first stops the test app (only the test app), then opens it with
# Android's own timer ("am start -W") and reads TotalTime: milliseconds from the tap until the
# first screen is drawn. The median (the middle value) is reported, because one slow run should
# not decide the result. The phone's screen is woken first (screen lock is off on the test phone);
# no other app, setting or account is opened. The app is left open after the last run, so its
# memory can be read next.
#
# Usage: cold-start.sh [--runs N] [--pause SECONDS] [--out FILE] [APP_ID]
#   --runs    number of runs (default 10)      --pause  wait between runs (default 5 s)
#   --out     also save the results table (Markdown) to FILE
# Exit status: 0 = measured, 1 = a run was not a cold start or failed, 2 = could not run.
set -euo pipefail
# shellcheck source=tools/device/lib.sh
. "$(dirname "$0")/lib.sh"

runs=10
pause=5
out=""
app_id="$OBH_APP_ID"
while [ $# -gt 0 ]; do
    case "$1" in
        --runs)
            runs="${2:?--runs needs a number}"
            shift 2
            ;;
        --pause)
            pause="${2:?--pause needs a number of seconds}"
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
        -*) die "unknown option '$1' (see --help)" ;;
        *)
            app_id="$1"
            shift
            ;;
    esac
done
[[ "$runs" =~ ^[1-9][0-9]*$ ]] || die "--runs must be a whole number of 1 or more"
[[ "$pause" =~ ^[0-9]+$ ]] || die "--pause must be a whole number of seconds"
require_test_id "$app_id"
need_one_device
is_installed "$app_id" || die "$app_id is not installed"

# The app's start screen, as Android's launcher would open it.
component="$(ashell cmd package resolve-activity --brief \
    -a android.intent.action.MAIN -c android.intent.category.LAUNCHER "$app_id" | tail -n 1)"
[[ "$component" == "$app_id/"* ]] || die "could not find the start screen of $app_id"

ashell input keyevent KEYCODE_WAKEUP
sleep 1
ashell dumpsys power | grep 'mWakefulness=Awake' >/dev/null || warn "the screen may still be off; timings could be wrong"

table="| Run | Launch state | TotalTime (ms) | WaitTime (ms) |"$'\n'"|---|---|---|---|"
totals=()
problems=0
for ((i = 1; i <= runs; i++)); do
    # -S stops the test app first, so every run is a cold start; -W waits and reports the timer.
    result="$(ashell am start -W -S -n "$component")"
    state="$(awk -F': ' '/^LaunchState:/ { print $2 }' <<<"$result")"
    total="$(awk -F': ' '/^TotalTime:/ { print $2 }' <<<"$result")"
    wait_ms="$(awk -F': ' '/^WaitTime:/ { print $2 }' <<<"$result")"
    status="$(awk -F': ' '/^Status:/ { print $2 }' <<<"$result")"
    if [ "$status" != ok ] || ! [[ "$total" =~ ^[0-9]+$ ]]; then
        warn "run $i failed: $(tr '\n' ' ' <<<"$result")"
        problems=$((problems + 1))
        table+=$'\n'"| $i | failed | - | - |"
    else
        [ "$state" = COLD ] || {
            warn "run $i was '$state', not a cold start"
            problems=$((problems + 1))
        }
        totals+=("$total")
        table+=$'\n'"| $i | ${state:-unknown} | $total | ${wait_ms:-} |"
    fi
    note "Run $i of $runs: ${state:-?} start, TotalTime ${total:-?} ms"
    [ "$i" -eq "$runs" ] || sleep "$pause"
done

[ "${#totals[@]}" -gt 0 ] || {
    printf '%s\n' "$table"
    die "no run succeeded"
}
med="$(printf '%s\n' "${totals[@]}" | median)"
min="$(printf '%s\n' "${totals[@]}" | sort -n | head -n 1)"
max="$(printf '%s\n' "${totals[@]}" | sort -n | tail -n 1)"
summary="Cold start of $app_id ($component): median TotalTime $med ms over ${#totals[@]} good runs (fastest $min ms, slowest $max ms); pause between runs $pause s."
report="$table"$'\n\n'"$summary"
[ -z "$out" ] || printf '%s\n' "$report" >"$out"
printf '%s\n' "$report"
[ "$problems" -eq 0 ] || exit 1
