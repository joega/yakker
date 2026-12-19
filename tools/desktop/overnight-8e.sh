#!/usr/bin/env bash
# Rehearse with --smoke before running the full eight-hour suite.
set -euo pipefail
umask 077
cd "$(dirname "$0")/../.."
root=$PWD
stage=$root/build/8e
unset PYTHONOPTIMIZE
kit=$stage/kit
mkdir -p "$stage"
# Optional locally staged Wine, MinGW and Xvfb tools.
export PATH="$root/build/win-tools/usr/bin:$PATH"
prepare(){
    local old=$1 new=$2 win=$3 tmp
    tmp=$(mktemp -d "$stage/prep.XXXXXX")
    install -m700 "$old" "$tmp/beta2.AppImage"
    install -m700 "$new" "$tmp/beta3.AppImage"
    cp "$win" "$tmp/windows.zip"
    cp tools/ci/tone.mp3 tools/desktop/windows-qa.cmd build/windows/desktop.test.exe "$tmp/"
    (
        cd "$tmp"
        sha256sum -c - <<'SUMS'
bfbb60d1363515becf76ff5125749330190d04bf61cbfbdf0a0acad74a46d089  beta2.AppImage
6ed6d6c7e58b51cdcbb53744ca65635c0045a6107491b872b90b5be49e614983  beta3.AppImage
a2c6ea84f83dd0f875b4b301a2a5a00538d1723ad23ca8467cd8ca1dfa76a833  windows.zip
2aa013c19ad37c0f44db3bc8ad2bb1398b6975138330aa0373fb92038d7c6959  tone.mp3
SUMS
        for n in 2 3; do
            mkdir "linux$n"
            (cd "linux$n" && "../beta$n.AppImage" --appimage-extract >/dev/null)
            cp "linux$n/squashfs-root/usr/bin/yakker-gio" "player$n"
            [[ $(./player"$n" -version) == "Yakker 2.0.0-beta.$n" ]]
        done
        unzip -q windows.zip Yakker.exe Yakker.exe.sha256
        sha256sum -c Yakker.exe.sha256
        sha256sum player2 player3 tone.mp3 Yakker.exe desktop.test.exe windows-qa.cmd >inputs.sha256
    )
    # Only stage the two published players, baseline and test inputs.
    mkdir -p "$kit"
    cp "$tmp"/{player2,player3,tone.mp3,Yakker.exe,desktop.test.exe,windows-qa.cmd,inputs.sha256} "$kit/"
    rm -rf -- "$tmp"
}
seconds=28800
drop=900
duration=8h
case ${1:-} in
    --prepare)
        [[ $# == 4 ]] || exit 2
        for src in shell_windows_test.go soak_fixture_test.go; do
            cmp "tools/desktop/$src" "build/windows/$src"
        done
        prepare "$2" "$3" "$4"
        exit 0;;
    --smoke) seconds=80; drop=25; duration=1m; out=$(mktemp -d "$stage/smoke.XXXXXX");;
    "") out="$stage/overnight-$(TZ=America/New_York date +%F)"
        mkdir "$out" || { echo "Check existing run in $out" >&2; exit 1; };;
    *) echo "Expected --prepare OLD_APPIMAGE NEW_APPIMAGE WINDOWS_ZIP, --smoke or no arguments" >&2; exit 2;;
esac
echo "Results in $out"
date -Is >"$out/start"
trap 'rc=$?; date -Is >"$out/end"; echo "$rc" >"$out/exit"' EXIT
cp -R "$kit" "$out/kit"
cd "$out/kit"
sha256sum -c inputs.sha256
cd "$root"
linux_run(){
    tools/desktop/compositor.sh sway python3 -Bu tools/desktop/endurance.py \
        "$out/kit/player$1" "$out/kit/tone.mp3" --seconds "$seconds" --drop "$drop" --history disk --split
}
wine_run(){
    cd "$out/kit"
    export HOME="$out/home" WINEPREFIX="$out/prefix" WINEDEBUG=-all WINEDLLOVERRIDES="mscoree,mshtml="
    export LIBGL_ALWAYS_SOFTWARE=1 YAKKER_WINDOWS_SOAK="$duration"
    unset WAYLAND_DISPLAY DISPLAY SWAYSOCK HYPRLAND_INSTANCE_SIGNATURE DBUS_SESSION_BUS_ADDRESS
    export XDG_RUNTIME_DIR="$HOME" XDG_DATA_HOME="$HOME/data" XDG_CONFIG_HOME="$HOME/config" XDG_STATE_HOME="$HOME/state" XDG_CACHE_HOME="$HOME/cache"
    mkdir "$HOME"
    xvfb-run -a wine cmd /c windows-qa.cmd endurance
    grep -q '^--- PASS: TestWindowsEndurance' windows-results.txt
}
run(){
    local name=$1 rc
    shift
    set +e
    (set -e; "$@") >"$out/$name.log" 2>"$out/$name.stderr"
    rc=$?
    echo "$rc" >"$out/$name.exit"
    exit "$rc"
}
run linux-beta2 linux_run 2 & a=$!
run linux-beta3 linux_run 3 & b=$!
run wine-beta3 wine_run & c=$!
rc=0
for pid in "$a" "$b" "$c"; do wait "$pid" || rc=1; done
exit "$rc"
