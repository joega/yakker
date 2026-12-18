#!/usr/bin/env bash
set -euo pipefail
src=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$src/../.." && pwd)
work="$repo/build/go-player"
mkdir -p "$work"
cd "$work"
fetch() {
    if [[ ! -f $1 ]]; then curl -fLsS --retry 2 "$2" -o "$1.part"; mv "$1.part" "$1"; fi
    printf '%s  %s\n' "$3" "$1" | sha256sum -c -
    if [[ ! -d $4 ]]; then tar xf "$1"; fi
}
fetch opus.tar.gz https://downloads.xiph.org/releases/opus/opus-1.5.2.tar.gz 65c1d2f78b9f2fb20082c38cbe47c951ad5839345876e46941612ee87f9a7ce1 opus-1.5.2
fetch opusenc.tar.gz https://downloads.xiph.org/releases/opus/libopusenc-0.2.1.tar.gz 8298db61a8d3d63e41c1a80705baa8ce9ff3f50452ea7ec1c19a564fe106cbb9 libopusenc-0.2.1
prefix="$work/native"
jobs=${JOBS:-8}
# Keep sqrtf intrinsic on x86-64. Newer glibc hosts otherwise import a
# GLIBC_2.43 symbol even for the archive linked into portable desktop builds.
if [[ ! -f $prefix/lib/libopus.a || ! -f $prefix/lib/.opus-speed-v1 ]]; then
    if [[ -f opus-1.5.2/Makefile ]]; then make -C opus-1.5.2 clean; fi
    (cd opus-1.5.2 && CFLAGS='-O3 -fPIC -fno-math-errno' ./configure --prefix="$prefix" --disable-shared --enable-static --disable-extra-programs --disable-doc && make -j "$jobs" && make install)
    touch "$prefix/lib/.opus-speed-v1"
fi
if [[ ! -f $prefix/lib/libopusenc.a ]]; then
    (cd libopusenc-0.2.1 && PKG_CONFIG_PATH="$prefix/lib/pkgconfig" CFLAGS='-Os -fPIC' ./configure --prefix="$prefix" --disable-shared --enable-static && make -j "$jobs" && make install)
fi
mkdir -p "$work/src/engine"
find "$work/src" -maxdepth 2 -type f -name "*.go" -delete
cp "$src"/engine/*.go "$work/src/engine/"
cp "$src"/*.go "$src"/go.{mod,sum} "$repo/stations.json" "$work/src/"
cd "$work/src"
go mod edit -replace=github.com/joega/yakker=../../..
bash "$src/stage-mp3.sh" "$prefix/include"
export CGO_ENABLED=1 CGO_CFLAGS="-O2 -I$prefix/include -I$prefix/include/opus"
export CGO_LDFLAGS="-L$prefix/lib"
# Include notices inside the single-file distribution. Use exactly the Go modules
# providing packages in this target, including indirect dependencies.
cp "$repo/LICENSE" credits.txt
modules=$(go list -deps -tags 'netgo osusergo' -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' . | sort -u)
{
    printf '\nAAC tables: miniaac 1.0.1 (0BSD); oxideav-aac (MIT, Karpelès Lab Inc.).\n'
    while read -r module version dir; do
        [[ -n "$module" ]] || continue
        printf '\n%s %s\n' "$module" "$version"
        cat "$dir/LICENSE"
        if [[ $module == github.com/gen2brain/malgo ]];then
            sed -n '/^This software is available as a choice/,$p' "$dir/miniaudio.h"
        fi
    done <<< "$modules"
    for lib in opus-1.5.2 libopusenc-0.2.1; do
        printf '\n%s\n' "$lib"
        cat "$work/$lib/COPYING"
    done
} >> credits.txt
go test -tags 'netgo osusergo' ./...
go build -buildvcs=false -trimpath -tags 'netgo osusergo' -ldflags='-s -w' -o "$work/yakker-go" .
