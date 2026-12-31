#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Prepares the folder from which the container image is built, from server programs for Linux.
#   image.sh <folder that is not there yet> <processor>=<program> ...     such as amd64=./obhijatra
set -euo pipefail

to=$1
shift
mkdir "$to"
cp "$(dirname "$0")/../../server/container/Dockerfile" "$to/"
# Docker gives a new volume the owner and the rights that the folder has in the image.
mkdir -p "$to/rootfs/data" "$to/rootfs/backups" "$to/rootfs/tmp"
chmod 700 "$to/rootfs/data" "$to/rootfs/backups"
chmod 1777 "$to/rootfs/tmp"
for one in "$@"; do
  install -m 755 "${one#*=}" "$to/obhijatra-${one%%=*}"
done
