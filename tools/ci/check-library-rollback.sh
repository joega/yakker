#!/usr/bin/env bash
# Exercise the actual 2.0 release reader without touching the login library.
set -euo pipefail
cd "$(dirname "$0")/../.."
root=$PWD
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
mkdir "$work/stable" "$work/home"
export YAKKER_ROLLBACK_HOME="$work/home"
git archive 5fb80ba9770579b0a3ae25fe50a7781fe9c76823 go.mod go.sum internal | tar -x -C "$work/stable"
for build in stable candidate; do
    src=$root
    if [[ $build == stable ]]; then src=$work/stable; fi
    python3 - "$src" "$root" >"$work/map.json" <<'PY'
import json, sys
src, root = sys.argv[1:]
print(json.dumps({"Replace": {src + "/internal/recording/rollback_qa_test.go":
                              root + "/tools/ci/testdata/rollback_test.go"}}))
PY
    (cd "$src" && go test -c -overlay="$work/map.json" -o "$work/$build.test" ./internal/recording)
done
for step in seed upgrade incompatible remove restore; do
    case "$step" in
        seed|incompatible|restore) build=stable ;;
        *) build=candidate ;;
    esac
    echo "$build $step"
    YAKKER_ROLLBACK_STEP=$step "$work/$build.test" -test.run '^TestLibraryRollback$' -test.v |
        grep -F -- '--- PASS: TestLibraryRollback '
done
