#!/usr/bin/env bash
# Kill and restart a real Quickshell instance while capturing a timed local stream.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
if [[ ${1:-} != --private ]]; then
    exec bash "$here/../compositor.sh" "${YAKKER_COMPOSITOR:-sway}" bash "$0" --private "$(realpath "$1")"
fi
shift
[[ "$XDG_RUNTIME_DIR" == "$HOME" && ( -f "$HOME/sway.conf" || -f "$HOME/test.lua" ) ]] || exit 2
cd "$XDG_RUNTIME_DIR"
if [[ $XDG_CURRENT_DESKTOP == Hyprland ]]; then
    # The Wayland socket can appear before the control socket.
    for _ in {1..120};do compgen -G "hypr/*/.socket.sock" >/dev/null && break; sleep .05;done
    sockets=(hypr/*/.socket.sock)
    [[ ${#sockets[@]} == 1 && -S ${sockets[0]} ]] || exit 2
    export HYPRLAND_INSTANCE_SIGNATURE=$(basename "$(dirname "${sockets[0]}")")
fi
export QT_QPA_PLATFORM=wayland QT_QUICK_BACKEND=software LIBGL_ALWAYS_SOFTWARE=1
export OMARCHY_PATH=${OMARCHY_PATH:-/usr/share/omarchy}
mkdir -p shell "$XDG_STATE_HOME/omarchy/current/theme"
cp "$OMARCHY_PATH/themes/tokyo-night/colors.toml" "$XDG_STATE_HOME/omarchy/current/theme/"
for item in "$OMARCHY_PATH"/shell/*; do
    [[ ${item##*/} == shell.qml ]] || ln -s "$item" shell/
done
cp "$here/recovery.qml" shell/shell.qml
"$1" --appimage-extract >/dev/null
bash squashfs-root/usr/share/omarchy/install.sh --source squashfs-root/usr/share/omarchy/plugins/io.github.joega.yakker-gio
ln -s "$XDG_CONFIG_HOME/omarchy/plugins/io.github.joega.yakker-gio" shell/plugin
exe=$PWD/shell/plugin/yakker-controller
cleanup(){
    rc=$?
    for p in ${shell:-} ${owner:-} ${server:-};do kill "$p" 2>/dev/null || true;done
    if ((rc)); then tail -n 15 ./*.log;fi
}
trap cleanup EXIT
python3 - "$here/../../ci/tone.mp3" <<'PY' &
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
import sys, time
audio=Path(sys.argv[1]).read_bytes()
class Station(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-Type","audio/mpeg")
        self.end_headers()
        try:
            while True:
                for i in range(0,len(audio),1600):
                    chunk=audio[i:i+1600]
                    self.wfile.write(chunk)
                    time.sleep(len(chunk)/16000)
        except ConnectionError:
            pass
server=ThreadingHTTPServer(("127.0.0.1",0),Station)
Path("port").write_text(str(server.server_port))
server.serve_forever()
PY
server=$!
for _ in {1..100};do [[ -s port ]] && break; sleep .05;done
"$exe" -widget-owner -background -null -stream "http://127.0.0.1:$(cat port)/radio.mp3" >owner.log 2>&1 &
owner=$!
for _ in {1..100};do [[ -f data/yakker-go/recordings.lock ]] && break; sleep .05;done
quickshell --no-color -p "$PWD/shell" >first.log 2>&1 &
shell=$!
for _ in {1..160};do grep -q CAPTURING first.log && break; sleep .1;done
grep CAPTURING first.log
read -r REATTACH END < <(awk '/CAPTURING/{print $(NF-1),$NF;exit}' first.log)
export REATTACH END
if [[ $XDG_CURRENT_DESKTOP == Hyprland ]]; then
    for _ in {1..100};do hyprctl -j clients | jq -e 'any(.[]; .title=="Yakker")' >/dev/null && break;sleep .1;done
    hyprctl -j clients | jq -e 'any(.[]; .title=="Yakker" and .workspace.id==1)'
    hyprctl dispatch 'hl.dsp.focus({ workspace = "2" })'
    hyprctl -j activeworkspace | jq -e '.id==2'
else
    for _ in {1..100}; do swaymsg -t get_tree | grep -q '"name": "Yakker' && break; sleep .1;done
    swaymsg -t get_tree | grep '"name": "Yakker'
    swaymsg workspace 2 >/dev/null
fi
kill -KILL "$shell"
wait "$shell" 2>/dev/null || true
shell=
sleep 6
kill -0 "$owner"
if [[ $XDG_CURRENT_DESKTOP == Hyprland ]]; then
    hyprctl dispatch 'hl.dsp.focus({ workspace = "1" })'
    hyprctl -j activewindow | jq -e '.title=="Yakker"'
    hyprctl dispatch 'hl.dsp.window.close()'
else
    swaymsg workspace 1 >/dev/null
    swaymsg '[title="^Yakker$"] kill' >/dev/null
fi
timeout 22 quickshell --no-color -p "$PWD/shell" >second.log 2>&1
grep RECOVERED second.log
grep MARK_CLIP_PASS second.log
grep LIVE_CLIP_PASS second.log
grep RECORDING_NOTICE second.log
grep RECORDING_PASS second.log
"$exe" -quit-background
wait "$owner"
owner=
