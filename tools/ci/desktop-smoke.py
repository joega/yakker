"""Exercise the packaged Gio executable against a paced, offline MP3 stream."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
import json
import os
import queue
import re
import subprocess
import sys
import tempfile
import threading
import time

# Scope the long exercise to this process and its children. Other packaged
# tests rely on the normal 20-second duration.
if os.getenv("YAKKER_MEASURE_VISIBLE") == "1":
    os.environ["YAKKER_BENCH_LONG"] = "1"
long_run = os.getenv("YAKKER_BENCH_LONG") == "1"
profile = sys.argv[1:2] == ["--windows-profile"]
timeout = 190 if profile else 150 if long_run else 75
audio = (Path(__file__).parent / "tone.mp3").read_bytes()


class Station(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-Type", "audio/mpeg")
        self.end_headers()
        deadline = time.monotonic()
        try:
            while True:
                for start in range(0, len(audio), 1600):
                    block = audio[start:start+1600]
                    self.wfile.write(block)
                    deadline += len(block) / 16000
                    time.sleep(max(0, deadline-time.monotonic()))
        except ConnectionError:
            pass


def run(exe, url, data, build, trial):
    from visible_metrics import find_gui, sample, summarize

    events = queue.Queue()
    started = time.monotonic()
    process = subprocess.Popen([exe, "-bench", "-null", "-data", data, "-stream", url],
                               stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                               text=True, errors="replace")

    def read():
        for line in process.stdout:
            events.put((time.monotonic(), line))
        events.put((time.monotonic(), None))

    threading.Thread(target=read, daemon=True).start()
    deadline = started + timeout
    rendered = []
    rows = []
    metrics = {"build": build, "trial": trial}
    names = ("idle", "compact", "expanded")
    if profile:
        names += ("rewound",)
    gui = None
    next_sample = deadline
    try:
        while time.monotonic() < deadline:
            try:
                stamp, line = events.get(timeout=max(0, next_sample - time.monotonic()))
            except queue.Empty:
                if time.monotonic() >= deadline:
                    raise subprocess.TimeoutExpired(process.args, timeout)
                if gui is None:
                    gui = find_gui(process)
                    metrics["gui_pid"] = gui
                rows.append(sample(process.pid, gui))
                next_sample = time.monotonic() + (1 if long_run else 0.25)
                if next_sample >= phase_start + ((24 if not rendered else 34) if long_run else 5):
                    next_sample = deadline
                continue
            if line is None:
                break
            print(line, end="", flush=True)
            match = re.search(r"PHASE (\d+) rendered=(\d+)", line)
            if "YAKKER_READY" in line:
                if "ready_ms" in metrics:
                    raise RuntimeError("unexpected GUI restart")
                metrics["ready_ms"] = round((stamp - started) * 1000)
            elif line.startswith("YAKKER_SUBMITTED"):
                metrics["submitted_ms"] = round((stamp - started) * 1000)
                continue
            elif match:
                index = len(rendered)
                if "ready_ms" not in metrics or index >= len(names) or int(match[1]) != index + 1:
                    raise RuntimeError("unexpected benchmark phase: " + line)
                rendered.append(int(match[2]))
                if build:
                    summary = summarize(rows)
                    if long_run and summary["seconds"] < (16 if index == 0 else 26):
                        raise RuntimeError("incomplete steady CPU measurement")
                    if profile:
                        ui, elapsed, lag = map(int, re.search(
                            r"ui=(\d+) elapsed_ms=(\d+) lag_ms=(-?\d+)", line).groups())
                        if ui < 1 or elapsed <= 0 or (index in (1, 2) and abs(lag) > 2000) or (
                                index == 3 and not 14000 <= lag <= 22000):
                            raise RuntimeError(f"invalid presentation or delay: {line}")
                        summary.update(ui_frames=ui, ui_fps=round(ui * 1000 / elapsed, 3), lag_ms=lag)
                    metrics[names[index]] = dict(summary, rendered=rendered[-1])
            else:
                continue
            # Omit startup, resize and the initial heap release.
            phase_start = stamp
            rows = []
            next_sample = stamp + (4 if long_run else 1.5) if build and len(rendered) < len(names) else deadline
        else:
            raise subprocess.TimeoutExpired(process.args, timeout)
        process.wait(timeout=max(0, deadline - time.monotonic()))
    finally:
        if process.poll() is None:
            process.kill()
            process.wait()
    if process.returncode:
        raise subprocess.CalledProcessError(process.returncode, process.args)
    if len(rendered) != len(names):
        raise SystemExit("Gio did not complete the idle, playback and expanded phases")
    _, live, expanded = rendered[:3]
    if profile and rendered[3] - expanded < 30*48000:
        raise RuntimeError("delayed playback stalled")
    if long_run and ("submitted_ms" not in metrics or min(live, expanded-live) < 30*48000):
        raise SystemExit("missing first frame or stalled long playback")
    if live < 4*48000 or expanded <= live:
        raise SystemExit("audio failed to advance through expansion and rewind")
    if build:
        print("VISIBLE", json.dumps(metrics), flush=True)


if profile:
    if not long_run or len(sys.argv) != 4:
        raise SystemExit("Windows profiling requires a long run and two diagnostic builds")
    del sys.argv[1]
if len(sys.argv) not in (2, 3):
    raise SystemExit("usage: desktop-smoke.py CANDIDATE [BASELINE]")
candidate = Path(sys.argv[1]).resolve()
# Manual long runs can measure a packaged candidate without checking out
# a historical build. Keep the normal short smoke test free of OS probes.
runs = [("candidate" if long_run else None, candidate)]
if len(sys.argv) == 3:
    # ABBA balances drift during the run. Start each process with fresh settings.
    pair = [("baseline", Path(sys.argv[2]).resolve()), ("candidate", candidate)]
    if profile:
        pair.reverse()  # BAAB balances the packaged ABBA run.
    runs = pair + pair[::-1]
    if not long_run:
        runs += pair[::-1] + pair

with ThreadingHTTPServer(("127.0.0.1", 0), Station) as server:
    threading.Thread(target=server.serve_forever, daemon=True).start()
    url = f"http://127.0.0.1:{server.server_port}/radio.mp3"
    try:
        for trial, (build, exe) in enumerate(runs, 1):
            with tempfile.TemporaryDirectory() as data:
                run(exe, url, data, build, trial)
    finally:
        server.shutdown()
