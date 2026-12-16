#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Seeded traps for the Test Lab content check. Plain English: proves the check
#   - BLOCKS a release APK (the real app ID and name),
#   - BLOCKS a test APK with a made-up GitHub token planted inside it (made fresh on every run,
#     so no token-like text is ever stored in the repository), and
#   - ALLOWS the ordinary test APK.
# Usage: content_check_traps.sh DEBUG_APK RELEASE_APK
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
debug_apk="${1:?usage: content_check_traps.sh DEBUG_APK RELEASE_APK}"
release_apk="${2:?usage: content_check_traps.sh DEBUG_APK RELEASE_APK}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
failures=0
summary="${GITHUB_STEP_SUMMARY:-/dev/null}"
{
  echo "### Test Lab content check: seeded traps"
  echo
  echo "| Case | Expected | Result |"
  echo "|---|---|---|"
} >> "$summary"

expect() { # expect NAME EXPECTED(allowed|blocked) APK
  local name="$1" expected="$2" apk="$3" status=0 got
  "$here/content_check.sh" "$apk" > "$work/out.txt" 2>&1 || status=$?
  case "$status" in
    0) got=allowed ;;
    1) got=blocked ;;
    *) got="error ($status)" ;;
  esac
  sed 's/^/    /' "$work/out.txt"
  if [ "$got" = "$expected" ]; then
    echo "as expected: $name -> $got"
    echo "| $name | $expected | $got (as expected) |" >> "$summary"
  else
    echo "WRONG: $name -> $got, expected $expected"
    echo "| $name | $expected | **$got (WRONG)** |" >> "$summary"
    failures=$((failures + 1))
  fi
}

# Trap 1: a test APK with a made-up GitHub token in its assets.
cp "$debug_apk" "$work/planted.apk"
mkdir -p "$work/plant/assets"
python3 -I -c 'import secrets, string; a = string.ascii_letters + string.digits; print("token = ghp_" + "".join(secrets.choice(a) for _ in range(36)))' \
  > "$work/plant/assets/leak.txt"
(cd "$work/plant" && zip -q "$work/planted.apk" assets/leak.txt)

expect "Release APK (real app ID and name)" blocked "$release_apk"
expect "Test APK with a planted made-up token" blocked "$work/planted.apk"
expect "Ordinary test APK" allowed "$debug_apk"

if [ "$failures" -ne 0 ]; then
  echo "$failures content-check trap(s) behaved wrongly." >&2
  exit 1
fi
echo "All content-check traps behaved as expected."
