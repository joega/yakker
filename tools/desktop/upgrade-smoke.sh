#!/usr/bin/env bash
# Rehearse replacement at a stable path without touching the user's library.
set -euo pipefail
old=$(realpath "${1:?pass the previous AppImage}")
new=$(realpath "${2:?pass the candidate AppImage}")
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
export HOME="$work" XDG_DATA_HOME="$work/data" XDG_CONFIG_HOME="$work/config" XDG_RUNTIME_DIR="$work"
unset DBUS_SESSION_BUS_ADDRESS APPIMAGE APPDIR
app="$work/Radio Apps/Yakker.AppImage"
entry="$XDG_DATA_HOME/applications/io.github.joega.Yakker.desktop"
icon="$XDG_DATA_HOME/icons/hicolor/scalable/apps/io.github.joega.Yakker.svg"
library="$XDG_DATA_HOME/yakker-go"
mkdir -p "$(dirname "$app")" "$library"
printf '%s\n' '{"buffer":15}' >"$library/desktop.json"
cp "$library/desktop.json" "$work/original"
for image in "$old" "$new" "$old" "$new"; do
    install -m755 "$image" "$app.next"
    mv -f "$app.next" "$app"
    "$app" --appimage-extract-and-run -launcher install
    grep -Fxq "Exec=\"$app\"" "$entry"
    desktop-file-validate "$entry"
    test -s "$icon"
    cmp "$work/original" "$library/desktop.json"
done
"$app" --appimage-extract-and-run -version
"$app" --appimage-extract-and-run -launcher remove
"$app" --appimage-extract-and-run -launcher remove
test ! -e "$entry" && test ! -e "$icon" || exit 1
cmp "$work/original" "$library/desktop.json"
echo "PASS launcher install, replace, roll back, reinstall and remove"
