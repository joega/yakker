"""Compare the visible split player on isolated desktops, including its owner."""
from http.server import ThreadingHTTPServer
import json
import os
from pathlib import Path
from statistics import median
import subprocess as sp
import sys
import threading
import time

import compare

if Path.home() != Path(os.environ["XDG_RUNTIME_DIR"]):
    raise RuntimeError("use compositor.sh")
compare.audio = Path(sys.argv[1]).read_bytes()


def child(pid):
    for task in Path(f"/proc/{pid}/task").glob("*/children"):
        try:
            for candidate in task.read_text().split():
                if b"-gui-child" in Path(f"/proc/{candidate}/cmdline").read_bytes().split(b"\0"):
                    return int(candidate)
        except FileNotFoundError:
            continue
    raise RuntimeError("missing GUI")


def measure(exe, url):
    with sp.Popen([exe, "-null", "-expanded", "-split", "-stream", url, "-diagnostics"],
                  stdout=sp.PIPE, text=True) as owner:
        try:
            name = "org.mpris.MediaPlayer2.Yakker"
            sp.run(["gdbus", "wait", "--session", "--timeout", "10", name], check=True)
            sp.check_output(["gdbus", "call", "--session", "--dest", name, "--object-path",
                             "/org/mpris/MediaPlayer2", "--method", "org.mpris.MediaPlayer2.Player.Play"])
            time.sleep(6)
            gui = child(owner.pid)
            samples = []
            for _ in range(20):
                a, b = compare.sample(owner.pid), compare.sample(gui)
                samples.append((a[2], b[2], a[2]+b[2], a[3]+b[3]))
                time.sleep(.25)
            print(json.dumps(dict(binary=Path(exe).name, desktop=os.environ["XDG_CURRENT_DESKTOP"],
                                  **dict(zip(("owner", "gui", "rss", "pss"),
                                             (round(median(v), 2) for v in zip(*samples)))))), flush=True)
        finally:
            owner.terminate()
            out, _ = owner.communicate(timeout=6)
        if not any(int(line.split()[-1])>4*48000 for line in out.splitlines() if line.startswith("frames ")):
            raise RuntimeError("playback stalled")


with ThreadingHTTPServer(("127.0.0.1", 0), compare.Radio) as server:
    threading.Thread(target=server.serve_forever,daemon=True).start()
    for binary in sys.argv[2:]:
        measure(binary, f"http://127.0.0.1:{server.server_port}/radio.mp3")
