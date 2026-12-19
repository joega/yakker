"""Run on a dedicated display with a 128 kb/s MP3 fixture.

Pass staged UI names or absolute paths to extracted release executables.
"""
import gzip
import hashlib
import json
import os
from pathlib import Path
import selectors
import re
from statistics import median
import subprocess
import sys
import tempfile
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

build = Path(__file__).resolve().parents[2] / "build"
ticks = os.sysconf("SC_CLK_TCK")


class Radio(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-Type", "audio/mpeg")
        self.end_headers()
        t = time.monotonic()
        try:
            while True:
                for i in range(0, len(audio), 1600):
                    chunk = audio[i:i+1600]
                    self.wfile.write(chunk)
                    t += len(chunk) / 16000
                    time.sleep(max(0, t - time.monotonic()))
        except (ConnectionError, BrokenPipeError):
            pass


def sample(pid):
    proc = Path(f"/proc/{pid}")
    fields = (proc / "stat").read_text().split()
    mem = (proc / "smaps_rollup").read_text().splitlines()
    return (time.monotonic(), (int(fields[13])+int(fields[14]))/ticks,
            *(int(line.split()[1])/1024 for line in mem if line.startswith(("Rss:", "Pss:"))))


def measure(name):
    exe = Path(name)
    if exe.is_absolute():
        name = exe.name
    else:
        exe = build / "desktop" / ("yakker-" + name)
    data = exe.read_bytes()
    result = dict(ui=name, bytes=len(data), gzip=len(gzip.compress(data, 9)),
                  sha256=hashlib.sha256(data).hexdigest())
    with tempfile.TemporaryDirectory() as root:
        args = [exe, "-null", "-data", root, "-bench", "-stream",
                f"http://127.0.0.1:{server.server_port}/radio.mp3"]
        start = time.monotonic()
        with subprocess.Popen(args, stderr=subprocess.PIPE, text=True) as p:
            try:
                if os.environ.get("YAKKER_FRAME_TIMING"):
                    # First Gio layout, independently of compositor-specific IPC.
                    with selectors.DefaultSelector() as ready:
                        ready.register(p.stderr, selectors.EVENT_READ)
                        while ready.select(8):
                            line = p.stderr.readline()
                            if not line:
                                raise RuntimeError("exited before layout")
                            if "YAKKER_READY" in line:
                                break
                        else:
                            raise TimeoutError("first layout")
                    result["layout_ms"] = round(1000*(time.monotonic()-start))
                    result["desktop"] = os.environ.get("XDG_CURRENT_DESKTOP")
                else:
                    while p.poll() is None:
                        tree = subprocess.check_output(["swaymsg", "-rt", "get_tree"], text=True)
                        if re.search(r'"pid":\s*'+str(p.pid)+r'\b', tree):
                            result["map_ms"] = round(1000*(time.monotonic()-start))
                            break
                        if time.monotonic()-start > 6:
                            raise TimeoutError("window not mapped")
                        time.sleep(.005)
                # Keep sampling within the matching phases of benchmark.go.
                # Leave four seconds after transitions for the long runs.
                long_run = os.getenv("YAKKER_BENCH_LONG") == "1"
                phases = (("idle", 1.5, 3.5), ("live", 9, 4), ("expanded", 16.5, 3))
                if long_run:
                    phases = (("idle", 4, 20), ("live", 30, 30), ("expanded", 66, 30))
                    result["long"] = True
                for phase, offset, duration in phases:
                    time.sleep(max(0, start + offset - time.monotonic()))
                    if p.poll() is not None:
                        raise RuntimeError(p.stderr.read())
                    samples = [sample(p.pid)]
                    for _ in range(round(duration * 5)):
                        time.sleep(.2)
                        samples.append(sample(p.pid))
                    t, cpu, rss, pss = zip(*samples)
                    result[phase] = dict(rss=round(median(rss), 2), pss=round(median(pss), 2),
                                         cpu=round(100*(cpu[-1]-cpu[0])/(t[-1]-t[0]), 2))
                _, log = p.communicate(timeout=6)
                frames = [int(n) for n in re.findall(r"rendered=(\d+)", log)]
                minimum = (30 if long_run else 4) * 48000
                if (p.returncode or len(frames) != 3 or frames[1] < minimum
                        or frames[2] - frames[1] < (minimum if long_run else 1)):
                    raise RuntimeError(log)
                result["frames"] = frames
                print(json.dumps(result), flush=True)
            finally:
                if p.poll() is None:
                    p.kill()


if __name__ == "__main__":
    audio = Path(sys.argv[1]).read_bytes()
    assert audio
    with ThreadingHTTPServer(("127.0.0.1", 0), Radio) as server:
        threading.Thread(target=server.serve_forever, daemon=True).start()
        for ui in sys.argv[2:] or ["gio", "fyne", "fyne", "gio"]:
            measure(ui)
