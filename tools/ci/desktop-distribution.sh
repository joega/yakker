#!/usr/bin/env bash
# Fetch a reviewed, successful native workflow from this exact source revision.
# Does not run any code in the artifacts or change tags, releases or pins.
set -euo pipefail
cd "$(dirname "$0")/../.."
repo=joega/yakker
[[ $# == 2 && $1 =~ ^[1-9][0-9]*$ && ! -e $2 && ! -L $2 ]] ||
    { echo "usage: $0 RUN_ID NEW_OUTPUT_DIRECTORY" >&2; exit 2; }
git diff --quiet HEAD -- || { echo 'Use a clean source checkout' >&2; exit 1; }
revision=$(git rev-parse HEAD)
run=$(gh api "repos/$repo/actions/runs/$1")
jq -e --arg revision "$revision" --arg repo "$repo" '
    .head_sha == $revision and .head_repository.full_name == $repo and
    .path == ".github/workflows/desktop-native.yml" and .conclusion == "success" and
    .status == "completed" and (.event == "push" or .event == "workflow_dispatch")
' <<<"$run" >/dev/null || { echo "Wrong revision, workflow, repository or status" >&2; exit 1; }
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
gh run download "$1" --repo "$repo" --pattern 'Yakker-*' --dir "$tmp/native"
gh run download "$1" --repo "$repo" --name desktop-distribution --dir "$tmp/combined"
python3 -B tools/ci/desktop_release.py assemble "$tmp/native" --output "$tmp/checked"
diff -r "$tmp/checked" "$tmp/combined"
mkdir -p -- "$2"
cp -p "$tmp/checked"/* "$2/"
(cd "$2" && sha256sum --check SHA256SUMS)
