#!/usr/bin/env python3
"""Compare the shipped 1.11 controller and headless 2.0 Quickshell path on Linux."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from statistics import median
import hashlib
import json
import os
import queue
import shutil
import signal
import subprocess
import sys
import tarfile
import tempfile
import threading
import time

ROOT = Path(__file__).resolve().parents[3]
ARCHIVE = ROOT / "dist/yakker-1.11.0-linux-amd64.tar.gz"
SHA256 = "43dbb9fcd021fc48ee1304eb575cb2d4c992645182fafd4ebb4431c4fa45ffe1"
DESKTOP = ROOT / "build/desktop/yakker-gio"
TONE = (ROOT / "tools/ci/tone.mp3").read_bytes()
TICKS = os.sysconf("SC_CLK_TCK")


class Station(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-Type", "audio/mpeg")
        self.end_headers()
        deadline = time.monotonic()
        try:
            while True:
                for start in range(0, len(TONE), 1600):
                    block = TONE[start:start+1600]
                    self.wfile.write(block)
                    deadline += len(block) / 16000
                    time.sleep(max(0, deadline - time.monotonic()))
        except ConnectionError:
            pass


def processes(pid):
    # The desktop owner calls setsid but remains a child of the client.
    result = {pid}
    for file in Path(f"/proc/{pid}/task").glob("*/children"):
        try:
            for child in file.read_text().split():
                result.update(processes(int(child)))
        except (FileNotFoundError, ProcessLookupError):
            pass
    return result


def sample(pid):
    cpu, pss = 0, 0
    pids = processes(pid)
    for child in pids:
        proc = Path(f"/proc/{child}")
        ticks = (proc / "stat").read_text().rsplit(")", 1)[1].split()
        cpu += int(ticks[11]) + int(ticks[12])
        pss += next(int(s.split()[1]) for s in (proc / "smaps_rollup").read_text().splitlines()
                    if s.startswith("Pss:"))
    return pids, cpu, pss / 1024


def measure(process, playing, desktop):
    start = time.monotonic()
    pids, first, _ = sample(process.pid)
    if len(pids) != (2 if playing or desktop else 1):
        raise RuntimeError(f"unexpected processes {pids}")
    rows = []
    for i in range(1, 13):
        time.sleep(max(0, start+i-time.monotonic()))
        current, cpu, pss = sample(process.pid)
        if current != pids:
            raise RuntimeError("player process changed during measurement")
        rows.append(pss)
    elapsed = time.monotonic() - start
    return dict(pss_mib=round(median(rows), 2), peak_mib=round(max(rows), 2),
                cpu_pct=round((cpu-first) * 100 / TICKS / elapsed, 3),
                processes=len(pids), seconds=round(elapsed, 3))


def trial(home, desktop):
    with ThreadingHTTPServer(("127.0.0.1", 0), Station) as station:
        threading.Thread(target=station.serve_forever, daemon=True).start()
        url = f"http://127.0.0.1:{station.server_port}/tone.mp3"
        if desktop:
            exe = home / "yakker-gio"
            shutil.copy2(DESKTOP, exe)
            cmd = [exe, "-quickshell", "-null", "-stream", url]
        else:
            if hashlib.sha256(ARCHIVE.read_bytes()).hexdigest() != SHA256:
                raise RuntimeError("unexpected release checksum")
            with tarfile.open(ARCHIVE) as archive:
                archive.extractall(home, filter="data")
            directory = home / "yakker"
            stations = directory / "stations.json"
            fixture = dict(id="fixture", name="Test stream", subtitle="Local", streamUrl=url)
            stations.write_text(json.dumps([fixture, *json.loads(stations.read_text())]))
            mpv = home / "mpv"
            mpv.write_text('#!/bin/sh\nexec /usr/bin/mpv --ao=null "$@"\n')
            mpv.chmod(0o700)
            os.environ["PATH"] = str(home) + ":" + os.environ["PATH"]
            cmd = [directory / "yakker-controller"]

        events = queue.Queue()
        process = subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                   text=True, cwd=home)

        def drain():
            for line in process.stdout:
                events.put(json.loads(line))
            events.put(None)

        threading.Thread(target=drain, daemon=True).start()

        def command(action, serial, ready=lambda s: True, **fields):
            print(json.dumps(dict(serial=serial, action=action, **fields)),
                  file=process.stdin, flush=True)
            deadline = time.monotonic() + 15
            while time.monotonic() < deadline:
                state = events.get(timeout=max(.1, deadline-time.monotonic()))
                if state is None or state.get("error"):
                    raise RuntimeError(state and state["error"])
                if state.get("serial", 0) >= serial and ready(state):
                    return state
            raise RuntimeError(f"timed out on {action}")

        try:
            kind = "desktop" if desktop else "legacy"
            state = command("configure", 1, stationId="fixture", bufferMinutes=30)
            if state["bufferMinutes"] != 30 or state["station"]["id"] != "fixture":
                raise RuntimeError("wrong fixture or rewind configuration")
            time.sleep(2)
            print(kind, "idle", measure(process, False, desktop), flush=True)
            command("play", 2, lambda s: s["state"] == "playing")
            time.sleep(3)
            begin = command("status", 3)
            result = measure(process, True, desktop)
            end = command("status", 4)
            elapsed = end["position"]-begin["position"]
            if end["state"] != "playing" or not 9 < elapsed < 15:
                raise RuntimeError(f"playback did not advance: {elapsed}")
            print(kind, "playing", result, "playhead_delta", round(elapsed, 2), flush=True)
        finally:
            # Terminate only the isolated descendants before closing the relay.
            for pid in processes(process.pid)-{process.pid}:
                try:
                    os.kill(pid, signal.SIGTERM)
                except ProcessLookupError:
                    pass
            process.stdin.close()
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait()
            station.shutdown()


if __name__ == "__main__":
    if len(sys.argv) == 1:
        for kind in ("legacy", "desktop"):
            with tempfile.TemporaryDirectory(prefix="yakker-qs-") as home:
                env = dict(HOME=home, PATH="/usr/bin:/bin", LANG="C.UTF-8", XDG_RUNTIME_DIR=home)
                subprocess.run(["dbus-run-session", "--", sys.executable, __file__, kind],
                               env=env, check=True, timeout=75)
    elif sys.argv[1] in ("legacy", "desktop") and os.environ.get("XDG_RUNTIME_DIR") == os.environ["HOME"] and Path.home().name.startswith("yakker-qs-"):
        trial(Path.home(), sys.argv[1] == "desktop")
