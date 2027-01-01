#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# The tests of the website in real browsers, as GitHub runs them (.github/workflows/server-web.yml):
#   browsers.sh version                 the version of Playwright, as "version=1.2.3"
#   browsers.sh install BROWSER         the browser that belongs to that version, and what it needs from Ubuntu
#   browsers.sh test PART BROWSER       one part of the tests, against the program "obhijatra" in the top folder
# BROWSER is chromium, firefox or webkit. A PART can be split: console-2-of-5 is the second fifth of it.
# The part "converter" runs in Chromium only.
set -euo pipefail

usage() { echo "usage: $0 version | install BROWSER | test PART BROWSER" >&2; exit 2; }

top=$(cd "$(dirname "$0")/../.." && pwd)
cd "$top/web"
command=${1:-}

if [ "$command" = version ] && [ $# = 1 ]; then
  node -p '"version=" + require("@playwright/test/package.json").version'
  exit
elif [ "$command" = install ] && [ $# = 2 ]; then
  browser=$2
elif [ "$command" = test ] && [ $# = 3 ]; then
  part=$2 browser=$3
else
  usage
fi
case $browser in chromium | firefox | webkit) ;; *) usage ;; esac
if [[ ${part:-} == converter* && $browser != chromium ]]; then
  echo "::error::The tests of the converter run in Chromium only" >&2
  exit 2
fi

if [ "$command" = install ]; then
  # What is there already is not fetched again. "Only the shell" is the Chromium without windows.
  # Three tries: now and then a place that Ubuntu's list names does not answer for a moment.
  for pause in 20 60; do
    npx playwright install --with-deps --only-shell "$browser" && exit
    echo "::notice::The browser could not be installed. Next try in $pause seconds."
    sleep "$pause"
  done
  npx playwright install --with-deps --only-shell "$browser"
  exit
fi

export BROWSERS=$browser OBHIJATRA_E2E_SERVER=$top/obhijatra
if [ ! -x "$OBHIJATRA_E2E_SERVER" ]; then
  echo "::error::There is no server program at $OBHIJATRA_E2E_SERVER"
  exit 1
fi

share=()
if [[ $part =~ ^(.+)-([1-9])-of-([1-9])$ ]]; then
  part=${BASH_REMATCH[1]}
  share=("--shard=${BASH_REMATCH[2]}/${BASH_REMATCH[3]}")
fi
run() { npx playwright test --forbid-only --reporter=list,github --trace=retain-on-failure "$@"; }

case $part in
  console) run tests/console --workers=3 "${share[@]}" ;;
  # The pages for people without an account: live sessions, and forms by link.
  live) run tests/live tests/public --workers=3 "${share[@]}" ;;
  collect) run --config tests/collect "${share[@]}" ;;
  fill) run --config tests/fill "${share[@]}" ;;
  converter) run --config tests/unit/converter/browser "${share[@]}" ;;
  # Three short ones: the store on a device, a device and the real server, and the gallery of components.
  device)
    run --config tests/unit/device/browser
    run --config tests/e2e
    run --config tests/ui
    ;;
  *) usage ;;
esac
