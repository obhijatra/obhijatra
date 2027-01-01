#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Seeded traps for the build's gates (android/build-logic): each breaks a rule on purpose and has to be stopped by name.
# Run by CI's android job from the repository root, before the real build. Each run adds a made-up build type,
# `gatetrap`, to the app with -Pobhijatra.trap.variant=<mode> (see android/app/build.gradle.kts):
# - an unknown mode is refused by name;
# - plain: every gate passes, and each report lists gatetrap's classpaths (the gates find build types by name). The
#   scan for forbidden calls and the manifest rules pass for debug, release, shrunk and gatetrap, and each scan has
#   read the app's own MainActivity. Whatever packs or installs the app waits for the checks of its build type, and for
#   those of the modules' code that goes into it;
# - boundary: JavaRosa's runtime form on gatetrap's compile classpath gives OBHIJATRA_ENGINE_BOUNDARY;
# - pin: a resolution rule changes the JavaRosa version that would ship, giving OBHIJATRA_JAVAROSA_PIN, while a
#   runtime-only dependency on the engine passes the boundary and Bouncy Castle gates (no false alarm);
# - swap: a resolution rule swaps JavaRosa for another library, giving OBHIJATRA_JAVAROSA_PIN;
# - bouncyCastle: bcprov-jdk15to18 is moved to bcprov-jdk18on at the same version, on gatetrap's runtime
#   classpath and in coreLibraryDesugaring, and the gate passes;
# - desugar: a library in coreLibraryDesugaring reaches the licence gate's input, and the licence gate
#   refuses it (JUnit is EPL-1.0: DENY);
# - forbiddenApi: an HttpURLConnection in gatetrap only and a socket in a feature module give OBHIJATRA_FORBIDDEN_API,
#   which names them and nothing else; the app's debug build, which has neither, passes;
# - manifest: a manifest that breaks each rule once gives OBHIJATRA_MANIFEST_RULES with exactly these problems: a part
#   that other apps can open, permissions, a feature and a question about another app that no list has, a listed
#   permission that is gone, backup and unencrypted lines switched on, and more (src/manifestTrap/AndroidManifest.xml);
# - debuggable: a build type that is debuggable but not debug gives OBHIJATRA_MANIFEST_RULES;
# - outside: code from outside its folder in a module that has a grant, plain or Android, a second file with the name of
#   one that has a grant, and test fixtures in the app give OBHIJATRA_GATE_COVERAGE;
# - included-build: a made-up build added with --include-build, which stands in for a library the app ships,
#   has no gates, giving OBHIJATRA_GATE_COVERAGE.
# A trap that must fail passes only if Gradle fails, its log names the expected error, and a line matches the
# expected pattern. A download or resolution failure fails the step instead. Runs are online on purpose: with
# --offline, dependency verification cannot re-check a library's signature (run 50279282856).
# Usage: PYTHON=<a Python with PyYAML> tools/ci/gate_traps.sh
set -uo pipefail

python="${PYTHON:?set PYTHON to a Python with PyYAML, for the licence gate}"
root=$(pwd)
out="$root/android/build/reports/obhijatra-traps"
reports="$root/android/app/build/reports/obhijatra"
package=io.github.obhijatra.app
not_the_gate='Could not resolve|Could not GET|Could not HEAD|No cached version|UnknownHostException|timed out'
not_the_gate+='|Connection refused|Dependency verification failed|OBHIJATRA_CANNOT_RESOLVE|OBHIJATRA_GATE_COVERAGE'
rm -rf "$out"
mkdir -p "$out"

fail() {
  echo "::error::$1"
  exit 1
}

# No report of an earlier run, of any module, may stand in for one of the real build.
forget_reports() {
  find "$root/android" -type d -path '*/build/reports/obhijatra' -prune -exec rm -rf {} +
}
forget_reports

# gradle <log name> <mode> <tasks...>: Gradle in android/ with the trap mode; returns Gradle's status.
gradle() {
  local name=$1 mode=$2
  shift 2
  (cd "$root/android" && ./gradlew "-Pobhijatra.trap.variant=$mode" "$@") > "$out/$name.log" 2>&1
}

must_pass() { # <log name> <mode> <tasks...>
  local name=$1
  if ! gradle "$@"; then
    cat "$out/$name.log"
    fail "gate trap '$name' must pass, but Gradle failed"
  fi
}

must_fail() { # <log name> <named error> <line pattern> <mode> <tasks...>
  local name=$1 code=$2 pattern=$3
  shift 3
  if gradle "$name" "$@"; then
    cat "$out/$name.log"
    fail "gate trap '$name' must fail with $code, but Gradle passed"
  fi
  # Any line naming another cause fails the trap. Only the coverage trap may show its own code's lines.
  local others
  if [ "$code" = OBHIJATRA_GATE_COVERAGE ]; then
    others=$(grep -E "$not_the_gate" "$out/$name.log" | grep -v "$code" || true)
  else
    others=$(grep -E "$not_the_gate" "$out/$name.log" || true)
  fi
  if [ -n "$others" ]; then
    cat "$out/$name.log"
    fail "gate trap '$name' failed for another reason (download, resolution or coverage), not $code"
  fi
  if ! grep -q "$code" "$out/$name.log" || ! grep -Eq "$pattern" "$out/$name.log"; then
    cat "$out/$name.log"
    fail "gate trap '$name' failed without $code on a line matching: $pattern"
  fi
  echo "Trap caught: $name failed with $code: $(grep -Em1 "$pattern" "$out/$name.log" | sed 's/^[ >-]*//')"
}

# items <report> <heading>: the "  - " lines under the report's heading that starts with <heading>, up to the next
# heading (a line that does not start with a space); nothing if the report is missing.
items() {
  awk -v heading="$2" 'index($0, heading) == 1 { inside = 1; next } /^[^ ]/ { inside = 0 } inside && /^  - /' \
    "$1" 2>/dev/null
}

# expect_items <report> <heading> <trap name> <expected line>...: the report lists exactly these items under the
# heading, each found by fixed text; it fails if the report is missing, an item is missing, or there are others.
expect_items() {
  local report=$1 heading=$2 name=$3 found expected
  shift 3
  found=$(items "$report" "$heading")
  if [ -z "$found" ]; then
    cat "$report" 2>/dev/null
    fail "the $name trap's report $report is missing or lists nothing under '$heading'"
  fi
  for expected in "$@"; do
    if ! grep -Fq -- "$expected" <<< "$found"; then
      cat "$report"
      fail "the $name trap did not report: $expected"
    fi
  done
  if [ "$(grep -c . <<< "$found")" -ne "$#" ]; then
    cat "$report"
    fail "the $name trap reported $(grep -c . <<< "$found") problems, not $#: something else was flagged too"
  fi
}

keep_reports() { # <name>: moves the trap's gate reports aside, so the real run writes its own
  mkdir -p "$out/$1"
  if [ -d "$reports" ]; then
    cp -r "$reports/." "$out/$1/"
  fi
  forget_reports
}

# report_passed <report>: its first line says so.
report_passed() {
  if [[ "$(head -n 1 "$1" 2> /dev/null)" != *" passed in "* ]]; then
    cat "$1" 2> /dev/null
    fail "the report $1 is missing or its first line does not say that the check passed"
  fi
}

# --- An unknown trap mode is refused by name.
must_fail unknown-mode OBHIJATRA_TRAP_REFUSED 'trap\.variant=nonsense is not one of' nonsense help

# --- plain: the gates cover a build type they have never seen, and the one that the emulator tries, and pass.
must_pass plain plain :app:obhijatraGates
for report in google-free-gate bouncy-castle-gate engine-boundary-gate javarosa-pin; do
  for classpath in gatetrapCompileClasspath gatetrapRuntimeClasspath debugUnitTestRuntimeClasspath \
    shrunkCompileClasspath shrunkRuntimeClasspath coreLibraryDesugaring; do
    if ! grep -q "^  $classpath: " "$reports/$report.txt"; then
      cat "$reports/$report.txt"
      fail "the $report report does not list $classpath: the gates did not find it"
    fi
  done
done
"$python" -I - "$reports/runtime-components.json" <<'EOF' || fail "the licence gate's input does not cover gatetrap as expected"
import json
import sys

keys = set(json.load(open(sys.argv[1], encoding="utf-8"))["configurations"])
print("Licence gate input keys:", ", ".join(sorted(keys)))
needed = {
    "gatetrapRuntimeClasspath",
    "debugRuntimeClasspath",
    "releaseRuntimeClasspath",
    "shrunkRuntimeClasspath",
    "coreLibraryDesugaring",
}
tests = sorted(key for key in keys if "UnitTest" in key or "AndroidTest" in key)
sys.exit(1 if needed - keys or tests else 0)
EOF
# No false alarm in our own code, in any build type; and what was scanned is really the app.
for variant in debug release shrunk gatetrap; do
  report_passed "$reports/manifest-rules-$variant.txt"
  report_passed "$reports/forbidden-api-$variant.txt"
  if ! grep -qx "  $package.MainActivity" "$reports/forbidden-api-$variant.txt"; then
    cat "$reports/forbidden-api-$variant.txt"
    fail "the scan of $variant did not read $package.MainActivity"
  fi
done
# hooks <task>:<its build type>:<that of the modules>...: what these tasks would run (-m runs nothing). No two tasks of
# one call share a build type, so none can stand in for another.
hooks() {
  local entry task type modules gate log tasks=()
  for entry in "$@"; do tasks+=(":app:${entry%%:*}"); done
  log="hooks-${1%%:*}"
  must_pass "$log" plain -m "${tasks[@]}"
  for entry in "$@"; do
    IFS=: read -r task type modules <<< "$entry"
    for gate in ":app:forbiddenApi$type" ":app:manifestRules$type" ":core:strings:forbiddenApi$modules" \
      ":feature:work:forbiddenApi$modules" ":sync:android:forbiddenApi$modules" :core:network:forbiddenApiGate \
      :engine:javarosa:forbiddenApiGate; do
      if ! grep -q "^$gate SKIPPED" "$out/$log.log"; then
        cat "$out/$log.log"
        fail "$gate does not run before :app:$task"
      fi
    done
  done
}
hooks packageRelease:Release:Release installDebug:Debug:Debug
hooks packageReleaseBundle:Release:Release assembleGatetrap:Gatetrap:Debug
hooks packageShrunk:Shrunk:Release
echo "Trap caught: plain: every gate inspected the made-up build type gatetrap, found by name, and passed; whatever" \
  "packs or installs the app waits for the checks of its own build type and of the modules in it."
keep_reports plain

# --- boundary: JavaRosa on another build type's compile classpath is refused.
must_fail boundary OBHIJATRA_ENGINE_BOUNDARY 'gatetrapCompileClasspath has org\.getodk:' boundary :app:engineBoundaryGate
keep_reports boundary

# --- pin: no other module can change the JavaRosa version that ships; a runtime-only engine dependency passes.
must_fail pin OBHIJATRA_JAVAROSA_PIN 'gatetrapRuntimeClasspath org\.getodk:[^ ]+ was chosen by a resolution rule' \
  pin :app:javaRosaPin
must_pass pin-allowed pin :app:engineBoundaryGate :app:bouncyCastleGate
echo "Trap caught: pin-allowed: a runtime-only dependency on the engine passed the boundary and Bouncy Castle gates."
keep_reports pin

# --- swap: JavaRosa cannot be swapped for another library either.
must_fail swap OBHIJATRA_JAVAROSA_PIN \
  'gatetrapRuntimeClasspath asks for org\.getodk:javarosa but gets joda-time:joda-time:2\.10\.13 instead' \
  swap :app:javaRosaPin
keep_reports swap

# --- bouncyCastle: an older Bouncy Castle name becomes bcprov-jdk18on at the same version.
must_pass bouncy-castle bouncyCastle :app:bouncyCastleGate :app:dependencies --configuration gatetrapRuntimeClasspath
if ! grep -q 'org.bouncycastle:bcprov-jdk15to18:1.87 -> org.bouncycastle:bcprov-jdk18on:1.87' \
  "$out/bouncy-castle.log"; then
  cat "$out/bouncy-castle.log"
  fail "bcprov-jdk15to18 was not moved to bcprov-jdk18on"
fi
must_pass bouncy-castle-desugaring bouncyCastle :app:dependencies --configuration coreLibraryDesugaring
if ! grep -q 'org.bouncycastle:bcprov-jdk15to18:1.87 -> org.bouncycastle:bcprov-jdk18on:1.87' \
  "$out/bouncy-castle-desugaring.log"; then
  cat "$out/bouncy-castle-desugaring.log"
  fail "bcprov-jdk15to18 was not moved to bcprov-jdk18on in coreLibraryDesugaring, where AGP reads it"
fi
echo "Trap caught: bouncyCastle: bcprov-jdk15to18:1.87 became bcprov-jdk18on:1.87 (also in coreLibraryDesugaring)," \
  "and the gate passed."
keep_reports bouncy-castle

# --- desugar: the desugaring library reaches the licence gate, which refuses JUnit (EPL-1.0).
must_pass desugar desugar :app:runtimeComponents
"$python" -I - "$reports/runtime-components.json" "$out/desugar-only.json" <<'EOF' ||
import json
import sys

document = json.load(open(sys.argv[1], encoding="utf-8"))
entries = document["configurations"].get("coreLibraryDesugaring", [])
print("coreLibraryDesugaring:", ", ".join(entries))
if "junit:junit:4.13.2" not in entries:
    sys.exit(1)
reduced = {"schema": document["schema"], "configurations": {"coreLibraryDesugaring": entries}}
json.dump(reduced, open(sys.argv[2], "w", encoding="utf-8"))
EOF
  fail "the desugaring library did not reach the licence gate's input"
if "$python" -I tools/licencegate/licencegate.py --components "$out/desugar-only.json" \
  --policy licensing/policy.yaml --exceptions licensing/exceptions.yaml \
  --repo '.*=https://repo.maven.apache.org/maven2' --min-components 1 \
  --json "$out/desugar-verdicts.json" > "$out/desugar-licence.log" 2>&1; then
  cat "$out/desugar-licence.log"
  fail "the licence gate passed a desugaring library under EPL-1.0"
fi
"$python" -I - "$out/desugar-verdicts.json" <<'EOF' || {
import json
import sys

verdicts = {item["component"]: item["verdict"] for item in json.load(open(sys.argv[1], encoding="utf-8"))}
print("Licence verdicts:", verdicts)
# JUnit's licence is EPL-1.0, which the policy denies: anything but DENY (even UNKNOWN) means a rule changed.
sys.exit(0 if verdicts.get("junit:junit:4.13.2") == "DENY" else 1)
EOF
  cat "$out/desugar-licence.log"
  fail "the licence gate did not give JUnit's EPL-1.0 licence its DENY verdict"
}
echo "Trap caught: desugar: a library in coreLibraryDesugaring reached the licence gate, which refused it."
keep_reports desugar

# What the next runs add to modules other than the app comes from here, so that no build file has to know about it.
mkdir -p "$out/feature" "$out/network" "$out/phone"
cat > "$out/feature/GateTrapSocket.kt" << 'EOF'
package io.github.obhijatra.app.feature.work

internal class GateTrapSocket {
    fun open(host: String): java.net.Socket = java.net.Socket(host, 443)
}
EOF
cat > "$out/network/GateTrapClient.kt" << 'EOF'
package io.github.obhijatra.app.core.network

internal class GateTrapClient {
    val client = okhttp3.OkHttpClient()
}
EOF
# It has the name of a file with a grant, and says that it is in the same package.
cat > "$out/phone/AndroidNetwork.kt" << 'EOF'
package io.github.obhijatra.app.sync.android

internal class GateTrapNothing
EOF
cat > "$out/feature.gradle" << EOF
gradle.beforeProject { module ->
  if (module.path == ':feature:work') {
    module.pluginManager.withPlugin('com.android.library') {
      module.android.sourceSets.named('main') { it.kotlin.directories.add('$out/feature') }
    }
  }
}
EOF
cat > "$out/outside.gradle" << EOF
gradle.beforeProject { module ->
  if (module.path == ':core:network') {
    module.pluginManager.withPlugin('org.jetbrains.kotlin.jvm') {
      module.kotlin.sourceSets.named('main') { it.kotlin.srcDir('$out/network') }
    }
  }
  if (module.path == ':sync:android') {
    module.pluginManager.withPlugin('com.android.library') {
      module.android.sourceSets.named('main') { it.kotlin.directories.add('$out/phone') }
    }
  }
}
gradle.afterProject { module ->
  if (module.path == ':app') {
    def device = module.dependencies.project(path: ':sync:device')
    module.dependencies.add('gatetrapImplementation', module.dependencies.testFixtures(device))
  }
}
EOF

# --- forbiddenApi: a connection in one build type of the app, and a socket in a feature module.
must_fail forbidden-api OBHIJATRA_FORBIDDEN_API 'GateTrapNetwork .*uses java\.net\.HttpURLConnection' \
  forbiddenApi --init-script "$out/feature.gradle" --continue \
  :app:forbiddenApiGatetrap :app:forbiddenApiDebug :feature:work:forbiddenApiDebug
expect_items "$reports/forbidden-api-gatetrap.txt" Findings forbidden-api \
  "[NET] $package.GateTrapNetwork (GateTrapNetwork.kt:13) uses java.net.HttpURLConnection" \
  "[NET] $package.GateTrapNetwork (GateTrapNetwork.kt:13) uses java.net.URL" \
  "[NET] $package.GateTrapNetwork (GateTrapNetwork.kt:13) uses java.net.URLConnection"
report_passed "$reports/forbidden-api-debug.txt"
expect_items "$root/android/feature/work/build/reports/obhijatra/forbidden-api-debug.txt" Findings forbidden-api \
  "[NET] $package.feature.work.GateTrapSocket (GateTrapSocket.kt:4) uses java.net.Socket"
echo "Trap caught: forbiddenApi: a socket in a feature module was refused by name as well, and the debug build passed."
keep_reports forbidden-api

# --- manifest: one trap for each rule; each is named, and nothing else is. The build type itself is not debuggable
# here, so that this is found only by reading the merged manifest.
must_fail manifest OBHIJATRA_MANIFEST_RULES 'not in docs/security/permissions\.md: .*READ_CONTACTS' \
  manifest :app:manifestRulesGatetrap
parts='not in docs/security/exported-components.md: | android/app | gatetrap |'
# The library with the tests' empty window brings it along open; src/debug/AndroidManifest.xml, which this build has not
# got, closes it.
from_library=androidx.activity.ComponentActivity
requests='not in docs/security/permissions.md: | android/app | gatetrap |'
expect_items "$reports/manifest-rules-gatetrap.txt" Problems manifest \
  "$parts activity | $package.GateTrapExportedActivity | - | - | - | - | ? |" \
  "$parts activity | $from_library | - | - | - | - | ? |" \
  "activity $from_library does not set android:taskAffinity=\"\"" \
  "$requests uses-permission | android.permission.READ_CONTACTS | - | ? | ? |" \
  "$requests uses-permission-sdk-23 | android.permission.READ_CALENDAR | maxSdkVersion=30 | ? | ? |" \
  "$requests uses-feature | android.hardware.nfc | required=true | ? | ? |" \
  "$requests queries package | org.example.other | - | ? | ? |" \
  'of docs/security/permissions.md: uses-permission | android.permission.CAMERA | -' \
  "activity $package.GateTrapAffinityActivity does not set android:taskAffinity=\"\"" \
  'android:allowBackup is "true"; it has to be "false"' \
  'android:dataExtractionRules is missing; it has to be "@xml/data_extraction_rules"' \
  'android:usesCleartextTraffic is "true"; it has to be left out' \
  'android:largeHeap is set' \
  'debuggable by the merged manifest; only the debug build may be' \
  'a <profileable> element; no build is open to tools that measure'
echo "Trap caught: manifest: each rule for the merged manifest refused what breaks it, by name."
keep_reports manifest

# --- debuggable: only debug may be; gatetrap stands in for all others.
must_fail debuggable OBHIJATRA_MANIFEST_RULES 'debuggable by the build type, the merged manifest' \
  debuggable :app:manifestRulesGatetrap
expect_items "$reports/manifest-rules-gatetrap.txt" Problems debuggable \
  'debuggable by the build type, the merged manifest; only the debug build may be'
keep_reports debuggable

# --- outside: what a grant allows in a module, and what is not scanned, must not come in from elsewhere.
must_fail outside OBHIJATRA_GATE_COVERAGE "compiles code from outside its folder: $out/network" \
  plain --init-script "$out/outside.gradle" --continue \
  :core:network:forbiddenApiMain :sync:android:forbiddenApiDebug :app:googleFreeGate
for expected in "compiles code from outside its folder: $out/phone" \
  'a grant for one of these would count for all, so give them different names: ' \
  'gatetrapRuntimeClasspath has the test fixtures of :sync:device'; do
  if ! grep -Fq "$expected" "$out/outside.log"; then
    cat "$out/outside.log"
    fail "the outside trap did not report: $expected"
  fi
done
echo "Trap caught: outside: the same in an Android module, a file with the name of a granted one, and test fixtures in" \
  "the app were refused too."
keep_reports outside

# --- included-build: a build added with --include-build has no gates, so every gate stops on coverage. It stands
# in for org.jspecify:jspecify, which the app ships, so Gradle also swaps it into the app's classpaths.
included="$out/made-up-included"
mkdir -p "$included"
echo "rootProject.name = 'jspecify'" > "$included/settings.gradle"
cat > "$included/build.gradle" <<'EOF'
plugins { id 'java-library' }
group = 'org.jspecify'
java { sourceCompatibility = JavaVersion.VERSION_1_8; targetCompatibility = JavaVersion.VERSION_1_8 }
EOF
must_fail included-build OBHIJATRA_GATE_COVERAGE 'debugRuntimeClasspath has project [^ ]+ from the build [^ ]+, which' \
  plain --include-build "$included" :app:engineBoundaryGate
if ! grep -q "the included build '" "$out/included-build.log"; then
  cat "$out/included-build.log"
  fail "the included build itself was not reported"
fi
keep_reports included-build
