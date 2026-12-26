#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Installs Go or Node.js on a GitHub machine from the maker's own site, and refuses a download whose
# SHA-256 differs from the one in the workflow. Usage: install_toolchain.sh go|node
set -euo pipefail

case "${1:-}" in
  go) url="https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz"; sum=$GO_SHA256 ;;
  node) url="https://nodejs.org/dist/v${NODE_VERSION}/node-v${NODE_VERSION}-linux-x64.tar.xz"; sum=$NODE_SHA256 ;;
  *) echo "usage: $0 go|node" >&2; exit 2 ;;
esac

file="$RUNNER_TEMP/$1.tar"
curl -sSfL --retry 3 -o "$file" "$url"
echo "$sum  $file" | sha256sum -c -
mkdir -p "$RUNNER_TEMP/$1"
tar -xf "$file" -C "$RUNNER_TEMP/$1" --strip-components=1
rm "$file"
echo "$RUNNER_TEMP/$1/bin" >> "$GITHUB_PATH"
