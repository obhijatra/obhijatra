#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Removes an Obhijatra TEST build, and its test data, from the phone.
#
# Plain English: only Obhijatra's own test app IDs are accepted (.debug, .benchmark, .testlab);
# any other app ID is refused, so no other app on the phone can be removed by mistake.
#
# Usage: uninstall.sh [APP_ID]     (default: io.github.obhijatra.app.debug)
# Exit status: 0 = removed or was not installed, 2 = refused or failed.
set -euo pipefail
# shellcheck source=tools/device/lib.sh
. "$(dirname "$0")/lib.sh"

case "${1:-}" in
    -h | --help)
        show_help
        exit 0
        ;;
esac
app_id="${1:-$OBH_APP_ID}"
require_test_id "$app_id"
need_one_device

if ! is_installed "$app_id"; then
    echo "$app_id is not installed; nothing to remove"
    exit 0
fi
result="$(adb uninstall "$app_id" 2>&1 | tr -d '\r')" || die "uninstall failed: $result"
grep -q '^Success' <<<"$result" || die "uninstall failed: $result"
! is_installed "$app_id" || die "the phone still lists $app_id"
echo "Removed $app_id"
