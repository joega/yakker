#!/usr/bin/env bash
# Called only by package.py under the private compositor.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
export OMARCHY_PATH=${OMARCHY_PATH:-/usr/share/omarchy}
export QT_QPA_PLATFORM=wayland QT_QUICK_BACKEND=software
base=$(mktemp -d "$XDG_RUNTIME_DIR/legacy widget.XXXXXX")
for item in "$OMARCHY_PATH"/shell/*; do
    [[ ${item##*/} == shell.qml ]] || ln -s "$item" "$base/"
done
mkdir -p "$XDG_STATE_HOME/omarchy/current/theme"
cp "$OMARCHY_PATH/themes/tokyo-night/colors.toml" "$XDG_STATE_HOME/omarchy/current/theme/"
cp "$here/check.qml" "$base/shell.qml"
cp -r "$1" "$base/plugin"
omarchy plugin validate "$base/plugin"
printf '%s\n' '{"action":"status"}' | timeout 5 "$base/plugin/yakker-controller" > "$base/status"
jq -es 'first | .version == "1.12.0" and .state == "stopped" and (.stations | length) == 37' "$base/status"
timeout 30 quickshell --no-color -p "$base" >"$base/log" 2>&1 || { cat "$base/log"; exit 1; }
if ! grep HANDOFF_PASS "$base/log" || grep -E '(WARN|ERROR).*plugin/|TypeError|ReferenceError' "$base/log"; then
    cat "$base/log"
    exit 1
fi
diff -r "$1" "$base/plugin"
test -x "$XDG_CONFIG_HOME/omarchy/plugins/io.github.joega.yakker-gio/yakker-controller"
prefs=$XDG_DATA_HOME/yakker-go/desktop.json
test "$(stat -c %a "$prefs")" = 600
jq -e '.Listening == {"Station":"wzgc-fm","Volume":41,"Muted":true} and .Favorites == {"wbz-fm":true} and .Buffer == -1 and .Quiet and .AnnounceStarts' "$prefs"
cp "$prefs" "$base/original.json"
rc=0
bash "$base/plugin/import-listening.sh" </dev/null || rc=$?
test "$rc" = 3
cmp "$base/original.json" "$prefs"
export XDG_DATA_HOME="$base/new data"
invalid='{"volume":101,"muted":false,"station":"wbz-fm","favorites":[],"notifications":true,"starts":false,"buffer":30}'
if bash "$base/plugin/import-listening.sh" <<<"$invalid"; then exit 1; fi
test ! -e "$XDG_DATA_HOME/yakker-go/desktop.json"
ln -s "$base/original.json" "$XDG_DATA_HOME/yakker-go/desktop.json"
rc=0
bash "$base/plugin/import-listening.sh" </dev/null || rc=$?
test "$rc" = 3
cmp "$base/original.json" "$prefs"
