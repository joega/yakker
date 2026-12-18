#!/usr/bin/env bash
# Run from a staged checkout after tools/desktop/build.sh gio. No network
# streams or desktop session required. Keep one log per revision.
set -euo pipefail
repo=$(cd "$(dirname "$0")/../.." && pwd)
# Optional alternate staged tree for comparing against a previous release.
cd "${1:-$repo}"
core="$repo/build/go-player/native"
test -r "$core/lib/libopus.a" && test -r build/desktop/go.mod || {
    echo "Build the desktop first" >&2
    exit 1
}
export CGO_CPPFLAGS="-I$core/include -I$core/include/opus"
export CGO_LDFLAGS="-L$core/lib"
export CGO_CFLAGS="-O2 -g -fno-math-errno"
if [[ ${YAKKER_BASELINE_FLAGS:-0} != 1 ]]; then
    export CGO_CFLAGS="$CGO_CFLAGS -ffunction-sections -fdata-sections"
    export CGO_LDFLAGS="$CGO_LDFLAGS -Wl,--gc-sections"
fi
common=(-p 1 -count "${COUNT:-3}" -run '^$' -benchmem)
go test "${common[@]}" -bench 'Benchmark(LibrarySnapshot|PlaybackStatus|IncrementalStatus)' ./internal/recording ./internal/radio
cd build/desktop
go test "${common[@]}" -trimpath -tags 'netgo osusergo novulkan gio' \
    -bench 'Benchmark(RecordingRows|FullWaveform|RenderLive|Freeze120)' . github.com/joega/yakker/tools/go-player/engine
