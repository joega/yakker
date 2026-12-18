"""Exercise a packaged Mac player offline and measure its whole process with BSD ps."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import queue
from statistics import median
import subprocess
import sys
import tempfile
import threading
import time

PHASES = ("visible", "hidden", "recording", "restored", "quit")
TONE = Path(__file__).with_name("tone.mp3").read_bytes()


class Station(BaseHTTPRequestHandler):
    def do_GET(self):
        with self.server.lock:
            self.server.connections.append(time.monotonic())
            first = len(self.server.connections) == 1
        start = time.monotonic()
        sent = 0
        try:
            self.send_response(200)
            self.send_header("Content-Type", "audio/mpeg")
            self.end_headers()
            while True:
                for offset in range(0, len(TONE), 1600):
                    block = TONE[offset:offset+1600]
                    self.wfile.write(block)
                    sent += len(block)
                    time.sleep(max(0, start + sent / 16000 - time.monotonic()))
                    if first and self.server.disconnect.is_set():
                        self.server.dropped = time.monotonic()
                        return  # premature EOF on the live connection
        except ConnectionError:
            pass


def sample(pid):
    # BSD ps time is accumulated CPU (minutes:seconds.hundredths), unlike
    # %cpu which includes the preceding window's weighted history.
    output = subprocess.check_output(
        ["ps", "-p", str(pid), "-o", "rss=", "-o", "time="], text=True, timeout=4,
        env={**os.environ, "LC_ALL": "C"})
    rss, elapsed = output.split()
    cpu = 0.0
    for part in elapsed.split(":"):
        cpu = cpu * 60 + float(part)
    return time.monotonic(), int(rss) / 1024, cpu


def report(samples):
    baseline = None
    for name, rows in samples.items():
        if len(rows) < 3:
            raise RuntimeError(f"too few ps samples for {name}: {len(rows)}")
        start, _, before = rows[0]
        end, _, after = rows[-1]
        rss = median(row[1] for row in rows)
        cpu = 100 * (after - before) / (end - start)
        if baseline is None:
            baseline = rss, cpu
        print(f"MACMETRIC {name} samples={len(rows)} seconds={end-start:.2f} "
              f"rss_median_mib={rss:.2f} cpu_pct_one_core={cpu:.2f} "
              f"vs_visible_mib={rss-baseline[0]:+.2f} vs_visible_cpu_pp={cpu-baseline[1]:+.2f}")


def check_recording(data):
    library = Path(data) / "yakker-go" / "recordings.json"
    rows = json.loads(library.read_text())["recordings"]
    if len(rows) != 1:
        raise RuntimeError(f"expected one background recording, got {len(rows)}")
    item = rows[0]
    path = Path(item["folder"]) / item["filename"]
    if (item["status"] not in ("complete", "partial") or item["durationSeconds"] < 4
            or path.suffix != ".opus" or path.stat().st_size != item["bytes"]):
        raise RuntimeError(f"unfinished background recording: {item}")
    with path.open("rb") as f:
        header = f.read(256)
    if not header.startswith(b"OggS") or b"OpusHead" not in header:
        raise RuntimeError("missing Ogg Opus header")
    print(f'MACRECORD {item["durationSeconds"]:.2f}s {item["bytes"]} bytes {item["status"]}')


def monitor(process, server):
    lines = queue.Queue()

    def read():
        for line in process.stdout:
            lines.put((time.monotonic(), line.rstrip()))
        lines.put((time.monotonic(), None))

    threading.Thread(target=read, daemon=True).start()
    samples = {phase: [] for phase in PHASES[:-1]}
    markers = {}
    played = {"hidden": [], "recording": []}
    phase = None
    end = time.monotonic() + 110
    next_sample = end
    while True:
        now = time.monotonic()
        if now >= end:
            raise RuntimeError(f"background QA timed out during {phase}")
        if now >= next_sample and process.poll() is None:
            try:
                samples[phase].append(sample(process.pid))
            except subprocess.CalledProcessError:
                if process.poll() is None:
                    raise
            next_sample = now + 0.5
        try:
            stamp, line = lines.get(timeout=max(0, min(next_sample, end) - time.monotonic()))
        except queue.Empty:
            continue
        if line is None:
            break
        print(line, flush=True)
        if line.startswith("MACQA "):
            phase = line.split(maxsplit=1)[1]
            if len(markers) >= len(PHASES) or phase != PHASES[len(markers)]:
                raise RuntimeError(f"unexpected phase {line} after {list(markers)}")
            markers[phase] = stamp
            if phase == "hidden":
                server.disconnect.set()
            next_sample = stamp + 1 if phase != "quit" else end
        elif line.startswith("frames ") and phase in played:
            played[phase].append(int(line.split()[3]))
    if process.wait(timeout=4) or tuple(markers) != PHASES:
        raise RuntimeError(f"exit {process.returncode}, observed {list(markers)}")
    report(samples)
    with server.lock:
        connections = list(server.connections)
    if (not server.dropped or len(connections) < 3
            or not markers["hidden"] <= server.dropped <= connections[1] < markers["recording"]):
        raise RuntimeError(f"live reconnect or separate recording missing: {connections}")
    if not all(played.values()) or played["recording"][-1] - played["hidden"][0] < 4 * 48000:
        raise RuntimeError(f"playback stalled while hidden: {played}")
    print(f"MACRECOVERY reconnect_s={connections[1]-server.dropped:.2f} "
          f'hidden_played_s={(played["recording"][-1]-played["hidden"][0])/48000:.2f}')


def main(exe):
    with tempfile.TemporaryDirectory() as data, ThreadingHTTPServer(("127.0.0.1", 0), Station) as server:
        server.lock = threading.Lock()
        server.connections = []
        server.dropped = None
        server.disconnect = threading.Event()
        threading.Thread(target=server.serve_forever, daemon=True).start()
        url = f"http://127.0.0.1:{server.server_port}/radio.mp3"
        try:
            with subprocess.Popen([exe, "-bench", "-null", "-data", data, "-stream", url, "-diagnostics"],
                                  env={**os.environ, "YAKKER_MAC_BACKGROUND_QA": "1"},
                                  text=True, errors="replace", stdout=subprocess.PIPE,
                                  stderr=subprocess.STDOUT) as process:
                try:
                    monitor(process, server)
                finally:
                    if process.poll() is None:
                        process.kill()
        finally:
            server.shutdown()
        check_recording(data)


if __name__ == "__main__":
    main(Path(sys.argv[1]).resolve())
