#!/usr/bin/env bash
# Run from the project checkout. The named run directory prevents duplicate
# starts, including after a reboot. Keep it intact for diagnosis on failure.
set -euo pipefail
cd "$(dirname "$0")/../.."
root=$PWD
stage=$root/build/desktop/5h
baseline=$root/build/desktop/5g/Yakker-phase5g-linux-x86_64
player=$stage/player
kit=Yakker-phase5g-windows-x64-tests.zip
tone=$root/build/go-player/tone.mp3
export PATH="$root/build/win-tools/usr/bin:$PATH"
seconds=28800
drop=900
duration=8h
out=$stage/overnight-2026-12-18
case ${1:-} in
    --smoke) seconds=70; drop=25; duration=1m; out=$(mktemp -d "$stage/rehearsal.XXXXXX");;
    "") test -x "$baseline" && test -x "$player" && test -s "$tone" || exit 1
        mkdir "$out" || { echo "Check existing run in $out" >&2; exit 1; };;
    *) echo "Expected --smoke or no arguments" >&2; exit 2;;
esac
echo "Results in $out"
date -Is >"$out/start"
trap 'echo $? >"$out/exit"' EXIT
sha256sum "$baseline" "$player" "$tone" >"$out/inputs.sha256"
linux_run(){
    tools/desktop/compositor.sh sway python3 -Bu tools/desktop/endurance.py "$1" "$tone" \
        --seconds "$seconds" --drop "$drop" --history disk --split
}
windows_run(){
    cd "$root/build/windows" || return 1
    sha256sum -c "$kit.sha256" || return 1
    unzip -q "$kit" -d "$out/kit" || return 1
    cd "$out/kit" || return 1
    sha256sum -c QA-SHA256.txt || return 1
    export HOME="$out/home" WINEPREFIX="$out/prefix" WINEDEBUG=-all WINEDLLOVERRIDES="mscoree,mshtml="
    export WAYLAND_DISPLAY= LIBGL_ALWAYS_SOFTWARE=1 YAKKER_WINDOWS_SOAK="$duration"
    mkdir -p "$HOME" || return 1
    xvfb-run -a wine cmd /c windows-qa.cmd endurance || return 1
    grep -q '^--- PASS: TestWindowsEndurance' windows-results.txt
}
run(){
    local name=$1 rc=0
    shift
    "$@" >"$out/$name.log" 2>"$out/$name.stderr" || rc=$?
    echo "$rc" >"$out/$name.exit"
    return "$rc"
}
run linux-5g linux_run "$baseline" & a=$!
run linux-5h linux_run "$player" & b=$!
run wine-5g windows_run & c=$!
rc=0
for pid in "$a" "$b" "$c"; do wait "$pid" || rc=1; done
date -Is >"$out/end"
exit "$rc"
