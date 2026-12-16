#!/usr/bin/env bash
set -eu
src=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$src/../.." && pwd)
core="$repo/build/go-player"
[[ -f "$core/native/lib/libopusenc.a" ]] || "$src/../go-player/build.sh"
work="$repo/build/desktop"
mkdir -p "$work"
# Stage the CLI's package-main adapters without changing the production module.
cp "$src"/*.go "$src"/go.{mod,sum} "$repo/stations.json" "$work/"
cp "$src"/../go-player/{player,output,environment,commands,listen,library}.go "$work/"
cd "$work"
go mod edit -replace=github.com/joega/yakker/tools/go-player=../../tools/go-player
ln -sf "$(go list -m -f '{{.Dir}}' github.com/gen2brain/malgo)/miniaudio.h" miniaudio.h
export CGO_ENABLED=1 CGO_CPPFLAGS="-I$core/native/include -I$core/native/include/opus" CGO_LDFLAGS="-L$core/native/lib"
if [[ ${1:-} == test ]]; then go test -tags "netgo osusergo novulkan" -trimpath .; exit; fi
for ui in ${@:-gio fyne}; do
    case "$ui" in gio|fyne) ;; *) exit 2;; esac
    tags="netgo osusergo novulkan $ui"
    go build -buildvcs=false -trimpath -tags "$tags" -ldflags='-s -w' -o "yakker-$ui" .
done
