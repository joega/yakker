#!/usr/bin/env bash
# Build a Type 2 AppImage without a system install or FUSE mount.
set -euo pipefail
[[ $(uname -sm) == "Linux x86_64" ]] || { echo 'Requires Linux x86-64' >&2; exit 1; }
src=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$src/../.." && pwd)
out="$repo/build/desktop"
cache=${YAKKER_APPIMAGE_TOOLS:-"$out/tools"}
mkdir -p "$cache"
cache=$(cd "$cache" && pwd)
fetch(){
    local file="$cache/$1" url="$2" digest="$3"
    if [[ ! -f $file ]];then
        curl -fLsS --retry 2 "$url" -o "$file.part"
        printf '%s  %s\n' "$digest" "$file.part" | sha256sum -c -
        mv "$file.part" "$file"
    fi
    printf '%s  %s\n' "$digest" "$file" | sha256sum -c -
}
fetch appimagetool https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-x86_64.AppImage e8c1169c4af66c3184d7ee110713d4be04befe671fa358e2c1591ee840553b03
fetch runtime https://github.com/AppImage/type2-runtime/releases/download/continuous/runtime-x86_64 617aa77314d57c8b8e4fae9c3f0b35af7b30d5529cb69e98f64f92510ed98a46
"$src/build.sh" gio gio-test
cd "$out"
tmp=$(mktemp -d "$out/package.XXXXXX")
trap 'rm -rf -- "$tmp"' EXIT
app="$tmp/Yakker.AppDir"
id=io.github.joega.Yakker
licenses="$app/usr/share/doc/yakker"
mkdir -p "$app/usr/bin" "$app/usr/share/applications" "$app/usr/share/icons/hicolor/scalable/apps" "$licenses"
install -m755 yakker-gio "$app/usr/bin/"
ln -s usr/bin/yakker-gio "$app/AppRun"
install -m644 yakker.svg "$app/$id.svg"
rsvg-convert -w 256 -h 256 yakker.svg -o "$app/$id.png"
install -m644 yakker.desktop "$app/$id.desktop"
ln -s "../../../$id.desktop" "$app/usr/share/applications/$id.desktop"
ln -s "../../../../../../$id.svg" "$app/usr/share/icons/hicolor/scalable/apps/$id.svg"
# Optional Omarchy companion. Installing the launcher never edits shell settings.
mkdir -p "$app/usr/share/omarchy/plugins"
widget=usr/share/omarchy/plugins/io.github.joega.yakker-gio
python3 "$src/omarchy/stage.py" "$repo" "$app/$widget" io.github.joega.yakker-gio "$(cat "$src/VERSION")"
ln "$app/usr/bin/yakker-gio" "$app/$widget/yakker-controller"
install -m755 "$src/omarchy/install.sh" "$app/usr/share/omarchy/install.sh"
cp "$repo/assets/README.md" "$licenses/station-artwork.md"
cp "$repo/LICENSE" "$licenses/LICENSE"
bash "$src/notices.sh" > "$licenses/THIRD-PARTY.txt"
readelf -d yakker-gio | grep NEEDED > "$licenses/host-libraries.txt"
glibc=$(readelf --version-info yakker-gio | grep -oE 'GLIBC_[0-9.]+' | sort -Vu | tail -1)
echo "Highest imported symbol version: $glibc" | tee -a "$licenses/host-libraries.txt"
[[ $(printf '%s\n' GLIBC_2.34 "$glibc" | sort -V | tail -1) == GLIBC_2.34 ]] || { echo "Use a compatible build host" >&2;exit 1; }
name=Yakker-x86_64.AppImage
install -m755 "$cache/appimagetool" "$tmp/appimagetool"
(
    cd "$tmp"
    ./appimagetool --appimage-extract >/dev/null
    ARCH=x86_64 squashfs-root/AppRun -n --runtime-file "$cache/runtime" --comp zstd \
        --mksquashfs-opt=-b --mksquashfs-opt=1M --mksquashfs-opt=-Xcompression-level --mksquashfs-opt=19 \
        --mksquashfs-opt=-processors --mksquashfs-opt=4 "$app" "$tmp/$name"
    mkdir verify
    cd verify
    "../$name" --appimage-extract >/dev/null
    cmp squashfs-root/AppRun "$out/yakker-gio"
    [[ $(squashfs-root/AppRun -version) == "Yakker $(cat "$src/VERSION")" ]]
    test -s squashfs-root/.DirIcon
    test -s "squashfs-root/usr/share/icons/hicolor/scalable/apps/$id.svg"
    test -s "squashfs-root/usr/share/applications/$id.desktop"
    diff -r "$app/$widget" "squashfs-root/$widget"
    export HOME="$tmp/test home"
    export XDG_CONFIG_HOME="$HOME/.config" XDG_STATE_HOME="$HOME/.local/state"
    desktop="$XDG_CONFIG_HOME/omarchy/plugins/io.github.joega.yakker-gio"
    old=${desktop%-gio}
    mkdir -p "$old"
    echo unchanged > "$old/legacy"
    cp -R "$src/io.github.joega.yakker-gio" "$desktop"
    mkdir -p "$XDG_STATE_HOME/yakker/updates"
    receipt="$XDG_STATE_HOME/yakker/updates/desktop-beta.json"
    for state in '{"Active":{},"Pending":null}' '{"Pending":{},"Active":null}' '{'; do
        echo "$state" > "$receipt"
        if "../$name" --appimage-extract-and-run -omarchy-widget install >guard.log 2>&1; then exit 1; fi
        grep -q 'Use the 1.11 widget' guard.log
        diff -r "$src/io.github.joega.yakker-gio" "$desktop"
    done
    echo '{"Active":null,"Pending":null}' > "$receipt"
    "../$name" --appimage-extract-and-run -omarchy-widget install
    cmp "$desktop/yakker-controller" "$out/yakker-gio"
    "../$name" --appimage-extract-and-run -omarchy-widget rollback
    diff -r "$src/io.github.joega.yakker-gio" "$desktop"
    "../$name" --appimage-extract-and-run -omarchy-widget install
    grep -qx unchanged "$old/legacy"
    cmp "$XDG_CONFIG_HOME/omarchy/plugins/io.github.joega.yakker-gio/yakker-controller" "$out/yakker-gio"
    export XDG_DATA_HOME="$tmp/test data"
    "../$name" --appimage-extract-and-run -launcher install
    grep -F "$tmp/$name" "$XDG_DATA_HOME/applications/$id.desktop"
    "../$name" --appimage-extract-and-run -launcher remove
    test ! -e "$XDG_DATA_HOME/applications/$id.desktop"
)
mv "$tmp/$name" "$out/$name"
sha256sum "$name" > "$name.sha256"
wc -c yakker-gio "$name"
