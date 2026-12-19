#!/usr/bin/env bash
# Use a clean checkout. Never reuse staged Go sources or upload stale packages.
set -euo pipefail
cd "$(dirname "$0")/../.."
root=$PWD
out=$root/build/native-ci
version=$(cat tools/desktop/VERSION)
[[ $version =~ ^2\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-(beta|rc)\.[1-9][0-9]*)?$ ]] ||
    { echo 'Invalid desktop version' >&2; exit 1; }
if [[ ${GITHUB_REF_TYPE:-} == tag && ${GITHUB_REF_NAME:-} != "v$version" ]]; then
    echo 'Desktop version does not match release tag' >&2
    exit 1
fi
for dir in build/desktop build/go-player "$out"; do
    [[ ! -e $dir && ! -L $dir ]] || { echo "Run Linux CI in a clean checkout without $dir" >&2; exit 1; }
done

mkdir -p "$out/logs"
exec > >(tee "$out/logs/linux.log") 2>&1
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
# Do not contact the login desktop or read a developer's Yakker settings.
unset DBUS_SESSION_BUS_ADDRESS DISPLAY WAYLAND_DISPLAY
export XDG_CONFIG_HOME="$tmp/config" XDG_STATE_HOME="$tmp/state" XDG_DATA_HOME="$tmp/data"
export XDG_RUNTIME_DIR="$tmp/runtime"
mkdir -m700 "$XDG_RUNTIME_DIR"
python3 -B tools/desktop/omarchy/test_stage.py
bash tools/go-player/build.sh
# Builds and tests Gio, checks the glibc floor, installs and rolls back the
# extracted widget and exercises launcher registration without a FUSE mount.
bash tools/desktop/appimage.sh
image=$root/build/desktop/Yakker-x86_64.AppImage
(cd build/desktop && sha256sum -c Yakker-x86_64.AppImage.sha256)
(cd "$tmp" && "$image" --appimage-extract >/dev/null)
widget=$tmp/squashfs-root/usr/share/omarchy/plugins/io.github.joega.yakker-gio
jq -e --arg v "$version" '.id == "io.github.joega.yakker-gio" and .version == $v' "$widget/manifest.json"
cmp "$widget/yakker-controller" "$tmp/squashfs-root/AppRun"

native=$root/build/go-player/native
export CGO_ENABLED=1 CGO_CPPFLAGS="-I$native/include -I$native/include/opus" CGO_LDFLAGS="-L$native/lib"
(cd build/go-player/src && go test -race -count=1 -tags 'netgo osusergo' ./engine)
export YAKKER_MP3="$root/tools/ci/tone.mp3" YAKKER_TEST_BUS=1
export YAKKER_LINUX_QA_EXE="$tmp/squashfs-root/usr/bin/yakker-gio"
(cd build/desktop && dbus-run-session --config-file="$root/tools/desktop/test-bus.conf" -- \
    go test -race -count=1 -timeout 8m -tags 'netgo osusergo novulkan gio' -v .) | tee "$out/logs/desktop.txt"
bash tools/ci/check-live-controls.sh "$out/logs/desktop.txt"
if [[ ${YAKKER_MEASURE_VISIBLE:-0} == 1 ]]; then
    (cd build/desktop && go test -count=1 -timeout 6m -tags "netgo osusergo novulkan gio fullrewind" -v -run '^TestRetroFullBuffer$' .) | tee "$out/logs/fullrewind.txt"
    grep -qF -- '--- PASS: TestRetroFullBuffer ' "$out/logs/fullrewind.txt"
fi
# A missing fixture or session bus can silently skip integration tests.
for test in TestLinuxHiddenSchedule TestDesktopScheduledRecovery TestDesktopLibraryRoundTrip \
            TestPrivatePortal TestLinuxNoticeWire TestLinuxTray TestCaptureDialogsAtMinimumSize \
            TestWidgetLibraryLegacyExport TestWidgetLiveActions TestLinuxGUITransport TestLoginOwnership; do
    grep -Fq -- "--- PASS: $test " "$out/logs/desktop.txt" || { echo "Missing pass for $test"; exit 1; }
done

name="Yakker-$version-linux-x86_64.AppImage"
mkdir "$out/artifacts"
cd "$out/artifacts"
install -m755 "$image" "$name"
sha256sum "$name" > "$name.sha256"
sha256sum -c "$name.sha256"
