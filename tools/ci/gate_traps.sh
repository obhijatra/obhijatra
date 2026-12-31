#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Seeded traps for the build's gates (android/build-logic; Wave 1 step 2: the supply-chain gates, the
# forbidden-API gate and the manifest rules), run by CI's android job from the repository root, before the real
# build. Each run adds a made-up build type, `gatetrap`, to the app with -Pobhijatra.trap.variant=<mode> (see
# android/app/build.gradle.kts):
# - an unknown mode is refused by name;
# - plain: every gate passes, and each report lists gatetrap's classpaths (the gates find build types by name);
#   the forbidden-API and manifest-rules reports of debug, release and gatetrap all pass, and each scan read the
#   app's own MainActivity; a dry run of each way to make an APK or app bundle, or to install (packageRelease,
#   packageReleaseBundle, assembleGatetrap, installDebug), lists that variant's forbidden-API scan and manifest
#   rules and both engine modules' forbidden-API gates;
# - boundary: JavaRosa's runtime form on gatetrap's compile classpath gives OBHIJATRA_ENGINE_BOUNDARY;
# - pin: a resolution rule changes the JavaRosa version that would ship, giving OBHIJATRA_JAVAROSA_PIN, while a
#   runtime-only dependency on the engine passes the boundary and Bouncy Castle gates (no false alarm);
# - swap: a resolution rule swaps JavaRosa for another library, giving OBHIJATRA_JAVAROSA_PIN;
# - bouncyCastle: bcprov-jdk15to18 is moved to bcprov-jdk18on at the same version, on gatetrap's runtime
#   classpath and in coreLibraryDesugaring, and the gate passes;
# - desugar: a library in coreLibraryDesugaring reaches the licence gate's input, and the licence gate
#   refuses it (JUnit is EPL-1.0: DENY);
# - forbiddenApi: a seeded HttpURLConnection call, compiled into gatetrap only, gives OBHIJATRA_FORBIDDEN_API,
#   which names it and nothing else; debug, which never holds it, still passes;
# - manifest: a manifest overlay and a profileable gatetrap give OBHIJATRA_MANIFEST_RULES with exactly eight named
#   problems (an unlisted exported activity, a missing taskAffinity, debuggable by the manifest alone and without
#   a test suffix, profileable outside benchmark and without the .benchmark suffix, largeHeap, INTERNET);
# - debuggable: a debuggable gatetrap gives OBHIJATRA_MANIFEST_RULES with exactly its two named problems;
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
not_the_gate='Could not resolve|Could not GET|Could not HEAD|No cached version|UnknownHostException|timed out'
not_the_gate+='|Connection refused|Dependency verification failed|OBHIJATRA_CANNOT_RESOLVE|OBHIJATRA_GATE_COVERAGE'
rm -rf "$out" "$reports"
mkdir -p "$out"

fail() {
  echo "::error::$1"
  exit 1
}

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
  rm -rf "$reports"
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
# plain also proves the forbidden-API gate and the manifest rules cover every build type, gatetrap included,
# with no false alarm on the real code, and that each scan read the app's own compiled code (critique 0.14).
for variant in debug release gatetrap; do
  for report in "forbidden-api-$variant" "manifest-rules-$variant"; do
    first=$(head -n 1 "$reports/$report.txt" 2>/dev/null)
    if [[ "$first" != *" passed in android/app "* ]]; then
      cat "$reports/$report.txt" 2>/dev/null
      fail "the $report report is missing or its first line does not say it passed"
    fi
  done
  if ! awk 'index($0, "Classes read") == 1 { inside = 1; next } /^[^ ]/ { inside = 0 }
    inside && $1 == "io.github.obhijatra.app.MainActivity" { found = 1 } END { exit !found }' \
    "$reports/forbidden-api-$variant.txt"; then
    cat "$reports/forbidden-api-$variant.txt"
    fail "the forbidden-api-$variant report does not list io.github.obhijatra.app.MainActivity under Classes read"
  fi
done
# Hooks (critiques 12 and 0.4): every way to make an APK or app bundle, or to install, runs the gates first. One
# dry run (-m: Gradle lists the tasks it would run, and runs none) per way in, each checked for its own variant's
# tasks, so one hook cannot stand in for another.
for entry in packageRelease:Release packageReleaseBundle:Release assembleGatetrap:Gatetrap installDebug:Debug; do
  task=${entry%%:*}
  variant=${entry#*:}
  must_pass "hooks-$task" plain -m ":app:$task"
  for gate in ":app:forbiddenApi$variant" ":app:manifestRules$variant" :engine:api:forbiddenApiGate \
    :engine:javarosa:forbiddenApiGate; do
    if ! grep -q "^$gate SKIPPED" "$out/hooks-$task.log"; then
      cat "$out/hooks-$task.log"
      fail "$gate does not run before :app:$task"
    fi
  done
done
echo "Trap caught: plain: every gate inspected the made-up build type gatetrap, found by name, and passed;" \
  "the forbidden-API scans read MainActivity in debug, release and gatetrap, and packageRelease," \
  "packageReleaseBundle, assembleGatetrap and installDebug each run their variant's scan and manifest rules" \
  "and both engine modules' forbidden-API gates first."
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

# --- forbiddenApi: a seeded HttpURLConnection call (test plan TM-11), compiled only into gatetrap, is refused,
# and nothing else is flagged; debug, which never holds the trap, still passes.
must_fail forbidden-api OBHIJATRA_FORBIDDEN_API 'GateTrapNetwork .*uses java\.net\.HttpURLConnection' \
  forbiddenApi :app:forbiddenApiGatetrap
# The report must exist and name the seeded call before "nothing else is flagged" can mean anything (critique 1.9).
findings=$(items "$reports/forbidden-api-gatetrap.txt" Findings)
if ! grep -q 'GateTrapNetwork .*uses java\.net\.HttpURLConnection' <<< "$findings"; then
  cat "$reports/forbidden-api-gatetrap.txt" 2>/dev/null
  fail "the forbidden-API trap's report is missing or does not name the seeded call"
fi
if grep -v 'GateTrapNetwork' <<< "$findings"; then
  cat "$reports/forbidden-api-gatetrap.txt"
  fail "the forbidden-API trap flagged other code too (a false alarm)"
fi
must_pass forbidden-api-debug forbiddenApi :app:forbiddenApiDebug
echo "Trap caught: forbiddenApi: the seeded HttpURLConnection call was refused by name, in gatetrap only."
keep_reports forbidden-api

# --- manifest: one trap per rule; each is named, and nothing else is. gatetrap is not debuggable by its build type
# here, so the debuggable problems come from reading the merged manifest itself (critique 0.1).
must_fail manifest OBHIJATRA_MANIFEST_RULES 'GateTrapExportedActivity is exported but not listed' \
  manifest :app:manifestRulesGatetrap
trap_id=io.github.obhijatra.app.gatetrap # gatetrap's application ID: the debug ID's suffix replaced by .gatetrap
expect_items "$reports/manifest-rules-gatetrap.txt" Problems manifest \
  'activity io.github.obhijatra.app.GateTrapExportedActivity is exported but not listed' \
  'activity io.github.obhijatra.app.GateTrapAffinityActivity does not set android:taskAffinity=""' \
  'android/app gatetrap is debuggable (build type setting: false; merged manifest: true)' \
  "android/app gatetrap is debuggable but its application ID $trap_id has no test suffix" \
  'android/app gatetrap has a <profileable> element; only benchmark may' \
  "android/app gatetrap has a <profileable> element but its application ID $trap_id has no .benchmark suffix" \
  'android/app gatetrap sets android:largeHeap' \
  'android/app gatetrap requests android.permission.INTERNET'
echo "Trap caught: manifest: an unlisted exported activity, a missing taskAffinity, a debuggable manifest," \
  "a profileable build, largeHeap and INTERNET were each refused by name."
keep_reports manifest

# --- debuggable: only debug may be debuggable (SE-02); gatetrap stands in for release and benchmark. The build
# type is debuggable, so the merger writes android:debuggable="true" too, and the full detail is required
# (critique 0.1).
must_fail debuggable OBHIJATRA_MANIFEST_RULES \
  'android/app gatetrap is debuggable \(build type setting: true; merged manifest: true\)' \
  debuggable :app:manifestRulesGatetrap
expect_items "$reports/manifest-rules-gatetrap.txt" Problems debuggable \
  'android/app gatetrap is debuggable (build type setting: true; merged manifest: true)' \
  "android/app gatetrap is debuggable but its application ID $trap_id has no test suffix"
echo "Trap caught: debuggable: a debuggable build type other than debug was refused, as was its missing test suffix."
keep_reports debuggable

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
