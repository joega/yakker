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
version=2.0.0-rc.5+phase5g
python3 "$src/windows-icon.py" "$src/yakker.svg" yakker.ico
sed "s/YAKKER_VERSION/\"$version\"/g" "$src/windows.rc" > yakker.rc
x86_64-w64-mingw32-windres -O coff yakker.rc yakker_windows_amd64.syso
flags="-s -w -H=windowsgui -X main.desktopVersion=$version -X gioui.org/app.ID=io.github.joega.Yakker"
go build -buildvcs=false -trimpath -tags "$tags" -ldflags="$flags" -o Yakker.exe .
x86_64-w64-mingw32-objdump -p Yakker.exe | grep 'DLL Name:'
sha256sum Yakker.exe > Yakker.exe.sha256
if [[ ${1:-} == test ]]; then
    go test -c -trimpath -tags "$tags" -o desktop.test.exe .
    (cd "$repo" && CGO_ENABLED=0 go test -c -trimpath -o "$work/recording.test.exe" ./internal/recording)
    (cd "$player" && go test -c -trimpath -tags "$tags" -o "$work/engine.test.exe" ./engine)
fi
if [[ ${1:-} == package ]]; then
    runtime=${MINGW_NOTICE:-$(dirname "$(command -v "$CC")")/../share/licenses/mingw-w64-crt/COPYING.MinGW-w64-runtime.txt}
    cp "$runtime" MinGW-runtime.txt
    cp "$repo/LICENSE" LICENSE.txt
    cp "$repo/assets/README.md" station-artwork.md
    bash "$src/notices.sh" "$prefix" > THIRD-PARTY.txt
    archive="Yakker-$version-windows-x64.zip"
    zip -q -9 -FS "$archive" Yakker.exe Yakker.exe.sha256 LICENSE.txt THIRD-PARTY.txt station-artwork.md MinGW-runtime.txt
    sha256sum "$archive" > "$archive.sha256"
fi
