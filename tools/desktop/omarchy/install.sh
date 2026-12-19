#!/usr/bin/env bash
# Install only a trusted Yakker build. An AppImage executes during extraction.
set -euo pipefail
umask 077
id=io.github.joega.yakker-gio
config=${XDG_CONFIG_HOME:-$HOME/.config}
[[ $config = /* ]] || exit 2
parent=$config/omarchy/plugins
dest=$parent/$id
backup=$config/omarchy/yakker-desktop-previous
usage(){ echo "usage: $0 (--source DIR | --from-appimage FILE | --rollback) [--enable]" >&2; exit 2; }
mkdir -p "$parent"
work=$(mktemp -d "$config/omarchy/.yakker-install.XXXXXX")
trap 'rm -rf -- "$work"' EXIT
exec 9>"$config/omarchy/.yakker-install.lock"
flock -n 9 || { echo "Another widget installation is running" >&2; exit 1; }
# The stable host uses this same lock. Never invalidate its rollback
# receipt by replacing a managed slot with a direct install or rollback.
state=${XDG_STATE_HOME:-}
[[ $state = /* ]] || state=$HOME/.local/state
receipt=$state/yakker/updates/desktop-beta.json
if [[ $config -ef $HOME/.config && ( -e $receipt || -L $receipt ) ]]; then
    if [[ ! -f $receipt || -L $receipt ]] || ! jq -es '
        length == 1 and (.[0] | type == "object" and has("Active") and has("Pending")
          and .Active == null and .Pending == null)
    ' "$receipt" >/dev/null; then
        echo "Cannot verify an unmanaged Desktop slot. Use the 1.11 widget to update or roll back before installing directly." >&2
        exit 1
    fi
fi
valid(){
    [[ -d $1 && ! -L $1 && -f $1/manifest.json && -f $1/BarWidget.qml ]] &&
    grep -Eq '"id"[[:space:]]*:[[:space:]]*"io\.github\.joega\.yakker-gio"' "$1/manifest.json"
}
case ${1:-} in
    --source) source=${2:?missing directory}; shift 2 ;;
    --from-appimage)
        install -m700 -- "${2:?missing AppImage}" "$work/Yakker.AppImage"
        if [[ -n ${YAKKER_APPIMAGE_SHA256:-} ]]; then
            [[ $YAKKER_APPIMAGE_SHA256 =~ ^[a-f0-9]{64}$ ]] || exit 1
            (cd "$work" && printf '%s  Yakker.AppImage\n' "$YAKKER_APPIMAGE_SHA256" | sha256sum -c -)
        fi
        (cd "$work" && ./Yakker.AppImage --appimage-extract >/dev/null)
        source="$work/squashfs-root/usr/share/omarchy/plugins/$id"
        shift 2 ;;
    --rollback) source=$backup; shift ;;
    *) usage ;;
esac
[[ $# == 0 || ( $# == 1 && $1 == --enable ) ]] || usage
valid "$source" || { echo "No compatible Yakker Desktop widget here" >&2; exit 1; }
if [[ $source != "$backup" ]]; then
    [[ -x $source/yakker-controller && -f $source/RadioService.qml ]] || exit 1
    "$source/yakker-controller" -version
fi
for path in "$dest" "$backup"; do
    if [[ -e $path || -L $path ]]; then
        valid "$path" || { echo "Refusing to replace $path" >&2; exit 1; }
    fi
done
cp -R -- "$source" "$work/new"
if command -v omarchy >/dev/null; then omarchy plugin validate "$work/new"; fi
if [[ -d $dest ]]; then
    if [[ -d $backup ]]; then mv -T "$backup" "$work/previous"; fi
    mv -T "$dest" "$backup"
fi
if ! mv -T "$work/new" "$dest"; then
    if [[ -d $backup && ! -e $dest ]]; then mv -T "$backup" "$dest"; fi
    exit 1
fi
echo "Installed $dest. Finish recordings before switching widgets."
if [[ ${1:-} == --enable ]]; then omarchy plugin enable "$id" --section right; fi
