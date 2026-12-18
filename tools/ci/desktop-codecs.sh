#!/usr/bin/env bash
# Build static libraries for the current Unix runner, never the host Homebrew ABI.
set -euo pipefail
cd "$(dirname "$0")/../.."
work=$PWD/build/native-ci
prefix=$work/codecs
mkdir -p "$prefix" "$work/downloads"
if command -v pkgconf >/dev/null; then export PKG_CONFIG=pkgconf; else export PKG_CONFIG=pkg-config; fi
"$PKG_CONFIG" --version
export PKG_CONFIG_LIBDIR="$prefix/lib/pkgconfig"
unset PKG_CONFIG_PATH
args=()
# The old libopusenc config.guess predates Apple Silicon.
if [[ $(uname -sm) == "Darwin arm64" ]]; then args=(--build=aarch64-apple-darwin); fi
build(){
    local lib=$1 digest=$2 archive="$work/downloads/$1.tar.gz"
    shift 2
    if [[ ! -f $archive ]]; then
        curl -fsSL --retry 3 "https://downloads.xiph.org/releases/opus/$lib.tar.gz" -o "$archive.part"
        mv "$archive.part" "$archive"
    fi
    echo "$digest  $archive" | shasum -a 256 -c -
    local tmp
    tmp=$(mktemp -d "$work/$lib.XXXXXX")
    tar xf "$archive" -C "$tmp" --strip-components=1
    (cd "$tmp" && ./configure ${args[@]+"${args[@]}"} --prefix="$prefix" --disable-shared --enable-static "$@" && make -j4 && make install)
    cp "$tmp/COPYING" "$prefix/$lib.COPYING"
    rm -rf "$tmp"
}
build opus-1.5.2 65c1d2f78b9f2fb20082c38cbe47c951ad5839345876e46941612ee87f9a7ce1 --disable-extra-programs --disable-doc
build libopusenc-0.2.1 8298db61a8d3d63e41c1a80705baa8ce9ff3f50452ea7ec1c19a564fe106cbb9
test -s "$prefix/lib/libopus.a"
test -s "$prefix/lib/libopusenc.a"
