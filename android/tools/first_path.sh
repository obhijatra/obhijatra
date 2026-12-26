#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Installs the test app on the emulator that android/tools/emulator.sh has started, starts it from cold and
# checks that it stays alive. Prints how long the start took and how much memory the app uses.
# Usage: ANDROID_HOME=... android/tools/first_path.sh
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
out="$root/android/build/first-path"
adb="$ANDROID_HOME/platform-tools/adb"
app=io.github.obhijatra.app.debug
mkdir -p "$out"

"$adb" install -r "$root/android/app/build/outputs/apk/debug/app-debug.apk"
"$adb" logcat -c
"$adb" shell am force-stop "$app"
"$adb" shell am start -W -n "$app/io.github.obhijatra.app.MainActivity" > "$out/start.txt"
cat "$out/start.txt"
sleep 5
# From outside: on Android 17 the emulator's own screencap stops at its simple graphics.
"$adb" emu screenrecord screenshot "$out/start.png"
"$adb" logcat -d > "$out/logcat.txt"
if [ -z "$("$adb" shell pidof "$app")" ]; then
  grep -A 40 'FATAL EXCEPTION' "$out/logcat.txt" || tail -50 "$out/logcat.txt"
  echo "::error::the app did not stay alive"
  exit 1
fi
"$adb" shell dumpsys meminfo "$app" > "$out/memory.txt"
grep -m1 'TOTAL PSS' "$out/memory.txt" || true
