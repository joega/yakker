#!/usr/bin/env bash
# Linux host. Compile portable Go boundaries and inspect the real native
# GUI dependency graphs without claiming that cgo was linked for other OSes.
set -euo pipefail
repo=$(cd "$(dirname "$0")/../.." && pwd)
cd "$repo"
tools/desktop/build.sh gio-test gio-portable
work="$repo/build/desktop"
tmp=$(mktemp -d "$work/portability.XXXXXXXX")
trap 'rm -rf -- "$tmp"' EXIT
tags="netgo osusergo novulkan gio"
export CGO_CPPFLAGS="-I$repo/build/go-player/native/include -I$repo/build/go-player/native/include/opus"
export CGO_LDFLAGS="-L$repo/build/go-player/native/lib"
(cd "$work" && go test -tags "$tags yakker_portable" -count=1 .)
for os in darwin windows; do
    rewind=unix
    if [[ $os == windows ]]; then rewind=windows; fi
    for arch in amd64 arm64; do
        (
            export GOOS="$os" GOARCH="$arch" CGO_ENABLED=0
            go build ./internal/recording ./internal/updatestate
            go test -c -o "$tmp/recording.test" ./internal/recording
            go vet ./internal/recording
            cd "$repo/tools/go-player"
            go test -c -o "$tmp/signals.test" host_signals.go
            cd engine
            go test -c -o "$tmp/rewind.test" "rewindfile_$rewind.go" rewindfile_test.go
            cd "$work"
            CGO_ENABLED=1 go list -deps -tags "$tags" . > "$tmp/deps"
            if grep -Eq '^(github.com/godbus/dbus|github.com/BurntSushi/toml)(/|$)' "$tmp/deps"; then
                echo "Linux desktop dependency in $os/$arch" >&2
                exit 1
            fi
            grep -Fxq 'github.com/joega/yakker/tools/go-player/engine' "$tmp/deps"
            echo "$os/$arch passed Go compile checks and Gio dependency selection"
        )
    done
done
