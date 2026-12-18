"""Exercise a packaged Mac player offline and measure owner and GUI processes with BSD ps."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import queue
import signal
from statistics import median
import subprocess
import sys
import tempfile
import threading
import time

SOAK = os.getenv("YAKKER_DESKTOP_SOAK") == "1"
CAPTURE = 35 * 60 if SOAK else 12
PHASES = ("visible", "hidden", "recording", "restored", "crash", "recovered", "quit")
WINDOWS = ("visible", "restored", "recovered")
TONE = Path(__file__).with_name("tone.mp3").read_bytes()


class Station(BaseHTTPRequestHandler):
    def do_GET(self):
        with self.server.lock:
            self.server.connections.append(time.monotonic())
            request = len(self.server.connections)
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
                    if request == 1 and self.server.disconnect.is_set():
                        self.server.dropped = time.monotonic()
                        return  # premature EOF on the live connection
                    # After the first forced reconnect, connection three
                    # belongs to the independent, uninterrupted recorder.
                    if SOAK and request != 3 and time.monotonic() - start >= 300:
                        with self.server.lock:
                            self.server.outages.append(time.monotonic())
                        return
        except ConnectionError:
            pass


def ps(*args):
    return subprocess.check_output(["ps", *args], text=True, timeout=4,
                                   env={**os.environ, "LC_ALL": "C"})


def sample(owner, phase):
    # Read PID, PPID and both counters from one BSD ps snapshot. Only stable
    # phases are sampled so a process replacement cannot reset CPU accounting.
    pids = []
    cpu = rss = owner_rss = 0
    for line in ps("-ax", "-o", "pid=", "-o", "ppid=", "-o", "rss=", "-o", "time=").splitlines():
        pid, parent, memory, elapsed = line.split()
        if int(pid) == owner:
            owner_rss = int(memory)
        elif int(parent) == owner:
            pids.append(int(pid))
        else:
            continue
        rss += int(memory)
        # 'time' is cumulative minutes:seconds.hundredths. %cpu includes the
        # preceding phase, so use the change in CPU time per wall second.
        seconds = 0.0
        for part in elapsed.split(":"):
            seconds = seconds * 60 + float(part)
        cpu += seconds
    if not owner_rss or len(pids) != int(phase in WINDOWS):
        raise RuntimeError(f"{phase}: invalid owner RSS {owner_rss} or child set {pids}")
    return time.monotonic(), rss / 1024, cpu, owner_rss / 1024, pids[0] if pids else None


def verify_gui(process, gui):
    # Look up only our own disposable UI's command line. Check parent,
    # executable and private library afresh before injecting a crash.
    parent, args = ps("-ww", "-p", str(gui), "-o", "ppid=", "-o", "command=").strip().split(None, 1)
    exe, sep, flags = args.partition(" -gui-child ")
    data = process.args[process.args.index("-data") + 1]
    if (process.poll() is not None or int(parent) != process.pid or not sep
            or not os.path.samefile(exe, process.args[0]) or not flags.startswith("-data ")
            or not os.path.samefile(flags[6:], data)):
        raise RuntimeError(f"unverified Yakker GUI {gui}")


def report(samples):
    baseline = None
    for name, rows in samples.items():
        if len(rows) < 3:
            raise RuntimeError(f"too few ps samples for {name}: {len(rows)}")
        start, _, before, _, gui = rows[0]
        end, _, after, _, _ = rows[-1]
        owner = median(row[3] for row in rows)
        rss = median(row[1] for row in rows)
        cpu = 100 * (after - before) / (end - start)
        if baseline is None:
            baseline = rss, cpu
        print(f"MACMETRIC {name} samples={len(rows)} seconds={end-start:.2f} "
              f"owner_median_mib={owner:.2f} gui_pid={gui or 0} "
              f"rss_median_mib={rss:.2f} cpu_pct_one_core={cpu:.2f} "
              f"vs_visible_mib={rss-baseline[0]:+.2f} vs_visible_cpu_pp={cpu-baseline[1]:+.2f}")


def check_recording(data):
    library = Path(data) / "yakker-go" / "recordings.json"
    rows = json.loads(library.read_text())["recordings"]
    if len(rows) != 1:
        raise RuntimeError(f"expected one background recording, got {len(rows)}")
    item = rows[0]
    path = Path(item["folder"]) / item["filename"]
    if (item["status"] not in ("complete", "partial") or item["durationSeconds"] < max(27, CAPTURE * .98 + 15)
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
    samples = {phase: [] for phase in PHASES if phase not in ("crash", "quit")}
    guis = set()
    markers = {}
    played = {key: [] for key in ("hidden", "recording", "restored", "recovered")}
    phase = None
    end = time.monotonic() + CAPTURE + 100
    next_sample = end
    while True:
        now = time.monotonic()
        if now >= end:
            raise RuntimeError(f"background QA timed out during {phase}")
        if now >= next_sample and process.poll() is None:
            row = sample(process.pid, phase)
            gui = row[4]
            rows = samples[phase]
            if gui and not rows:
                verify_gui(process, gui)
                if gui in guis:
                    raise RuntimeError(f"{phase} reused GUI process {gui}")
                guis.add(gui)
            elif rows and gui != rows[0][4]:
                raise RuntimeError(f"{phase} unexpectedly replaced GUI")
            rows.append(row)
            # Leave room for the next transition while the OS reaps a GUI.
            if SOAK and phase == "recording":
                next_sample = now + 30 if now - markers[phase] < CAPTURE - 35 else end
            else:
                next_sample = now + 0.5 if now - markers[phase] < 6 else end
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
            if phase == "crash":
                gui = samples["restored"][-1][4]
                verify_gui(process, gui)
                os.kill(gui, signal.SIGKILL)
            next_sample = stamp + 1 if phase in samples else end
        elif line.startswith("frames ") and phase in played:
            played[phase].append(int(line.split()[3]))
    if process.wait(timeout=4) or tuple(markers) != PHASES:
        raise RuntimeError(f"exit {process.returncode}, observed {list(markers)}")
    report(samples)
    with server.lock:
        connections = list(server.connections)
        outages = list(server.outages)
    if SOAK and (len(outages) < 6 or any(not 0 <= start - drop < 15
                                        for start, drop in zip(connections[3:], outages))):
        raise RuntimeError(f"missing or slow recovery: {connections}, {outages}")
    if (not server.dropped or len(connections) != 3 + len(outages)
            or not markers["hidden"] <= server.dropped <= connections[1] < markers["recording"]):
        raise RuntimeError(f"live reconnect or separate recording missing: {connections}")
    if not all(played.values()) or played["recording"][-1] - played["hidden"][0] < 4 * 48000:
        raise RuntimeError(f"playback stalled while hidden: {played}")
    if SOAK:
        frames = played["recording"]
        seconds = (frames[-1] - frames[0]) / 48000
        if seconds < CAPTURE * .97 or any(b <= a for a, b in zip(frames, frames[1:])):
            raise RuntimeError(f"stalled recording-phase playback: {seconds}s")
        print(f"MACSOAK playback_s={seconds:.2f} checkpoints={len(frames)}")
    after_crash = (played["recovered"][-1] - played["restored"][-1]) / 48000
    if after_crash < 2:
        raise RuntimeError(f"playback failed to advance across GUI crash: {played}")
    print(f"MACGUI distinct_pids={len(guis)} recovery_s={markers['recovered']-markers['crash']:.2f} "
          f"played_across_restart_s={after_crash:.2f} requests={len(connections)}")
    print(f"MACRECOVERY reconnect_s={connections[1]-server.dropped:.2f} "
          f'hidden_played_s={(played["recording"][-1]-played["hidden"][0])/48000:.2f}')


def main(exe):
    with tempfile.TemporaryDirectory() as data, ThreadingHTTPServer(("127.0.0.1", 0), Station) as server:
        server.lock = threading.Lock()
        server.connections = []
        server.outages = []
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
