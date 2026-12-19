"""Click the Linux close preferences and verify a cold launch on private Sway."""
import json
import os
from pathlib import Path
import socket
import struct
import subprocess as sp
import sys
import threading
import time
from http.server import ThreadingHTTPServer

import compare

if not __debug__ or Path.home() != Path(os.environ["XDG_RUNTIME_DIR"]) or os.environ["XDG_CURRENT_DESKTOP"] != "sway":
    raise RuntimeError("use compositor.sh sway with assertions enabled")
exe = Path(sys.argv[1]).resolve()
prefs = Path(os.environ["XDG_DATA_HOME"])/"yakker-go"/"desktop.json"


def wait(check):
    deadline = time.monotonic()+10
    while time.monotonic()<deadline:
        value = check()
        if value:
            return value
        time.sleep(.1)
    raise TimeoutError(check)


def window():
    todo = [json.loads(sp.check_output(["swaymsg", "-rt", "get_tree"]))]
    while todo:
        node = todo.pop()
        if node.get("name") == "Yakker" and node.get("visible"):
            return node
        todo.extend(node["nodes"]+node["floating_nodes"])


def sway(cmd):
    sp.run(["swaymsg", cmd], check=True, stdout=sp.DEVNULL)


# A headless Sway seat needs a pointer before Gio subscribes to mouse events.
# Bind a virtual pointer on this test's private Wayland socket.
wayland = socket.socket(socket.AF_UNIX)
wayland.settimeout(4)
wayland.connect(str(Path.home()/os.environ["WAYLAND_DISPLAY"]))


def send(obj, opcode, payload=b""):
    wayland.sendall(struct.pack("IHH", obj, opcode, 8+len(payload))+payload)


send(1, 1, struct.pack("I", 2))  # wl_display.get_registry
send(1, 0, struct.pack("I", 3))  # wl_display.sync
while True:
    obj, event, size = struct.unpack("IHH", wayland.recv(8, socket.MSG_WAITALL))
    data = wayland.recv(size-8, socket.MSG_WAITALL)
    if obj == 3:
        break
    if obj == 2 and event == 0 and data[8:].startswith(b"zwlr_virtual_pointer_manager_v1\0"):
        send(2, 0, data[:-4]+struct.pack("II", 1, 4))
        send(4, 0, struct.pack("II", 0, 5))


def click(x,y):
    n = wait(window)
    a,b = n["rect"],n["window_rect"]
    sway(f'seat seat0 cursor set {a["x"]+b["x"]+x} {a["y"]+b["y"]+y}')
    time.sleep(.15)
    for state in (1,0):
        send(5, 2, struct.pack("III",int(time.monotonic()*1000) & 0xffffffff,272,state))
        send(5, 4)
        time.sleep(.1)
    time.sleep(.3)


def shortcut(key):
    sp.run(["wtype", "-M", "ctrl", "-s", "100", "-k", key, "-s", "100", "-m", "ctrl"],
           check=True, timeout=5)


def verify_view_restart():
    # Select a real station while stopped, change volume, and leave in compact.
    # Use a separate data root so the background-policy fixture stays fresh.
    data = prefs.parent.parent / "view"
    state = data / "yakker-go" / "desktop.json"
    for first in (True, False):
        with sp.Popen([exe, "-null", "-data", data]) as p:
            try:
                n = wait(window)
                time.sleep(.6)
                assert (n["rect"]["width"] > 800) == first
                if first:
                    shortcut("f")
                    time.sleep(.4)
                    sp.run(["wtype", "-s", "100", "-d", "80", "boston", "-s", "100",
                            "-k", "Down", "-s", "160", "-k", "Down", "-s", "160",
                            "-k", "Return", "-s", "100"], check=True, timeout=5)
                    wait(lambda: state.exists() and json.loads(state.read_bytes())["Listening"]["Station"] == "weei-fm")
                    shortcut("e")
                    wait(lambda: window() and window()["rect"]["width"] < 800)
                    click(85, 222)
                    wait(lambda: json.loads(state.read_bytes())["Listening"]["Volume"] != 75)
                else:
                    saved = json.loads(state.read_bytes())
                    assert saved["Compact"] and saved["Listening"]["Station"] == "weei-fm"
                    assert saved["Listening"]["Volume"] != 75
                    click(150, 53)
                    wait(lambda: window() and window()["rect"]["width"] > 800)
                sway(f'[pid={n["pid"]}] kill')
                assert p.wait(timeout=6) == 0
            finally:
                if p.poll() is None:
                    p.terminate()
    assert not json.loads(state.read_bytes()).get("Compact")
    print("First launch, keyboard selection, compact restart and station button passed")


def verify_dialogs(url):
    data = prefs.parent.parent / "dialogs"
    root = data / "yakker-go"
    index = root / "recordings.json"
    config = root / "desktop.json"

    def rows(key):
        return (json.loads(index.read_bytes()).get(key) or []) if index.exists() else []

    with sp.Popen([exe, "-null", "-expanded", "-data", data, "-stream", url]) as player:
        try:
            n = wait(window)
            time.sleep(.6)
            click(79, 699)
            click(358, 415)
            shortcut("a")
            sp.run(["wtype", "-s", "150", "-d", "120", "25", "-s", "150"], check=True, timeout=5)
            click(515, 141)  # Storage
            click(383, 141)  # Listening, retaining the draft
            click(485, 414)
            wait(lambda: config.exists() and json.loads(config.read_bytes())["Minutes"] == 25)
            click(917, 90)
            click(907, 431)
            click(450, 354)  # 30 minutes overrides the saved default
            click(405, 528)
            item, = wait(lambda: rows("recordings"))
            assert item["status"] == "recording"
            time.sleep(3)
            click(850, 497)
            click(380, 537)
            wait(lambda: rows("recordings")[0]["durationSeconds"] > 0)
            click(919, 90)
            click(606, 434)
            click(896, 481)
            click(452, 277)
            click(744, 277)
            click(908, 226)  # Pause the rule before saving.
            click(409, 609)
            assert not rows("schedules"), "review saved a schedule"
            click(409, 609)
            rule, = wait(lambda: rows("schedules"))
            assert not rule["enabled"] and rule["weekdays"] == [1, 2, 3, 4, 5], rule
            sway(f'[pid={n["pid"]}] kill')
            assert player.wait(timeout=6) == 0
        finally:
            if player.poll() is None:
                player.terminate()
    print("Settings draft, recording details and reviewed weekday schedule passed")


def verify_clip_actions(url):
    data = prefs.parent.parent / "clip-edit"
    index = data / "yakker-go" / "library.json"

    def clips():
        return json.loads(index.read_bytes()).get("clips", []) if index.exists() else []

    with sp.Popen([exe, "-null", "-data", data, "-stream", url]) as player:
        try:
            n = wait(window)
            time.sleep(.6)
            click(643, 354)
            time.sleep(3)
            click(895, 354)
            time.sleep(.6)
            click(408, 580)
            original, = wait(clips)
            audio = Path(original["path"])
            assert audio.is_relative_to(Path.home())
            contents = audio.read_bytes()
            assert contents
            time.sleep(.8)
            click(766, 539)
            click(514, 511)
            shortcut("a")
            sp.run(["wtype", "-s", "100", "-d", "80", "late show"], check=True, timeout=5)
            click(839, 507)
            wait(lambda: clips()[0]["title"] == "late show")
            assert clips()[0]["path"] == original["path"]
            click(913, 539)
            assert len(clips()) == 1
            click(846, 539)
            wait(lambda: index.exists() and not clips())
            assert audio.read_bytes() == contents
            sway(f'[pid={n["pid"]}] kill')
            assert player.wait(timeout=6) == 0
        finally:
            if player.poll() is None:
                player.terminate()
    print("Live clip export, rename and confirmed removal kept the original audio")


verify_view_restart()
previous = ""
for mode, index in [("always", 2), ("always", 2), ("busy", 1), ("busy", 1),
                    ("always", 2), ("", 0), ("always", 2)]:
    with sp.Popen([exe, "-null", "-expanded"]) as p:
        try:
            n = wait(window)
            assert (n["pid"] != p.pid) == bool(previous)
            time.sleep(.5)
            click(79,699)
            click(297+74+126*index,580)
            if len(sys.argv)>2 and mode=="busy":
                sp.run(["grim",sys.argv[2]],check=True)
            wait(lambda: prefs.exists() and json.loads(prefs.read_bytes()).get("Background","") == mode)
            sway(f'[pid={n["pid"]}] kill')
            wait(lambda: not window())
            if previous and mode=="always":
                sp.run([exe,"-quit-background"],check=True,timeout=5)
            assert p.wait(timeout=6)==0
        finally:
            if p.poll() is None:
                p.terminate()
    previous = mode
print("Settings saved, split mode restored and idle close policies passed")

# Verify the saved busy policy preserves paused playback, then quit via
# the app itself, without requiring a tray extension.
compare.audio = Path("build/go-player/tone.mp3").read_bytes()
with ThreadingHTTPServer(("127.0.0.1", 0), compare.Radio) as server:
    threading.Thread(target=server.serve_forever, daemon=True).start()
    url = f"http://127.0.0.1:{server.server_port}/station.mp3"
    verify_dialogs(url)
    verify_clip_actions(url)
    with sp.Popen([exe, "-null", "-expanded", "-stream", url]) as p:
        try:
            n = wait(window)
            time.sleep(.6)
            click(79,699)
            click(297+74+126,580)
            wait(lambda: json.loads(prefs.read_bytes()).get("Background")=="busy")
            bus = ["gdbus","call","--session","--dest","org.mpris.MediaPlayer2.Yakker",
                   "--object-path","/org/mpris/MediaPlayer2","--method"]
            player = "org.mpris.MediaPlayer2.Player"
            def state():
                return sp.check_output(bus+["org.freedesktop.DBus.Properties.Get",player,"PlaybackStatus"],text=True)
            for method, status in [("Play","Playing"), ("Pause","Paused")]:
                sp.check_output(bus+[player+"."+method])
                wait(lambda: status in state())
            sway(f'[pid={n["pid"]}] kill')
            wait(lambda: not window())
            assert "Paused" in state()
            sp.run([exe],check=True,timeout=5)
            wait(window)
            time.sleep(.6)
            assert "Paused" in state()
            click(79,699)
            click(780,580)
            click(780,580)
            assert p.wait(timeout=6)==0
        finally:
            if p.poll() is None:
                p.terminate()
            server.shutdown()
print("Paused playback survived closing and reopening. Confirmed quit passed.")
