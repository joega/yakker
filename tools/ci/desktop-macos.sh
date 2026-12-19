#!/usr/bin/env bash
# Build and test on a native Mac of the requested architecture.
set -euo pipefail
cd "$(dirname "$0")/../.."
root=$PWD
arch=${1:?expected Go architecture}
[[ $(go env GOHOSTOS) == darwin && $(go env GOHOSTARCH) == "$arch" ]] || exit 1
case "$arch/$(uname -m)" in
    arm64/arm64) cpu=arm64;;
    amd64/x86_64) cpu=x86_64;;
    *) echo "Wrong runner architecture" >&2; exit 1;;
esac
out=$root/build/native-ci
mkdir -p "$out"/{logs,artifacts}
exec > >(tee "$out/logs/mac.log") 2>&1
go version
sw_vers
xcodebuild -version
bash tools/ci/stage-desktop.sh
bash tools/ci/desktop-codecs.sh
prefix=$out/codecs
stage=$root/build/native-desktop
export CGO_ENABLED=1 YAKKER_MP3="$out/tone.mp3"
export CGO_CPPFLAGS="-I$stage/include -I$prefix/include -I$prefix/include/opus"
export CGO_LDFLAGS="-L$prefix/lib"
tags='gio netgo osusergo novulkan'
version=$(cat "$stage/VERSION")
app=$out/Yakker.app
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
exe=$app/Contents/MacOS/Yakker
(
    cd "$stage"
    go build -tags "$tags" -trimpath -buildvcs=false \
        -ldflags="-s -w -X gioui.org/app.ID=io.github.joega.Yakker" -o "$exe" .
    bash "$root/tools/desktop/notices.sh" "$prefix" > "$app/Contents/Resources/THIRD-PARTY.txt"
)
# Native alerts use the bundle icon, including when the GUI is closed.
iconwork=$(mktemp -d "$out/icon.XXXXXX")
(cd tools/desktop && go test -count=1 ./appicon && go run ./appicon "$stage/yakker.svg" "$iconwork/Yakker.iconset")
iconutil -c icns -o "$app/Contents/Resources/Yakker.icns" "$iconwork/Yakker.iconset"
cp LICENSE "$app/Contents/Resources/LICENSE.txt"
cp assets/README.md "$app/Contents/Resources/station-artwork.md"
python3 - "$app" "$version" <<'PY'
import pathlib, plistlib, sys
with (pathlib.Path(sys.argv[1]) / "Contents/Info.plist").open("wb") as f:
    plistlib.dump(dict(CFBundleExecutable="Yakker", CFBundleName="Yakker", CFBundleIconFile="Yakker.icns",
                       CFBundleIdentifier="io.github.joega.Yakker", CFBundlePackageType="APPL",
                       CFBundleShortVersionString=sys.argv[2].split("-")[0],
                       CFBundleVersion="18", NSHighResolutionCapable=True), f)
PY
plutil -lint "$app/Contents/Info.plist"
[[ $(lipo -archs "$exe") == "$cpu" ]]
otool -L "$exe" | tee "$out/logs/libraries.txt"
awk 'NR > 1 && $1 !~ /^\/(usr\/lib|System\/Library)\// {print "Unexpected library:",$1; exit 1}' "$out/logs/libraries.txt"
codesign --force --sign - --timestamp=none "$app"
name=Yakker-$version-macos-$arch.zip
ditto -c -k --keepParent "$app" "$out/artifacts/$name"
(cd "$out/artifacts" && shasum -a 256 "$name" > "$name.sha256")
unpacked=$(mktemp -d "$out/verify.XXXXXX")
ditto -x -k "$out/artifacts/$name" "$unpacked"
codesign --verify --strict --verbose "$unpacked/Yakker.app"
contents=$unpacked/Yakker.app/Contents
[[ $(plutil -extract CFBundleIconFile raw -o - "$contents/Info.plist") == Yakker.icns ]]
cmp "$app/Contents/Resources/Yakker.icns" "$contents/Resources/Yakker.icns"
iconutil -c iconset -o "$unpacked/Yakker.iconset" "$contents/Resources/Yakker.icns"
for size in 16 32 128 256 512; do
    for scale in '' '@2x'; do
        test -s "$unpacked/Yakker.iconset/icon_${size}x${size}${scale}.png"
    done
done
binary=$contents/MacOS/Yakker
[[ $("$binary" -version) == "Yakker $version" ]]
export YAKKER_MAC_EXE="$binary" YAKKER_MAC_DIALOG_QA=1
go test -count=1 -timeout 6m -v ./internal/recording
(cd tools/go-player && go test -count=1 -timeout 6m -v -tags "$tags" ./engine)
(cd "$stage" && go test -race -count=1 -timeout 6m -v -tags "$tags" .) | tee "$out/logs/desktop.txt"
bash tools/ci/check-live-controls.sh "$out/logs/desktop.txt"
if [[ ${YAKKER_MEASURE_VISIBLE:-0} == 1 ]]; then
    (cd "$stage" && go test -count=1 -timeout 6m -tags "$tags fullrewind" -v -run '^TestRetroFullBuffer$' .) | tee "$out/logs/fullrewind.txt"
    grep -qF -- '--- PASS: TestRetroFullBuffer ' "$out/logs/fullrewind.txt"
fi
for test in TestMacGUITransport TestMacWindowOwnership TestMacBackgroundPolicy TestMacRecordingAlerts TestMacMediaCommands TestMacNowPlayingUpdates TestDesktopRadio TestListeningRestart TestListeningInvalidFile TestListeningLegacyAndBounds TestListeningCustomStation TestMacDialogPaths TestMacDialogCancellation TestMacPackagedSession TestDesktopScheduledRecovery TestDesktopLibraryRoundTrip \
    TestCaptureDialogsAtMinimumSize TestCaptureRemaining TestScheduleRepeatControls TestSettingsNavigationAndDuration TestIconVariants; do
    grep -Fq -- "--- PASS: $test " "$out/logs/desktop.txt" || { echo "Required Mac test did not pass: $test" >&2; exit 1; }
done
# Keep the array nonempty under macOS Bash 3.2 with nounset enabled.
smoke_args=("$binary")
if [[ -d build/baseline-2.0 ]]; then
    bash build/baseline-2.0/tools/ci/stage-desktop.sh
    # 2.0 already reports first submission and supports long phases.
    # Keep the reference source untouched and use the same native codecs.
    old=$out/baseline/Yakker.app
    mkdir -p "$out/baseline"
    ditto "$app" "$old"
    /usr/libexec/PlistBuddy -c 'Set :CFBundleShortVersionString 2.0.0' "$old/Contents/Info.plist"
    (cd build/baseline-2.0/build/native-desktop && go build -tags "$tags" -trimpath -buildvcs=false \
        -ldflags="-s -w -X gioui.org/app.ID=io.github.joega.Yakker" -o "$old/Contents/MacOS/Yakker" .)
    codesign --force --sign - --timestamp=none "$old"
    smoke_args+=("$old/Contents/MacOS/Yakker")
    export YAKKER_BENCH_LONG=1
fi
python3 tools/ci/desktop-smoke.py "${smoke_args[@]}" | tee "$out/logs/playback.txt"
if [[ ${YAKKER_MEASURE_VISIBLE:-0} == 1 ]]; then
    python3 tools/ci/compare-visible.py "$out/logs/playback.txt"
fi
unset YAKKER_BENCH_LONG
if [[ ${YAKKER_MEASURE_VISIBLE:-0} == 1 ]]; then
    python3 tools/ci/mac-background.py "$old/Contents/MacOS/Yakker" | tee "$out/logs/background-baseline.txt"
fi
python3 tools/ci/mac-background.py "$binary" | tee "$out/logs/background.txt"
