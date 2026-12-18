"""Exercise the real PulseAudio route with generated silence on a private display."""
from http.server import ThreadingHTTPServer
import json
import os
from pathlib import Path
import re
import subprocess as sp
import sys
import threading
import time

import compare

assert os.environ["HOME"] == os.environ["XDG_RUNTIME_DIR"]
assert os.environ["PULSE_SERVER"].startswith("unix:/")
# Encode silence only. Never send the tone or live radio to physical outputs.
compare.audio = sp.check_output(["lame", "--silent", "-r", "-s", "44.1", "-b", "128",
                                 "-t", "-", "-"], input=bytes(44100*4*2))


def pulse(kind):
    return json.loads(sp.check_output(["pactl", "-f", "json", "list", kind], timeout=4))


def verify(proc):
    name = "org.mpris.MediaPlayer2.Yakker"
    sp.run(["gdbus", "wait", "--session", "--timeout", "10", name], check=True)
    owner = sp.check_output(["gdbus", "call", "--session", "--dest", "org.freedesktop.DBus",
                             "--object-path", "/org/freedesktop/DBus", "--method",
                             "org.freedesktop.DBus.GetConnectionUnixProcessID", name], text=True)
    pid = int(re.search(r"uint32 (\d+)", owner)[1])
    assert pid == proc.pid
    sp.run(["gdbus", "call", "--session", "--dest", name, "--object-path",
            "/org/mpris/MediaPlayer2", "--method", "org.mpris.MediaPlayer2.Player.Play"], check=True)
    time.sleep(4)
    inputs = [i for i in pulse("sink-inputs") if str(i["properties"].get("application.process.id")) == str(pid)]
    assert inputs and not inputs[0]["corked"], "no active output for the player"
    sink = next(s for s in pulse("sinks") if s["index"] == inputs[0]["sink"])
    assert sink["state"] == "RUNNING"
    print("Output", sink["name"], sink["sample_specification"], flush=True)
    for fd in Path(f"/proc/{pid}/fdinfo").iterdir():
        try:
            details = fd.read_text()
        except FileNotFoundError:
            continue
        if "drm-driver" in details:
            print([s for s in details.splitlines() if s.startswith(("drm-driver", "drm-engine-gfx"))])
    time.sleep(8)
    proc.terminate()
    out, _ = proc.communicate(timeout=6)
    played = [int(line.split()[3]) for line in out.splitlines() if line.startswith("frames ")]
    assert len(played) >= 2 and played[-1] >= 8*48000, played
    print("PASS output frames", played)


with ThreadingHTTPServer(("127.0.0.1", 0), compare.Radio) as server:
    threading.Thread(target=server.serve_forever, daemon=True).start()
    with sp.Popen([Path(sys.argv[1]).resolve(), "-diagnostics", "-expanded", "-stream",
                   f"http://127.0.0.1:{server.server_port}/silent.mp3"], stdout=sp.PIPE, text=True) as proc:
        try:
            verify(proc)
        finally:
            if proc.poll() is None:
                proc.kill()
