#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Tries the test app on the emulator that android/tools/emulator.sh has started: how long it takes to start, whether
# it stays alive and how much memory it uses; then the first complete path of a person, against the real server.
# The test apps are built before, with -Pobhijatra.emulator=true. Everything worth keeping goes to
# android/build/first-path. A server that cannot speak to phones yet is said so, and only the start is tried.
# Usage: ANDROID_HOME=... OBHIJATRA_BIN=<the server program> android/tools/first_path.sh
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
out="$root/android/build/first-path"
adb="$ANDROID_HOME/platform-tools/adb"
app=io.github.obhijatra.app.debug
server_program=${OBHIJATRA_BIN:?"names the server program"}
rm -rf "$out"
mkdir -p "$out"

# ---- The app alone ----

"$adb" install -r "$root/android/app/build/outputs/apk/debug/app-debug.apk"
"$adb" logcat -c
# The first start also makes the keys and the database; the others are what a person waits for every day.
for start in first second third; do
  "$adb" shell am start -S -W -n "$app/io.github.obhijatra.app.MainActivity" > "$out/start-$start.txt"
  echo "Start from cold, $start: $(sed -n 's/^TotalTime: *//p' "$out/start-$start.txt") ms"
  sleep 5
done
# From outside: on Android 17 the emulator's own screencap stops at its simple graphics.
"$adb" emu screenrecord screenshot "$out/start.png"
"$adb" logcat -d > "$out/logcat.txt"
if [ -z "$("$adb" shell pidof "$app")" ]; then
  grep -A 40 'FATAL EXCEPTION' "$out/logcat.txt" || tail -50 "$out/logcat.txt"
  echo "::error::the app did not stay alive"
  exit 1
fi
# Test builds write down where the main thread waited for the disk or the network. FirstPathTest counts that as a
# fault from the first screen on; what happens while the app starts can only be read here.
"$adb" logcat -d -v raw -s StrictMode > "$out/main-thread.txt"
echo "The main thread waited $(grep -c 'StrictMode policy violation' "$out/main-thread.txt" || true) times" \
  "for the disk or the network in three starts (main-thread.txt)"
"$adb" shell dumpsys meminfo "$app" > "$out/memory.txt"
grep -m1 'TOTAL PSS' "$out/memory.txt" || true

# ---- The tests ----

# Runs one class of tests in an app that nobody has used yet, and keeps its report.
run_test() {
  local class=$1 result=0
  shift
  "$adb" uninstall "$app" > /dev/null 2>&1 || true
  (cd "$root/android" && ./gradlew :app:connectedDebugAndroidTest -Pobhijatra.emulator=true \
    "-Pandroid.testInstrumentationRunnerArguments.class=io.github.obhijatra.app.$class" "$@") || result=$?
  if [ -d "$root/android/app/build/reports/androidTests/connected" ]; then
    cp -R "$root/android/app/build/reports/androidTests/connected" "$out/report-$class"
  fi
  return "$result"
}

# Android 17 lets an app reach the network that the phone is in only with a permission. The computer around the
# emulator is in it, and there adb itself listens. Not through Gradle: only what adb installs is certain to have no
# permission yet. A test that could not judge ends with -4 and the reason, which nobody may overlook.
closed_network() {
  local report="$out/closed-network.txt" apks="$root/android/app/build/outputs/apk"
  if [ "$("$adb" shell getprop ro.build.version.sdk)" -lt 37 ]; then return 0; fi
  "$adb" uninstall "$app" > /dev/null 2>&1 || true
  "$adb" install "$apks/debug/app-debug.apk"
  "$adb" install -r -t "$apks/androidTest/debug/app-debug-androidTest.apk"
  "$adb" shell am instrument -w -r -e class io.github.obhijatra.app.ClosedNetworkTest -e near 10.0.2.2:5037 \
    "$app.test/androidx.test.runner.AndroidJUnitRunner" > "$report"
  if grep -q '^INSTRUMENTATION_STATUS_CODE: 0' "$report"; then
    echo "A server in the same network is reached only with the permission, and the app knows why."
  elif grep -q '^INSTRUMENTATION_STATUS_CODE: -4' "$report"; then
    echo "::warning::the closed network could not be tried: $(sed -n 's/^INSTRUMENTATION_STATUS: stack=//p' "$report")"
  else
    cat "$report"
    echo "::error::ClosedNetworkTest failed"
    return 1
  fi
}

"$adb" logcat -c
run_test StartTest
"$adb" logcat -d -v raw -s StartTest:I | grep 'first screen' || true

closed=0
closed_network || closed=$?

# The server writes its address into its links, so its port must be known before it starts. The phone reaches it
# under the same name: only there a connection without encryption is allowed, on both sides.
port=18080
address="http://localhost:$port"
mkdir "$out/server"
"$server_program" serve --listen "127.0.0.1:$port" --url "$address" \
  --data "$out/server/data" --keys "$out/server/keys.json" > "$out/server.log" 2>&1 &
server=$!
stop_server() {
  "$adb" reverse --remove "tcp:$port" > /dev/null 2>&1 || true
  kill "$server" 2> /dev/null || true
  wait "$server" 2> /dev/null || true
  # Its database and keys are of no use to anybody afterwards; what it said stays in server.log.
  rm -rf "$out/server"
}
trap stop_server EXIT

answer=000
for _ in $(seq 120); do
  answer=$(curl --silent --noproxy '*' --output /dev/null --write-out '%{http_code}' "$address/osp/v1/hello") || true
  if [ "$answer" != 000 ] || ! kill -0 "$server" 2> /dev/null; then break; fi
  sleep 0.5
done
case "$answer" in
  200) ;;
  404)
    echo "This server cannot speak to phones yet (/osp/v1/hello is not there): only the start of the app was tried."
    exit "$closed"
    ;;
  *)
    cat "$out/server.log"
    echo "::error::the server did not start (its answer: $answer)"
    exit 1
    ;;
esac

code=$(grep -o 'code=[A-Z0-9]\{5\}-[A-Z0-9]\{5\}' "$out/server.log" | head -1 | cut -d= -f2)
"$adb" reverse "tcp:$port" "tcp:$port"
"$adb" logcat -c
result=0
run_test FirstPathTest \
  "-Pandroid.testInstrumentationRunnerArguments.server=$address" \
  "-Pandroid.testInstrumentationRunnerArguments.code=$code" || result=$?
"$adb" logcat -d > "$out/logcat-first-path.txt"
exit $((result | closed))
