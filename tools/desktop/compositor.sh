#!/usr/bin/env bash
# Run a command under an isolated Wayland server. Never reconfigure the login desktop.
set -euo pipefail
if [[ ${1:-} == hyprland ]];then
    # Aquamarine needs a parent output. Keep the server and client on
    # separate private buses, with no connection to the user's display.
    shift
    exec bash "$0" kwin bash -c 'exec bash "$0" --nested "$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY" "$@"' "$0" "$@"
fi
if [[ ${1:-} == --nested ]];then
    export YAKKER_PARENT_DISPLAY=$2
    shift 2
    exec dbus-run-session -- bash "$0" --private hyprland "$@"
fi
if [[ ${1:-} != --private ]];then
    exec dbus-run-session -- bash "$0" --private "$@"
fi
shift
desktop=$1; shift
work=$(mktemp -d)
export XDG_RUNTIME_DIR="$work" HOME="$work" XDG_DATA_HOME="$work/data" XDG_CONFIG_HOME="$work/config" XDG_STATE_HOME="$work/state" XDG_CACHE_HOME="$work/cache"
unset DISPLAY WAYLAND_DISPLAY SWAYSOCK HYPRLAND_INSTANCE_SIGNATURE XDG_SESSION_ID
export GSETTINGS_BACKEND=memory XDG_SESSION_TYPE=wayland
if [[ ${YAKKER_SOFTWARE:-0} == 1 ]];then export LIBGL_ALWAYS_SOFTWARE=1;fi
prefix=${YAKKER_QA_PREFIX:-/usr}
envs=("LD_LIBRARY_PATH=$prefix/lib:$prefix/lib/mutter-51" "XDG_DATA_DIRS=$prefix/share:/usr/share" "QT_PLUGIN_PATH=$prefix/lib/qt6/plugins" "QML_IMPORT_PATH=$prefix/lib/qt6/qml")
case "$desktop" in
    mutter)
        export XDG_CURRENT_DESKTOP=GNOME
        cmd=(env "${envs[@]}" "$prefix/bin/mutter" --headless --no-x11 --virtual-monitor 1280x900 --wayland-display wayland-1)
        if [[ $prefix != /usr ]];then cmd+=(--mutter-plugin "$prefix/lib/mutter-51/plugins/libdefault.so");fi;;
    kwin)
        export XDG_CURRENT_DESKTOP=KDE
        cmd=(env "${envs[@]}" "$prefix/bin/kwin_wayland" --virtual --width 1280 --height 900 --socket wayland-1);;
    hyprland)
        export XDG_CURRENT_DESKTOP=Hyprland
        mkdir -p "$XDG_STATE_HOME/omarchy/current/theme"
        cp /usr/share/omarchy/themes/tokyo-night/colors.toml "$XDG_STATE_HOME/omarchy/current/theme/"
        echo 'hl.monitor({output="",mode="1280x900@60",position="auto",scale=1})' > "$work/test.lua"
        parent=${YAKKER_PARENT_DISPLAY:?missing nested compositor}
        cmd=(env WAYLAND_DISPLAY="$parent" AQ_BACKENDS=wayland HYPRLAND_NO_SD_NOTIFY=1 HYPRLAND_NO_RT=1 Hyprland --config "$work/test.lua");;
    sway)
        export XDG_CURRENT_DESKTOP=sway
        printf '%s\n' 'output * mode 1280x900' 'xwayland disable' 'for_window [title="Yakker.*"] floating enable' > "$work/sway.conf"
        cmd=(env WLR_BACKENDS=headless WLR_RENDERER=pixman sway -c "$work/sway.conf");;
    *) echo "Expected mutter, kwin, hyprland or sway" >&2;exit 2;;
esac
"${cmd[@]}" >"$work/compositor.log" 2>&1 &
pid=$!
cleanup(){
    rc=$?
    kill "$pid" 2>/dev/null || true
    wait "$pid" || true
    if ((rc));then tail -20 "$work/compositor.log" >&2;echo "$work" >&2;else rm -rf -- "$work";fi
}
trap cleanup EXIT
for i in {1..200};do [[ -S "$work/wayland-1" ]] && break;kill -0 "$pid" || exit 1;sleep .05;done
export WAYLAND_DISPLAY=wayland-1
test -S "$work/$WAYLAND_DISPLAY"
if [[ $desktop == sway ]];then export SWAYSOCK="$work/sway-ipc.$UID.$pid.sock";fi
"$@"
