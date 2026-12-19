"""Run via compositor.sh on a private bus with a two-second raw MP3 fixture."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import re
from statistics import median
import subprocess as sp
import sys
import threading
import time

from compare import sample

exe, fixture = map(Path, sys.argv[1:3])
seconds = int(sys.argv[3]) if len(sys.argv) > 3 else 120
audio = fixture.read_bytes()
hidden = os.getenv("YAKKER_HIDE") == "1"
compact = os.getenv("YAKKER_COMPACT") == "1"
live_only = os.getenv("YAKKER_STAY_LIVE") == "1"
assert 31000 <= len(audio) <= 33500 and seconds >= (90 if hidden else 60)
target = "org.mpris.MediaPlayer2.Yakker"
iface = "org.mpris.MediaPlayer2.Player"
attempts = []


class Radio(BaseHTTPRequestHandler):
    def do_GET(self):
        start = time.monotonic()
        attempts.append(start)
        self.send_response(200)
        self.send_header("Content-Type", "audio/mpeg")
        self.end_headers()
        deadline = start
        try:
            # Force three independent EOFs before a steady playback period.
            while len(attempts) > 3 or deadline < start + 10:
                for offset in range(0, len(audio), 1600):
                    chunk = audio[offset:offset+1600]
                    self.wfile.write(chunk)
                    deadline += len(chunk)/16000
                    time.sleep(max(0, deadline - time.monotonic()))
        except ConnectionError:
            pass


def call(method, *args):
    return sp.check_output(["gdbus", "call", "--session", "--dest", target,
                            "--object-path", "/org/mpris/MediaPlayer2",
                            "--method", method, "--", *args], timeout=4, text=True)


def position():
    value = call("org.freedesktop.DBus.Properties.Get", iface, "Position")
    return int(re.search(r"int64 (\d+)", value)[1])/1e6


def window(samples):
    t, cpu, rss, pss = zip(*samples)
    return dict(cpu=round(100*(cpu[-1]-cpu[0])/(t[-1]-t[0]), 2),
                rss=round(median(rss), 2), pss=round(median(pss), 2))


def minimize_kde(pid, minimized):
    # Only use the private compositor created by compositor.sh.
    runtime = Path(os.environ["XDG_RUNTIME_DIR"])
    log = runtime / "compositor.log"
    assert runtime == Path.home() and log.is_file()
    marker = f"YAKKER_MINIMIZED_{pid}_{int(minimized)}"
    script = runtime / (marker + ".js")
    script.write_text(f"""
        for (const win of workspace.windowList()) {{
            if (win.pid !== {pid}) continue;
            win.minimized = {json.dumps(minimized)};
            if (win.minimized === {json.dumps(minimized)})
                callDBus("{target}", "/org/mpris/MediaPlayer2", "{iface}", "Pause");
        }}
    """)
    def invoke(path, method, *args):
        return sp.check_output(["gdbus", "call", "--session", "--dest", "org.kde.KWin",
                                "--object-path", path, "--method", method, *args],
                               text=True, timeout=5)
    prefix = "org.kde.kwin.Scripting."
    loaded = invoke("/Scripting", prefix+"loadScript", str(script), marker)
    index = int(re.search(r"\((-?\d+),", loaded)[1])
    assert index >= 0
    try:
        invoke(f"/Scripting/Script{index}", "org.kde.kwin.Script.run")
        for _ in range(40):
            # KWin acknowledges the actual state through the test player's
            # private MPRIS endpoint. Some shells suppress script logging.
            if "Paused" in call("org.freedesktop.DBus.Properties.Get", iface, "PlaybackStatus"):
                call(iface+".Play")
                return
            time.sleep(.05)
        raise RuntimeError("KWin did not confirm the requested state")
    finally:
        invoke("/Scripting", prefix+"unloadScript", marker)


def workspace(number, pid):
    if os.environ["XDG_CURRENT_DESKTOP"] == "Hyprland":
        runtime = Path(os.environ["XDG_RUNTIME_DIR"])
        assert runtime == Path.home() and (runtime / "test.lua").is_file()
        socket, = (runtime / "hypr").glob("*/.socket.sock")
        ctl = ["hyprctl", "-i", socket.parent.name]
        def query(name):
            return json.loads(sp.check_output([*ctl, "-j", name], timeout=4))
        assert any(c["pid"] == pid and c["workspace"]["id"] == 1 for c in query("clients"))
        sp.run([*ctl, "dispatch", f'hl.dsp.focus({{ workspace = "{number}" }})'], check=True, timeout=4)
        assert query("activeworkspace")["id"] == number
        return
    if os.environ["XDG_CURRENT_DESKTOP"] == "KDE":
        return minimize_kde(pid, number == 2)
    sp.run(["swaymsg", "workspace", str(number)], check=True, stdout=sp.DEVNULL)
    tree = json.loads(sp.check_output(["swaymsg", "-t", "get_tree"]))
    def children(node):
        yield node
        for child in node["nodes"] + node["floating_nodes"]:
            yield from children(child)
    player, = [node for node in children(tree) if node.get("pid") == pid]
    assert player["visible"] == (number == 1)


def run(proc):
    sp.run(["gdbus", "wait", "--session", "--timeout", "10", target], check=True)
    owner = sp.check_output(["gdbus", "call", "--session", "--dest", "org.freedesktop.DBus",
                             "--object-path", "/org/freedesktop/DBus", "--method",
                             "org.freedesktop.DBus.GetConnectionUnixProcessID", target], text=True)
    assert f"uint32 {proc.pid}," in owner, "use an isolated session and an extracted binary"
    call(iface+".Play")
    samples = []
    positions = []
    for i in range(seconds):
        if hidden and i in (30, seconds-30):
            workspace(2 if i == 30 else 1, proc.pid)
        time.sleep(1)
        assert proc.poll() is None
        samples.append(sample(proc.pid))
        positions.append(position())
        if i == 39 and not live_only:
            call(iface+".Pause")
            time.sleep(1)
            paused = position()
            time.sleep(1)
            assert position() == paused
            call(iface+".Seek", "-5000000")
            time.sleep(1)
            assert abs(paused-position()-5) < .1
            call(iface+".Play")
    if hidden:
        print(json.dumps(dict(compact=compact, stay_live=live_only, visible=window(samples[6:28]), hidden=window(samples[48:-31]),
                              restored=window(samples[-20:]))), flush=True)
    if hidden and os.environ["XDG_CURRENT_DESKTOP"] in ("Hyprland", "sway"):
        # A responsive MPRIS service alone doesn't prove the restored window
        # processes input. Drive the real shortcut on the private compositor.
        assert Path.home() == Path(os.environ["XDG_RUNTIME_DIR"])
        for state in ("Paused", "Playing"):
            sp.run(["wtype", "-M", "ctrl", "-s", "100", "-k", "p", "-s", "100", "-m", "ctrl"], check=True, timeout=4)
            for _ in range(30):
                if state in call("org.freedesktop.DBus.Properties.Get", iface, "PlaybackStatus"):
                    break
                time.sleep(.1)
            else:
                raise AssertionError("restored player did not enter " + state)
        print("Restored window accepted pause and resume", flush=True)
    call(iface+".Stop")
    assert len(attempts) == 4, attempts
    assert positions[-1] > seconds-15, positions[-1]
    steps = [b-a for a, b in zip(positions[41:], positions[42:])]
    assert min(steps) > 0, steps
    print(json.dumps(dict(desktop=os.environ["XDG_CURRENT_DESKTOP"], samples=len(samples),
                          connections=len(attempts), final_position=round(positions[-1], 2),
                          peak_rss=round(max(s[2] for s in samples), 2),
                          early=window(samples[5:25]), late=window(samples[-20:]),
                          intervals=[window(samples[i:i+30]) for i in range(0,len(samples)-29,30)])), flush=True)


with ThreadingHTTPServer(("127.0.0.1", 0), Radio) as server:
    threading.Thread(target=server.serve_forever, daemon=True).start()
    with sp.Popen([exe.resolve(), "-data", os.environ["XDG_DATA_HOME"], "-null", *(["-compact"] if compact else ["-expanded"]),
                   "-stream", f"http://127.0.0.1:{server.server_port}/test.mp3"]) as process:
        try:
            run(process)
        finally:
            process.terminate()
            process.wait(timeout=5)
