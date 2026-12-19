#!/usr/bin/env bash
set -eu
src=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$src/../.." && pwd)
core="$repo/build/go-player"
[[ -f "$core/native/lib/libopusenc.a" && -f "$core/native/lib/.opus-speed-v1" ]] || "$src/../go-player/build.sh"
work="$repo/build/desktop"
mkdir -p "$work"
# Stage the CLI's package-main adapters without changing the production module.
cp "$src"/*.go "$src"/VERSION "$src"/go.{mod,sum} "$src"/yakker.{svg,desktop} "$repo/stations.json" "$work/"
cp "$src"/../go-player/{player,output,environment,commands,listen,library}.go "$src"/../go-player/host_*.go "$work/"
cd "$work"
go mod edit -replace=github.com/joega/yakker/tools/go-player=../../tools/go-player
bash "$src/../go-player/stage-mp3.sh" "$core/native/include"
export CGO_ENABLED=1 CGO_CPPFLAGS="-I$core/native/include -I$core/native/include/opus" CGO_LDFLAGS="-L$core/native/lib"
if [[ ${1:-} == test ]]; then go test -tags "netgo osusergo novulkan" -trimpath .; exit; fi
if [[ $# == 0 ]]; then set -- gio fyne; fi
base_ldflags=$CGO_LDFLAGS
for ui in "$@"; do
    export CGO_LDFLAGS="$base_ldflags"
    testUI=false
    portable=false
    if [[ $ui == gio-portable ]]; then portable=true; ui=gio; fi
    if [[ $ui == gio-test ]]; then testUI=true; ui=gio; fi
    case "$ui" in gio|fyne) ;; *) exit 2;; esac
    tags="netgo osusergo novulkan $ui"
    if $portable; then tags+=" yakker_portable"; fi
    if [[ $ui == gio ]]; then
        # Avoid new glibc sqrtf errno wrappers on newer x86-64 build hosts.
        export CGO_CFLAGS="-O2 -g -fno-math-errno"
        # Keep Go inlining. Let the Linux linker discard unused C wrappers
        # and miniaudio subsystems at function granularity.
        if [[ $(go env GOOS) == linux ]]; then
            export CGO_CFLAGS="$CGO_CFLAGS -ffunction-sections -fdata-sections"
            export CGO_LDFLAGS="$base_ldflags -Wl,--gc-sections"
        fi
        go run "$src/thumbnails/main.go" "$repo"
        go mod edit -dropreplace=gioui.org
        go mod download gioui.org
        if [[ $(go env GOOS) == linux ]]; then
            go run "$src/appicon/main.go" -linux yakker.svg .
            module=$(go list -m -f '{{.Dir}}' gioui.org)
            [[ -n "$module" && -f "$module/app/os_wayland.go" ]] || exit 1
            mkdir -p gio
            cp -Rf "$module/." gio/
            chmod -R u+w gio
            python3 "$src/wayland.py" "$module"
            go mod edit -replace=gioui.org=./gio
        fi
    fi
    if $testUI; then go test -trimpath -tags "$tags" .; continue; fi
    flags="-s -w"
    if [[ $ui == gio ]]; then flags+=" -X gioui.org/app.ID=io.github.joega.Yakker"; fi
    if $portable; then ui=gio-portable; fi
    go build -buildvcs=false -trimpath -tags "$tags" -ldflags="$flags" -o "yakker-$ui" .
done
