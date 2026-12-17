#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Installs an Obhijatra TEST build on the phone over the USB cable.
#
# Plain English: reads the APK's app ID and name first, and refuses anything that is not one of
# Obhijatra's own test builds (app ID ending in .debug, .benchmark or .testlab, named
# "Obhijatra TEST"). The real app ID is never installed by this script. An older copy of the same
# test build is replaced; its test data is kept. No permissions are granted.
#
# Usage: install.sh APK
# Exit status: 0 = installed, 2 = refused or failed.
set -euo pipefail
# shellcheck source=tools/device/lib.sh
. "$(dirname "$0")/lib.sh"

case "${1:-}" in
    -h | --help | "")
        show_help
        exit 0
        ;;
esac
apk="$1"
[ -f "$apk" ] || die "no APK at $apk"

sdk="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-$HOME/Android/Sdk}}"
build_tools="$(find "$sdk/build-tools" -mindepth 1 -maxdepth 1 -type d 2>/dev/null | sort -V | tail -n 1)"
aapt2="${build_tools:-/nonexistent}/aapt2"
[ -x "$aapt2" ] || die "aapt2 not found in $sdk/build-tools (needed to read the APK's app ID)"

badging="$("$aapt2" dump badging "$apk")" || die "aapt2 could not read $apk"
app_id="$(sed -n "s/^package: name='\([^']*\)'.*/\1/p" <<<"$badging")"
version="$(sed -n "s/^package: .* versionName='\([^']*\)'.*/\1/p" <<<"$badging")"
label="$(sed -n "s/^application-label:'\(.*\)'$/\1/p" <<<"$badging" | head -n 1)"
require_test_id "$app_id"
[ "$label" = "Obhijatra TEST" ] || die "the app's name is '$label', not 'Obhijatra TEST'; refused"

need_one_device
note "Installing $app_id (version ${version:-unknown}, \"$label\") ..."
result="$(adb install -r "$apk" 2>&1 | tr -d '\r')" || die "install failed: $result"
grep -q '^Success' <<<"$result" || die "install failed: $result"
is_installed "$app_id" || die "the phone does not list $app_id after installing"
echo "Installed $app_id (version ${version:-unknown}) from $(basename "$apk")"
