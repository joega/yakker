#!/usr/bin/env bash
# Run from any directory. Optional argument is a real desktop executable.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../../.." && pwd)
if [[ ${1:-} != --isolated ]]; then
    exec bash "$here/../compositor.sh" sway bash "$here/smoke.sh" --isolated "$@"
fi
shift
export OMARCHY_PATH=${OMARCHY_PATH:-/usr/share/omarchy}
export QT_QPA_PLATFORM=wayland QT_QUICK_BACKEND=software
base=$(mktemp -d "$XDG_RUNTIME_DIR/widget.XXXXXX")
for item in "$OMARCHY_PATH"/shell/*; do
    [[ ${item##*/} == shell.qml ]] || ln -s "$item" "$base/"
done
mkdir -p "$XDG_STATE_HOME/omarchy/current/theme"
cp "$OMARCHY_PATH/themes/tokyo-night/colors.toml" "$XDG_STATE_HOME/omarchy/current/theme/"
cp "$here/smoke.qml" "$base/shell.qml"
p="$base/plugin"
python3 "$here/stage.py" "$repo" "$p" io.github.joega.yakker-gio "$(cat "$here/../VERSION")"
if [[ $# == 0 ]]; then
    export YAKKER_WIDGET_FIXTURE=1
    install -m755 "$here/fixture.py" "$p/yakker-controller"
else
    export YAKKER_WIDGET_FIXTURE=0
    install -m755 "$1" "$p/yakker-controller"
fi
# Expose private IDs only in the isolated copy. Use real layer-shell surfaces.
sed -i '/^  id: root$/a\  property alias testButton: button\n  readonly property var testPanel: panelLoader.item' "$p/BarWidget.qml"
sed -i '/^  id: root$/a\  property alias testLibrary: recordingsView\n  property alias testPicker: stationPicker\n  property alias testDesktop: desktopShortcut' "$p/Panel.qml"
timeout 20 quickshell --no-color -p "$base" > "$base/log" 2>&1 || { cat "$base/log"; exit 1; }
if ! grep WIDGET_SMOKE_PASS "$base/log" || grep -E '(WARN|ERROR).*plugin/|TypeError|ReferenceError' "$base/log"; then
    cat "$base/log"
    exit 1
fi
