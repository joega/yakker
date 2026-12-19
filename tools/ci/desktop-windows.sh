#!/usr/bin/env bash
# Native Windows build on MSYS2 UCRT64. Go and Python are Windows programs,
# so give them drive-letter paths for flags and exported test inputs.
set -euo pipefail
cd "$(dirname "$0")/../.."
root=$PWD
out=$root/build/native-ci
stage=$root/build/native-desktop
prefix=$root/build/windows/native
desktop=$root/tools/desktop
[[ ${MSYSTEM:-} == UCRT64 && $(go env GOHOSTOS) == windows && $(go env GOHOSTARCH) == amd64 ]] || {
    echo "Run on Windows amd64 in the MSYS2 UCRT64 shell" >&2
    exit 1
}
mkdir -p "$out"/{logs,artifacts,unpacked}
exec > >(tee "$out/logs/windows.log") 2>&1
go version
gcc --version
bash tools/ci/stage-desktop.sh
# The same SHA-256 pinned Opus and libopusenc archives as the Linux-hosted
# cross build. MSYS2's UCRT64 GCC targets x86_64-w64-mingw32 natively.
bash tools/go-player/windows-codecs.sh
export CGO_ENABLED=1 CC=gcc
inc=$(cygpath -am "$stage/include")
native=$(cygpath -am "$prefix")
export CGO_CPPFLAGS="-I$inc -I$native/include -I$native/include/opus"
export CGO_LDFLAGS="-L$native/lib -static"
YAKKER_MP3=$(cygpath -aw "$out/tone.mp3")
export YAKKER_MP3
tags='gio netgo osusergo novulkan'
version=$(cat "$stage/VERSION")
name=Yakker-$version-windows-x64.zip
(
    cd "$stage"
    python "$desktop/windows-icon.py" yakker.svg yakker.ico
    sed "s/YAKKER_VERSION/\"$version\"/g" "$desktop/windows.rc" >yakker.rc
    windres -O coff yakker.rc yakker_windows_amd64.syso
    go build -trimpath -buildvcs=false -tags "$tags" \
        -ldflags="-s -w -H=windowsgui -X gioui.org/app.ID=io.github.joega.Yakker" \
        -o Yakker.exe .
    objdump -p Yakker.exe | grep 'DLL Name:' | tee "$out/logs/imports.txt"
    if grep -Ei 'DLL Name: (lib|msys-|cyg|opus|ffmpeg|mpv)' "$out/logs/imports.txt"; then
        echo 'Unexpected external runtime dependency' >&2
        exit 1
    fi
    cp "$root/LICENSE" LICENSE.txt
    cp "$root/assets/README.md" station-artwork.md
    cp /ucrt64/share/licenses/crt/COPYING.MinGW-w64-runtime.txt MinGW-runtime.txt
    bash "$desktop/notices.sh" "$prefix" > THIRD-PARTY.txt
    sha256sum Yakker.exe > Yakker.exe.sha256
    zip -q -9 -FS "$out/artifacts/$name" Yakker.exe Yakker.exe.sha256 LICENSE.txt \
        THIRD-PARTY.txt station-artwork.md MinGW-runtime.txt
)
(cd "$out/artifacts" && sha256sum "$name" > "$name.sha256")
unzip -oq "$out/artifacts/$name" -d "$out/unpacked"
(cd "$out/unpacked" && sha256sum -c Yakker.exe.sha256)
python - "$version" <<'PY'
import subprocess, sys
data = subprocess.check_output(["build/native-ci/unpacked/Yakker.exe", "-version"],
                               text=True, timeout=15).strip()
if data != "Yakker " + sys.argv[1]:
    raise SystemExit("Unexpected packaged version: " + data)
print(data)
PY

# Keep loopback, codec, rewind, recording, clip and GUI transport coverage
# mandatory even on hosts without Explorer or accelerated graphics.
# Fail if notification registration regresses on a desktop with Explorer.
YAKKER_TEST_TRAY=$(python -c 'import ctypes; print(int(bool(ctypes.windll.user32.FindWindowW("Shell_TrayWnd", None))), end="")')
export YAKKER_TEST_TRAY
# Only send synthetic keystrokes and operate dialogs on the hosted VM.
# A developer running this script locally keeps control of their desktop.
if [[ ${GITHUB_ACTIONS:-} == true && ${RUNNER_ENVIRONMENT:-} == github-hosted && $YAKKER_TEST_TRAY == 1 ]]; then
    export YAKKER_TEST_KEY_INPUT=1 YAKKER_DIALOG_QA=1 YAKKER_REVEAL_QA=1
else
    echo '::warning::Skipping interactive Windows tests outside an isolated hosted Explorer session.'
fi
go test -count=1 -timeout 6m -v ./internal/recording
(cd tools/go-player && go test -count=1 -timeout 6m -v -tags "$tags" ./engine)
(cd "$stage" && go test -count=1 -timeout 6m -v -tags "$tags" .) | tee "$out/logs/desktop.txt"
bash tools/ci/check-live-controls.sh "$out/logs/desktop.txt"
if [[ ${YAKKER_MEASURE_VISIBLE:-0} == 1 ]]; then
    (cd "$stage" && go test -count=1 -timeout 6m -tags "$tags fullrewind" -v -run '^TestRetroFullBuffer$' .) | tee "$out/logs/fullrewind.txt"
    grep -qF -- '--- PASS: TestRetroFullBuffer ' "$out/logs/fullrewind.txt"
fi
for test in TestWindowsLivePlayer TestWindowsGUITransport \
    TestCaptureDialogsAtMinimumSize TestCaptureRemaining TestScheduleRepeatControls TestSettingsNavigationAndDuration TestIconVariants; do
    grep -F -- "--- PASS: $test " "$out/logs/desktop.txt"
done

# Gio uses D3D_DRIVER_TYPE_HARDWARE. Probe the OS independently so a
# failing application can never be mistaken for a missing display driver.
graphics=$(python - <<'PY'
import ctypes
level = ctypes.c_uint()
hr = ctypes.windll.d3d11.D3D11CreateDevice(None, 1, None, 0, None, 0, 7,
                                            None, ctypes.byref(level), None)
print("ready" if hr >= 0 else f"HRESULT 0x{hr & 0xffffffff:08x}", end="")
PY
)
if [[ $graphics == ready ]]; then
    if [[ ${YAKKER_MEASURE_VISIBLE:-0} == 1 ]] && ! grep -qF -- '--- PASS: TestWindowsTrayShell ' "$out/logs/desktop.txt"; then
        echo "A paired split-player comparison requires Explorer" >&2
        exit 1
    fi
    baseline=()
    if [[ -d build/baseline-2.0 ]] && grep -qF -- '--- PASS: TestWindowsTrayShell ' "$out/logs/desktop.txt"; then
        bash build/baseline-2.0/tools/ci/stage-desktop.sh
        mkdir -p "$out/baseline"
        (
            cd build/baseline-2.0/build/native-desktop
            cp "$stage/yakker.ico" .
            sed "s/YAKKER_VERSION/\"$(cat VERSION)\"/g" ../../tools/desktop/windows.rc >yakker.rc
            windres -O coff yakker.rc yakker_windows_amd64.syso
            go build -trimpath -buildvcs=false -tags "$tags" \
                -ldflags="-s -w -H=windowsgui -X gioui.org/app.ID=io.github.joega.Yakker" \
                -o "$out/baseline/Yakker.exe" .
        )
        baseline=(build/native-ci/baseline/Yakker.exe)
    fi
    python tools/ci/desktop-smoke.py build/native-ci/unpacked/Yakker.exe "${baseline[@]}" | tee "$out/logs/playback.txt"
    if [[ ${YAKKER_MEASURE_VISIBLE:-0} == 1 ]]; then
        python tools/ci/compare-visible.py "$out/logs/playback.txt"

        # Keep the distributable and its staged tree pristine. These sibling
        # directories preserve each module's own relative replacements.
        for role in baseline candidate; do
            src=$stage
            if [[ $role == baseline ]]; then src=$root/build/baseline-2.0/build/native-desktop; fi
            probe=$(mktemp -d "$(dirname "$src")/cpu.XXXXXX")
            cp -R "$src/." "$probe/"
            cp tools/ci/testdata/benchmark_windows.go "$probe/benchmark.go"
            cp tools/desktop/live_performance_test.go "$probe/"
            mkdir -p "$out/cpu/$role"
            (
                cd "$probe"
                go build -trimpath -buildvcs=false -tags "$tags" \
                    -ldflags="-s -w -H=windowsgui -X gioui.org/app.ID=io.github.joega.Yakker" \
                    -o "$out/cpu/$role/Yakker.exe" .
                go test -tags "$tags" -run '^$' -bench '^BenchmarkLiveLayout$' \
                    -cpu 1 -count 4 -benchtime 350ms . | tee "$out/logs/layout-$role.txt"
                grep -q '^BenchmarkLiveLayout/ExpandedCaption' "$out/logs/layout-$role.txt"
            )
        done
        python tools/ci/desktop-smoke.py --windows-profile "$out/cpu/candidate/Yakker.exe" \
            "$out/cpu/baseline/Yakker.exe" | tee "$out/logs/windows-profile.txt"
        python tools/ci/compare-visible.py "$out/logs/windows-profile.txt" --windows-profile
    fi
else
    if [[ ${YAKKER_MEASURE_VISIBLE:-0} == 1 ]]; then
        echo "Cannot compare playback without D3D11 hardware ($graphics)" >&2
        exit 1
    fi
    echo "::warning::No D3D11 hardware device ($graphics). Skipping windowed tests."
fi
if grep -qF -- '--- PASS: TestWindowsTrayShell ' "$out/logs/desktop.txt"; then
    cases=TestWindowsTrayOnly
    if [[ $graphics == ready ]]; then
        cases+='|TestWindowsPlayerShell|TestWindowsScheduledTray'
    fi
    YAKKER_QA_EXE=$(cygpath -aw "$out/unpacked/Yakker.exe")
    export YAKKER_QA_EXE
    export YAKKER_QA_SPLIT=1 YAKKER_QA_GUI_CRASH=1
    if [[ ${YAKKER_MEASURE_VISIBLE:-0} == 1 ]]; then
        reference=$(cygpath -aw "$out/baseline/Yakker.exe")
        (cd "$stage" && YAKKER_QA_EXE="$reference" go test -count=1 -timeout 5m -v -tags "$tags" -run "^($cases)$" .) | tee "$out/logs/shell-baseline.txt"
        for test in ${cases//|/ }; do grep -qF -- "--- PASS: $test " "$out/logs/shell-baseline.txt"; done
    fi
    (cd "$stage" && go test -count=1 -timeout 5m -v -tags "$tags" -run "^($cases)$" .) | tee "$out/logs/shell.txt"
    for test in ${cases//|/ }; do grep -F -- "--- PASS: $test " "$out/logs/shell.txt"; done
elif grep -qF -- '--- SKIP: TestWindowsTrayShell ' "$out/logs/desktop.txt"; then
    echo '::warning::No Windows notification area. Skipping tray integration tests.'
else
    echo 'Windows tray capability check missing' >&2
    exit 1
fi

if [[ ${YAKKER_DESKTOP_SOAK:-} == 1 ]]; then
    [[ $graphics == ready && -n ${YAKKER_QA_EXE:-} ]] || { echo "Endurance requires D3D11 and Explorer"; exit 1; }
    (cd "$stage" && YAKKER_WINDOWS_SOAK=35m go test -count=1 -timeout 40m -v -tags "$tags" -run '^TestWindowsEndurance$' .) | tee "$out/logs/endurance.txt"
    grep -F -- '--- PASS: TestWindowsEndurance ' "$out/logs/endurance.txt"
fi
