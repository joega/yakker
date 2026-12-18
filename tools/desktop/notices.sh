#!/usr/bin/env bash
# Run from the staged Go module with the same target environment as go build.
set -euo pipefail
repo=$(cd "$(dirname "$0")/../.." && pwd)
windows_native=${1:-}
modules=$(mktemp)
trap 'rm -f "$modules"' EXIT
go list -deps -tags 'netgo osusergo novulkan gio' -f '{{with .Module}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}' . | sort -u > "$modules"
{
    cat "$(go env GOROOT)/LICENSE"
    while IFS='|' read -r module version dir;do
        case "$module" in ""|github.com/joega/yakker*) continue;; esac
        printf '\n%s %s\n' "$module" "$version"
        if [[ -f "$dir/LICENSE" ]];then cat "$dir/LICENSE";else cat "$dir/COPYING";fi
        case "$module" in
            github.com/gen2brain/malgo) sed -n '/^This software is available as a choice/,$p' "$dir/miniaudio.h";;
            golang.org/x/exp/shiny) cat "$dir/materialdesign/icons/LICENSE";;
            golang.org/x/image) cat "$dir/font/gofont/ttfs/README";;
        esac
    done < "$modules"
    printf '\nAAC tables from miniaac 1.0.1 (0BSD) and oxideav-aac (MIT, Karpelès Lab Inc.).\n'
    for lib in opus-1.5.2 libopusenc-0.2.1;do
        printf '\n%s\n' "$lib"
        if [[ -n ${windows_native:-} ]]; then
            cat "$windows_native/$lib.COPYING"
        else
            cat "$repo/build/go-player/$lib/COPYING"
        fi
    done
}
