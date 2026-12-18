#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Seeded traps for the supply-chain gates (android/build-logic; Wave 1 step 2), run by CI's android job from
# the repository root, before the real build. Each run adds a made-up build type, `gatetrap`, to the app with
# -Pobhijatra.trap.variant=<mode> (see android/app/build.gradle.kts):
# - an unknown mode is refused by name;
# - plain: every gate passes, and each report lists gatetrap's classpaths (the gates find build types by name);
# - boundary: JavaRosa's runtime form on gatetrap's compile classpath gives OBHIJATRA_ENGINE_BOUNDARY;
# - pin: a resolution rule changes the JavaRosa version that would ship, giving OBHIJATRA_JAVAROSA_PIN, while a
#   runtime-only dependency on the engine passes the boundary and Bouncy Castle gates (no false alarm);
# - bouncyCastle: bcprov-jdk15to18 is moved to bcprov-jdk18on at the same version, and the gate passes;
# - desugar: a library in coreLibraryDesugaring reaches the licence gate's input, and the licence gate
#   refuses it (JUnit is EPL-1.0).
# A trap that must fail passes only if Gradle fails with the expected named error on the expected line. A
# download or resolution failure fails the step instead. Runs are online on purpose: with --offline,
# dependency verification cannot re-check a library's signature (run 50279282856).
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
  if grep -Eq "$not_the_gate" "$out/$name.log"; then
    cat "$out/$name.log"
    fail "gate trap '$name' failed for another reason (download, resolution or coverage), not $code"
  fi
  if ! grep -q "$code" "$out/$name.log" || ! grep -Eq "$pattern" "$out/$name.log"; then
    cat "$out/$name.log"
    fail "gate trap '$name' failed without $code on a line matching: $pattern"
  fi
  echo "Trap caught: $name failed with $code: $(grep -Em1 "$pattern" "$out/$name.log" | sed 's/^[ >-]*//')"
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

# --- plain: the gates cover a build type they have never seen, and pass.
must_pass plain plain :app:obhijatraGates
for report in google-free-gate bouncy-castle-gate engine-boundary-gate javarosa-pin; do
  for classpath in gatetrapCompileClasspath gatetrapRuntimeClasspath debugUnitTestRuntimeClasspath \
    obhijatraDesugaringClasspath; do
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
needed = {"gatetrapRuntimeClasspath", "debugRuntimeClasspath", "releaseRuntimeClasspath", "obhijatraDesugaringClasspath"}
tests = sorted(key for key in keys if "UnitTest" in key or "AndroidTest" in key)
sys.exit(1 if needed - keys or tests else 0)
EOF
echo "Trap caught: plain: every gate inspected the made-up build type gatetrap, found by name, and passed."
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

# --- bouncyCastle: an older Bouncy Castle name becomes bcprov-jdk18on at the same version.
must_pass bouncy-castle bouncyCastle :app:bouncyCastleGate :app:dependencies --configuration gatetrapRuntimeClasspath
if ! grep -q 'org.bouncycastle:bcprov-jdk15to18:1.87 -> org.bouncycastle:bcprov-jdk18on:1.87' \
  "$out/bouncy-castle.log"; then
  cat "$out/bouncy-castle.log"
  fail "bcprov-jdk15to18 was not moved to bcprov-jdk18on"
fi
echo "Trap caught: bouncyCastle: bcprov-jdk15to18:1.87 became bcprov-jdk18on:1.87, and the gate passed."
keep_reports bouncy-castle

# --- desugar: the desugaring library reaches the licence gate, which refuses JUnit (EPL-1.0).
must_pass desugar desugar :app:runtimeComponents
"$python" -I - "$reports/runtime-components.json" "$out/desugar-only.json" <<'EOF' ||
import json
import sys

document = json.load(open(sys.argv[1], encoding="utf-8"))
entries = document["configurations"].get("obhijatraDesugaringClasspath", [])
print("obhijatraDesugaringClasspath:", ", ".join(entries))
if "junit:junit:4.13.2" not in entries:
    sys.exit(1)
reduced = {"schema": document["schema"], "configurations": {"obhijatraDesugaringClasspath": entries}}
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
# A refusal must be a real verdict on the licence: not a pass, and not a failed download.
sys.exit(0 if verdicts.get("junit:junit:4.13.2") not in (None, "FETCH-FAILED", "ALLOW", "OWNER-APPROVED", "REVIEWED") else 1)
EOF
  cat "$out/desugar-licence.log"
  fail "the licence gate did not refuse the desugaring library on its licence"
}
echo "Trap caught: desugar: a library in coreLibraryDesugaring reached the licence gate, which refused it."
keep_reports desugar
