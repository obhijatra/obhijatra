#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Downloads the test (debug) APK that GitHub Actions built, onto the HDD.
#
# Plain English: finds the newest "PR checks" run on main that passed, downloads its
# "obhijatra-debug-apk" artefact (a zip file GitHub keeps for 7 days), checks the download against
# the fingerprint (SHA-256) GitHub published for it, and unpacks the APK into
# /mnt/hdd/obhijatra-builds/run-<run ID>/. Nothing is built on the laptop.
#
# Usage: fetch-apk.sh [--run RUN_ID]
#   --run RUN_ID   take the artefact of this run instead (for example a pull request's run;
#                  its code may not be reviewed yet, so the script says so)
# Prints the path of the APK as its last line. Needs the GitHub CLI (gh), signed in.
# Exit status: 0 = downloaded, 2 = could not download or the fingerprint did not match.
set -euo pipefail
# shellcheck source=tools/device/lib.sh
. "$(dirname "$0")/lib.sh"

artefact_name="obhijatra-debug-apk"
run_id=""
while [ $# -gt 0 ]; do
    case "$1" in
        --run)
            run_id="${2:?--run needs a run ID}"
            shift 2
            ;;
        -h | --help)
            show_help
            exit 0
            ;;
        *) die "unknown option '$1' (see --help)" ;;
    esac
done
command -v gh >/dev/null || die "the GitHub CLI (gh) is not installed"
command -v jq >/dev/null || die "jq is not installed"
[[ -z "$run_id" || "$run_id" =~ ^[0-9]+$ ]] || die "a run ID is a number"

ensure_off_ssd "$OBH_BUILDS"
# gh may stage downloads in the temporary folder; keep that on the HDD too.
export TMPDIR="$OBH_BUILDS/.tmp"
mkdir -p "$TMPDIR"

if [ -z "$run_id" ]; then
    run_id="$(gh run list -R "$OBH_REPO" --workflow pr.yml --branch main --event push \
        --status success --limit 1 --json databaseId --jq '.[0].databaseId // empty')"
    [ -n "$run_id" ] || die "no successful 'PR checks' run on main was found"
fi

run_json="$(gh api "repos/$OBH_REPO/actions/runs/$run_id")"
head_sha="$(jq -r '.head_sha' <<<"$run_json")"
branch="$(jq -r '.head_branch' <<<"$run_json")"
event="$(jq -r '.event' <<<"$run_json")"
conclusion="$(jq -r '.conclusion' <<<"$run_json")"
run_url="$(jq -r '.html_url' <<<"$run_json")"
[ "$branch" = main ] && [ "$event" = push ] ||
    warn "run $run_id built branch '$branch' ($event), not main: its code may not be reviewed yet"
[ "$conclusion" = success ] || warn "run $run_id did not pass (conclusion: $conclusion)"

artefact_json="$(gh api "repos/$OBH_REPO/actions/runs/$run_id/artifacts" \
    --jq "[.artifacts[] | select(.name == \"$artefact_name\" and (.expired | not))] | .[0] // empty")"
[ -n "$artefact_json" ] || die "run $run_id has no '$artefact_name' artefact (or it has expired after 7 days)"
artefact_id="$(jq -r '.id' <<<"$artefact_json")"
digest="$(jq -r '.digest // ""' <<<"$artefact_json")"

dest="$OBH_BUILDS/run-$run_id"
mkdir -p "$dest"
zip="$dest/$artefact_name.zip"
note "Downloading artefact $artefact_id from run $run_id (commit ${head_sha:0:7}, $branch) ..."
gh api "repos/$OBH_REPO/actions/artifacts/$artefact_id/zip" >"$zip"

zip_sha="$(sha256sum "$zip" | awk '{ print $1 }')"
if [ -n "$digest" ]; then
    [ "sha256:$zip_sha" = "$digest" ] ||
        die "the download's SHA-256 ($zip_sha) does not match GitHub's ($digest); deleted nothing, check $zip"
    note "Fingerprint matches GitHub's published SHA-256."
else
    warn "GitHub published no fingerprint for this artefact; the download could not be checked"
fi

# Only the APK is taken out of the zip, without any folder names inside it.
unzip -o -q -j "$zip" app-debug.apk -d "$dest" || die "the artefact has no app-debug.apk"
apk="$dest/app-debug.apk"
apk_sha="$(sha256sum "$apk" | awk '{ print $1 }')"

cat >"$dest/SOURCE.txt" <<EOF
Repository:          $OBH_REPO
Run:                 $run_id ($run_url)
Commit:              $head_sha
Branch and event:    $branch ($event), conclusion $conclusion
Artefact:            $artefact_name, ID $artefact_id
Artefact SHA-256:    ${digest:-not published} (download: sha256:$zip_sha)
APK SHA-256:         $apk_sha
Downloaded (UTC):    $(date -u '+%Y-%m-%d %H:%M:%S')
EOF
rm -f "$zip"
note "Saved $apk (SHA-256 $apk_sha); details in $dest/SOURCE.txt"
printf '%s\n' "$apk"
