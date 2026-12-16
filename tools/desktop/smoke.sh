#!/usr/bin/env bash
# Use a private Wayland compositor, D-Bus, data directory and silent output.
set -euo pipefail
if [[ ${1:-} != --private ]]; then
    exec dbus-run-session --config-file="$(dirname "$0")/test-bus.conf" -- bash "$0" --private "$@"
fi
shift
exe=$(realpath "${1:-build/desktop/yakker-gio}")
tone=$(realpath "${YAKKER_MP3:-build/go-player/tone.mp3}")
test -s "$tone"
work=$(mktemp -d)
export XDG_RUNTIME_DIR="$work" HOME="$work" XDG_DATA_HOME="$work/data" XDG_CONFIG_HOME="$work/config"
unset DISPLAY WAYLAND_DISPLAY SWAYSOCK XDG_STATE_HOME
export GSETTINGS_BACKEND=memory WLR_BACKENDS=headless WLR_RENDERER=pixman LIBGL_ALWAYS_SOFTWARE=1
printf '%s\n' 'output * mode 1280x900' 'xwayland disable' 'for_window [title="Yakker.*"] floating enable' > "$work/sway.conf"
sway -c "$work/sway.conf" >"$work/sway.log" 2>&1 &
compositor=$!
cleanup(){
    for pid in ${companion:-} ${client:-} ${server:-} ${owner:-} "$compositor";do kill "$pid" 2>/dev/null || true; done
    wait || true
    if [[ ${passed:-} == yes ]];then rm -rf -- "$work";else echo "Smoke test logs in $work" >&2;fi
}
trap cleanup EXIT
for i in {1..100}; do [[ -S "$work/wayland-1" ]] && break; sleep .05; done
export WAYLAND_DISPLAY=wayland-1 SWAYSOCK="$work/sway-ipc.$UID.$compositor.sock"
test -S "$SWAYSOCK"
python3 - "$tone" "$work" <<'PY' &
from http.server import BaseHTTPRequestHandler,ThreadingHTTPServer
from pathlib import Path
import sys,time
audio=Path(sys.argv[1]).read_bytes()
class Station(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.send_header('Content-Type','audio/mpeg')
        self.end_headers()
        try:
            while True:
                for i in range(0,len(audio),1600):
                    self.wfile.write(audio[i:i+1600])
                    time.sleep(.1)
        except ConnectionError:
            pass
server=ThreadingHTTPServer(('127.0.0.1',0),Station)
Path(sys.argv[2],'port').write_text(str(server.server_port))
server.serve_forever()
PY
server=$!
"$exe" -recorder >"$work/owner.log" 2>&1 &
owner=$!
for i in {1..120};do [[ -s "$work/port" ]] && compgen -G "$work/yakker-recording/*.sock" >/dev/null && break;sleep .05;done
kill -0 "$owner"
"$exe" -expanded -null -stream "http://127.0.0.1:$(cat "$work/port")/radio.mp3" >"$work/window.log" 2>&1 &
client=$!
name=org.mpris.MediaPlayer2.Yakker
player=org.mpris.MediaPlayer2.Player
call(){ gdbus call --session --dest "$name" --object-path /org/mpris/MediaPlayer2 --method "$@"; }
get(){ call org.freedesktop.DBus.Properties.Get "$player" "$1"; }
check(){ for i in {1..60};do if get "$1" | grep -Fq "$2";then return;fi;sleep .1;done;get "$1";return 1; }
gdbus wait --session --timeout 12 "$name"
check PlaybackStatus Stopped
call "$player.Play"
check PlaybackStatus Playing
check Metadata "Test stream"
check CanSeek true
call "$player.Seek" -- -100000
swaymsg workspace 2 >/dev/null
call "$player.Pause"
check PlaybackStatus Paused
call org.freedesktop.DBus.Properties.Set "$player" Volume '<0.5>'
check Volume '0.5'
call "$player.PlayPause"
check PlaybackStatus Playing
call "$player.Stop"
check PlaybackStatus Stopped
# Exercise the same private recorder protocol the window uses.
capture(){
    python3 - "$work" "$1" <<'PYTHON'
import json,socket,sys,time
from pathlib import Path
root=Path(sys.argv[1])
path=next((root/"yakker-recording").glob("*.sock"))
def request(action,**args):
    with socket.socket(socket.AF_UNIX) as sock:
        sock.settimeout(5)
        sock.connect(str(path))
        payload={"Version":1,"Request":{"Action":action,**args}}
        sock.sendall(json.dumps(payload).encode()+b"\n")
        data=json.load(sock.makefile())
        if data["Error"]:
            raise RuntimeError(data["Error"])
        return data["Reply"]
state=request("snapshot")["Snapshot"]
folder=Path(state["settings"]["folder"])
if sys.argv[2]=="start":
    url="http://127.0.0.1:"+ (root/"port").read_text()+"/radio.mp3"
    request("startRecording",Revision=state["revision"],Minutes=1,
            Schedule=dict(stationId="fixture",stationName="Fixture",streamUrl=url,label="Background"))
    for _ in range(100):
        if any(f.stat().st_size>0 for f in folder.glob("*.partial")):
            break
        time.sleep(.1)
    else:
        raise RuntimeError("capture did not start")
else:
    part=next(folder.glob("*.partial"))
    before=part.stat().st_size
    for _ in range(100):
        time.sleep(.1)
        if part.stat().st_size>before:
            break
    else:
        raise RuntimeError("capture stalled after window closed")
    request("stopRecording",Revision=state["revision"],ID=state["recordings"][0]["id"])
    for _ in range(100):
        if any(f.stat().st_size>=before for f in folder.glob("*.opus")):
            break
        time.sleep(.1)
    else:
        raise RuntimeError("capture did not finalize")
PYTHON
}
wait_for_widget(){
    for i in {1..150}; do
        if grep -q "$1" "$work/qs.log"; then echo "$1"; return; fi
        kill -0 "$companion" 2>/dev/null || break
        sleep .1
    done
    tail -20 "$work/qs.log" >&2
    return 1
}
if [[ ${YAKKER_TEST_COMPANION:-0} == 1 ]];then
    src=$(cd "$(dirname "$0")" && pwd)
    config="$work/qs"
    mkdir "$config"
    for item in "${OMARCHY_PATH:-/usr/share/omarchy}"/shell/*;do
        [[ ${item##*/} == shell.qml ]] || ln -s "$item" "$config/"
    done
    cp "$src/companion-test.qml" "$config/shell.qml"
    ln -s "$src/io.github.joega.yakker-gio" "$config/companion"
    call "$player.Play"
    check PlaybackStatus Playing
    check CanSeek true
    QT_QUICK_BACKEND=software timeout 55 qs -p "$config" --no-color >"$work/qs.log" 2>&1 &
    companion=$!
fi
capture start
if [[ -n ${companion:-} ]];then
    wait_for_widget COMPANION_PASS
    get Volume | python3 -c 'import sys; assert abs(float(sys.stdin.read().split("<")[1].split(">")[0])-.55)<.001'
    check PlaybackStatus Playing
    call "$player.Stop"
fi
swaymsg workspace 1 >/dev/null
swaymsg '[title="^Yakker$"] kill' >/dev/null
wait "$client"
client=
kill -0 "$owner"
if [[ -n ${companion:-} ]];then
    wait_for_widget HEADLESS_ACTIVE
    # Require a renewal beyond the initial lease, not just a cached flag.
    sleep 16
    grep -q HEADLESS_CLEAR "$work/qs.log" && exit 1
fi
capture finish
if [[ -n ${companion:-} ]];then
    wait_for_widget HEADLESS_CLEAR
    # Simulate an owner dying before it can remove its final marker.
    python3 -c 'import time; print(int(time.time()*1000)+2000)' >"$work/yakker-active-crashed.lease"
    wait_for_widget LEASE_SEEN
    wait_for_widget LEASE_EXPIRED
    wait "$companion"
    companion=
fi
passed=yes
echo "Passed window, recorder, local stream and hidden-workspace MPRIS checks"
