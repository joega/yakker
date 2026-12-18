#!/usr/bin/env bash
# Cross-compile from Linux. Share only verified source archives with Linux.
set -euo pipefail
repo=$(cd "$(dirname "$0")/../.." && pwd)
work="$repo/build/windows"
prefix="$work/native"
mkdir -p "$work" "$repo/build/go-player"
cd "$work"
target=x86_64-w64-mingw32
export CC="$target-gcc"
export PKG_CONFIG_LIBDIR="$prefix/lib/pkgconfig"
build() {
    local archive="$repo/build/go-player/$1.tar.gz" name=$2 hash=$3
    shift 3
    if [[ ! -f $archive ]]; then
        curl -fsSL --retry 2 "https://downloads.xiph.org/releases/opus/$name.tar.gz" -o "$archive.win-part"
        mv "$archive.win-part" "$archive"
    fi
    echo "$hash  $archive" | sha256sum -c -
    local dir
    dir=$(mktemp -d "$work/$name.XXXXXX")
    tar xf "$archive" -C "$dir" --strip-components=1
    (cd "$dir" && CFLAGS="-O2 -fno-math-errno" ./configure --host="$target" --prefix="$prefix" --disable-shared --enable-static "$@" && make -j "${JOBS:-8}" && make install)
    cp "$dir/COPYING" "$prefix/$name.COPYING"
    rm -rf "$dir"
}
build opus opus-1.5.2 65c1d2f78b9f2fb20082c38cbe47c951ad5839345876e46941612ee87f9a7ce1 --disable-extra-programs --disable-doc
build opusenc libopusenc-0.2.1 8298db61a8d3d63e41c1a80705baa8ce9ff3f50452ea7ec1c19a564fe106cbb9
