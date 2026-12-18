#!/usr/bin/env bash
# Build Windows x64 Gio from Linux, separately from the Linux release tree.
set -euo pipefail
src=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$src/../.." && pwd)
work="$repo/build/windows"
prefix="$work/native"
player="$repo/tools/go-player"
if [[ ! -f "$prefix/lib/libopusenc.a" || ! -f "$prefix/lib/libopus.a" ]]; then
    "$player/windows-codecs.sh"
fi
mkdir -p "$work"
cd "$work"
find . -maxdepth 1 -type f -name '*.go' -delete
cp "$src"/*.go "$src"/go.{mod,sum} "$repo/stations.json" .
cp "$player"/{player,output,environment,commands,listen,library}.go "$player"/host_*.go .
go mod edit -replace=github.com/joega/yakker/tools/go-player=../../tools/go-player
go run "$src/thumbnails/main.go" "$repo"
bash "$player/stage-mp3.sh" "$prefix/include"
export GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC=x86_64-w64-mingw32-gcc
export CGO_CPPFLAGS="-I$prefix/include -I$prefix/include/opus"
export CGO_LDFLAGS="-L$prefix/lib -static"
tags="netgo osusergo novulkan gio"
flags="-s -w -H=windowsgui -X main.desktopVersion=2.0.0-rc.5+phase5b -X gioui.org/app.ID=io.github.joega.Yakker"
go build -buildvcs=false -trimpath -tags "$tags" -ldflags="$flags" -o Yakker.exe .
x86_64-w64-mingw32-objdump -p Yakker.exe | grep 'DLL Name:'
sha256sum Yakker.exe > Yakker.exe.sha256
if [[ ${1:-} == test ]]; then
    go test -c -trimpath -tags "$tags" -o desktop.test.exe .
    (cd "$player" && go test -c -trimpath -tags "$tags" -o "$work/engine.test.exe" ./engine)
fi
