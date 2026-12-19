#!/usr/bin/env bash
# Run a command under an isolated Wayland server. Never reconfigure the login desktop.
set -euo pipefail
if [[ ${1:-} == gnome || ${1:-} == plasma ]];then
    # Give full shells their normal library paths but no writable login
    # filesystem, system bus, physical input devices or seat.
    overlay=()
    if [[ ${YAKKER_QA_PREFIX:-/usr} != /usr ]];then
        overlay=(--overlay-src /usr/lib --overlay-src "$YAKKER_QA_PREFIX/lib" --ro-overlay /usr/lib)
    fi
    exec bwrap --die-with-parent --unshare-pid --ro-bind / / --dev /dev \
        --dev-bind /dev/dri /dev/dri --proc /proc --tmpfs /run --tmpfs /tmp \
        "${overlay[@]}" -- dbus-run-session --config-file="$(dirname "$0")/test-bus.conf" -- bash "$0" --private "$@"
fi
if [[ ${1:-} == hyprland ]];then
    # Aquamarine needs a parent output. Keep the server and client on
    # separate private buses, with no connection to the user's display.
    shift
    exec bash "$0" kwin bash -c 'exec bash "$0" --nested "$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY" "$@"' "$0" "$@"
fi
if [[ ${1:-} == --nested ]];then
    export YAKKER_PARENT_DISPLAY=$2
    shift 2
    exec dbus-run-session --config-file="$(dirname "$0")/test-bus.conf" -- bash "$0" --private hyprland "$@"
fi
if [[ ${1:-} != --private ]];then
    exec dbus-run-session --config-file="$(dirname "$0")/test-bus.conf" -- bash "$0" --private "$@"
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
# A long unattended benchmark crosses KDE's idle-lock timeout. Configure
# only the freshly created test home. Explicit lock tests still work.
if [[ $desktop == kwin || $desktop == plasma ]]; then
    mkdir -p "$XDG_CONFIG_HOME"
    printf '[Daemon]\nAutolock=false\n' >"$XDG_CONFIG_HOME/kscreenlockerrc"
fi
case "$desktop" in
    gnome|plasma)
        export DBUS_SYSTEM_BUS_ADDRESS="$DBUS_SESSION_BUS_ADDRESS" GIO_USE_VFS=local
        export PATH="$prefix/bin:$PATH" XDG_DATA_DIRS="$prefix/share:/usr/share"
        envs=("LD_LIBRARY_PATH=/usr/lib:/usr/lib/mutter-51:/usr/lib/gnome-shell")
        if [[ $desktop == gnome ]];then
            export XDG_CURRENT_DESKTOP=GNOME GNOME_SHELL_DATADIR="$prefix/share/gnome-shell"
            export GI_TYPELIB_PATH="/usr/lib/gjs/girepository-1.0:/usr/lib/mutter-51:/usr/lib/gnome-shell:/usr/lib/gnome-shell/girepository-1.0"
            cmd=(env "${envs[@]}" gnome-shell --headless --no-x11 --virtual-monitor 1366x920 --wayland-display wayland-1)
        else
            export XDG_CURRENT_DESKTOP=KDE KDE_FULL_SESSION=true KDE_SESSION_VERSION=6 QT_QPA_PLATFORM=wayland
            cmd=(kwin_wayland --virtual --width 1366 --height 920 --socket wayland-1)
        fi;;
    mutter)
        export XDG_CURRENT_DESKTOP=GNOME
        cmd=(env "${envs[@]}" "$prefix/bin/mutter" --headless --no-x11 --virtual-monitor 1280x900 --wayland-display wayland-1)
        if [[ $prefix != /usr ]];then cmd+=(--mutter-plugin "$prefix/lib/mutter-51/plugins/libdefault.so");fi;;
    kwin)
        export XDG_CURRENT_DESKTOP=KDE
        # Keep virtual KWin off the host login manager. Its screen locker
        # can otherwise cover the test window when the host session locks.
        cmd=(env "DBUS_SYSTEM_BUS_ADDRESS=$DBUS_SESSION_BUS_ADDRESS" "${envs[@]}" "$prefix/bin/kwin_wayland" --virtual --width 1280 --height 900 --socket wayland-1);;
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
        # Keep the historical software-rendered baseline unless a benchmark
        # explicitly selects a render node. Never acquire the physical seat.
        renderer=(WLR_RENDERER=pixman)
        if [[ -n ${YAKKER_SWAY_RENDER_NODE:-} ]]; then
            node=$YAKKER_SWAY_RENDER_NODE
            if [[ ! $node =~ ^/dev/dri/renderD[0-9]+$ || ! -c $node || ! -w $node ]]; then
                echo "Expected a writable DRM render node, got $node" >&2
                exit 2
            fi
            renderer=(WLR_RENDERER=gles2 "WLR_RENDER_DRM_DEVICE=$node")
        fi
        cmd=(env WLR_BACKENDS=headless "${renderer[@]}" sway -c "$work/sway.conf");;
    *) echo "Expected gnome, plasma, mutter, kwin, hyprland or sway" >&2;exit 2;;
esac
"${cmd[@]}" >"$work/compositor.log" 2>&1 &
pid=$!
cleanup(){
    rc=$?
    if [[ -n ${plasma:-} ]];then kill "$plasma" 2>/dev/null || true;fi
    kill "$pid" 2>/dev/null || true
    wait "$pid" || true
    if ((rc));then tail -20 "$work/compositor.log" >&2;echo "$work" >&2;else rm -rf -- "$work";fi
}
trap cleanup EXIT
for i in {1..200};do [[ -S "$work/wayland-1" ]] && break;kill -0 "$pid" || exit 1;sleep .05;done
export WAYLAND_DISPLAY=wayland-1
test -S "$work/$WAYLAND_DISPLAY"
if [[ $desktop == plasma ]];then
    plasmashell --no-respawn -p org.kde.plasma.desktop >>"$work/compositor.log" 2>&1 &
    plasma=$!
    gdbus wait --session --timeout 12 org.kde.plasmashell
elif [[ $desktop == gnome ]];then
    gdbus wait --session --timeout 12 org.gnome.Shell
fi
if [[ $desktop == sway ]];then export SWAYSOCK="$work/sway-ipc.$UID.$pid.sock";fi
"$@"
kill -0 "$pid"
if [[ -n ${plasma:-} ]];then kill -0 "$plasma";fi
