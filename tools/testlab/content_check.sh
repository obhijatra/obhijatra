#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Test Lab content check (build plan section 2.5; CLAUDE.md "Technical facts").
#
# Plain English: before an APK may be sent to Firebase Test Lab (Google's phones), this checks
#   1. it is a TEST build: its app ID ends in .debug, .benchmark or .testlab, never the real ID;
#   2. its name on the phone is exactly "Obhijatra TEST";
#   3. no key, token or password is hidden inside it (gitleaks scans the unpacked files and the
#      readable text inside them).
# Usage: content_check.sh APK    (needs aapt2 from the Android SDK and gitleaks on the PATH)
# Exit status: 0 = allowed, 1 = blocked, 2 = the check itself could not run.
set -euo pipefail

apk="${1:?usage: content_check.sh APK}"
fail() { echo "BLOCKED: $*" >&2; exit 1; }

sdk="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}"
[ -n "$sdk" ] || { echo "ANDROID_HOME is not set" >&2; exit 2; }
build_tools="$(find "$sdk/build-tools" -mindepth 1 -maxdepth 1 -type d | sort -V | tail -n 1)"
aapt2="$build_tools/aapt2"
[ -x "$aapt2" ] || { echo "aapt2 not found in $sdk/build-tools" >&2; exit 2; }
command -v gitleaks >/dev/null || { echo "gitleaks is not installed" >&2; exit 2; }

badging="$("$aapt2" dump badging "$apk")" || { echo "aapt2 could not read $apk" >&2; exit 2; }
package="$(sed -n "s/^package: name='\([^']*\)'.*/\1/p" <<<"$badging")"
label="$(sed -n "s/^application-label:'\(.*\)'$/\1/p" <<<"$badging" | head -n 1)"

case "$package" in
  io.github.obhijatra.app.debug | io.github.obhijatra.app.benchmark | io.github.obhijatra.app.testlab) ;;
  *) fail "app ID '$package' is not a test build ID (.debug, .benchmark or .testlab)" ;;
esac
[ "$label" = "Obhijatra TEST" ] || fail "app name is '$label', not 'Obhijatra TEST'"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/scan/unpacked"
unzip -q "$apk" -d "$work/scan/unpacked"
# Readable text from every file, including the compiled code (classes*.dex) and resources.
find "$work/scan/unpacked" -type f -print0 | sort -z | xargs -0 strings -a -n 8 > "$work/scan/strings.txt"
if ! gitleaks dir "$work/scan" --no-banner --redact --exit-code 1 --log-level warn; then
  fail "gitleaks found something that looks like a key, token or password in $apk"
fi

echo "ALLOWED: $apk is a test build ($package, \"$label\") with no keys or tokens found."
