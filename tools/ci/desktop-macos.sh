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
cp LICENSE "$app/Contents/Resources/LICENSE.txt"
cp assets/README.md "$app/Contents/Resources/station-artwork.md"
python3 - "$app" "$version" <<'PY'
import pathlib, plistlib, sys
with (pathlib.Path(sys.argv[1]) / "Contents/Info.plist").open("wb") as f:
    plistlib.dump(dict(CFBundleExecutable="Yakker", CFBundleName="Yakker",
                       CFBundleIdentifier="io.github.joega.Yakker", CFBundlePackageType="APPL",
                       CFBundleShortVersionString=sys.argv[2].split("-")[0],
                       CFBundleVersion="8", NSHighResolutionCapable=True), f)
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
binary=$unpacked/Yakker.app/Contents/MacOS/Yakker
[[ $("$binary" -version) == "Yakker $version" ]]
export YAKKER_MAC_EXE="$binary" YAKKER_MAC_DIALOG_QA=1
go test -count=1 -timeout 6m -v ./internal/recording
(cd tools/go-player && go test -count=1 -timeout 6m -v -tags "$tags" ./engine)
(cd "$stage" && go test -race -count=1 -timeout 6m -v -tags "$tags" .) | tee "$out/logs/desktop.txt"
for test in TestMacGUITransport TestMacWindowOwnership TestMacBackgroundPolicy TestMacRecordingAlerts TestMacMediaCommands TestMacNowPlayingUpdates TestDesktopRadio TestListeningRestart TestListeningInvalidFile TestListeningLegacyAndBounds TestListeningCustomStation TestMacDialogPaths TestMacDialogCancellation TestMacPackagedSession TestDesktopScheduledRecovery TestDesktopLibraryRoundTrip; do
    grep -Fq -- "--- PASS: $test " "$out/logs/desktop.txt" || { echo "Required Mac test did not pass: $test" >&2; exit 1; }
done
baseline=()
if [[ -d build/baseline-6d ]]; then
    bash build/baseline-6d/tools/ci/stage-desktop.sh
    old=$out/baseline/Yakker.app
    mkdir -p "$out/baseline"
    ditto "$app" "$old"
    /usr/libexec/PlistBuddy -c 'Set :CFBundleVersion 8' "$old/Contents/Info.plist"
    (cd build/baseline-6d/build/native-desktop && go build -tags "$tags" -trimpath -buildvcs=false \
        -ldflags="-s -w -X gioui.org/app.ID=io.github.joega.Yakker" -o "$old/Contents/MacOS/Yakker" .)
    codesign --force --sign - --timestamp=none "$old"
    baseline=("$old/Contents/MacOS/Yakker")
fi
python3 tools/ci/desktop-smoke.py "$binary" "${baseline[@]}"
python3 tools/ci/mac-background.py "$binary"
