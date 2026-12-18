"""Accelerated full-buffer check with a short, repeatable ADTS or MP3 fixture."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
import re
import subprocess
import argparse
import tempfile
import threading
import time

from audit import binary, validate_clip

parser = argparse.ArgumentParser()
parser.add_argument("fixture", type=Path)
parser.add_argument("--windows", type=int, default=1, help="number of 30-minute histories to ingest")
args = parser.parse_args()
if args.windows < 1:
    parser.error("--windows must be positive")
fixture = args.fixture.read_bytes()
root = Path(tempfile.mkdtemp(prefix="soak-", dir=binary.parent))
print(root, flush=True)
finished = threading.Event()
sent = threading.Event()


class Stream(BaseHTTPRequestHandler):
    attempts = 0

    def do_GET(self):
        Stream.attempts += 1
        self.send_response(200)
        self.end_headers()
        try:
            self.wfile.write(fixture)
            if Stream.attempts == 1:
                return  # force a disconnect and a new HTTP request
            for _ in range(910 * args.windows):
                self.wfile.write(fixture)
            sent.set()
            finished.wait(180)
        except (ConnectionResetError, BrokenPipeError):
            pass


server = ThreadingHTTPServer(("127.0.0.1", 0), Stream)
threading.Thread(target=server.serve_forever, daemon=True).start()
url = f"http://127.0.0.1:{server.server_port}/"
with subprocess.Popen([binary, "-null", url], cwd=root, text=True, stdin=subprocess.PIPE,
                      stdout=subprocess.PIPE, env={"PATH": "/empty"}) as player:
    def send(command):
        print(command, file=player.stdin, flush=True)

    def status():
        send("status")
        for line in player.stdout:
            if "buffered," in line:
                return line.strip()
            print(line.strip(), flush=True)
        raise RuntimeError("player exited")

    try:
        send("pause")
        deadline = time.monotonic() + 180 * args.windows
        while not status().startswith("1800.0s buffered"):
            assert time.monotonic() < deadline, "buffer did not fill"
            time.sleep(0.25)
        assert sent.wait(180 * args.windows), "fixture transmission timed out"
        # Wait for the decoder to drain the socket and enter its read loop.
        previous = None
        while True:
            current = status().split("cpu_s=")[-1].split()[0]
            if previous is not None and float(current) - previous < 0.05:
                break
            assert time.monotonic() < deadline, "decoder did not settle"
            previous = float(current)
            time.sleep(0.5)
        assert Stream.attempts == 2, "unexpected reconnect count"
        send("forward 1800")
        send("back 1800")
        oldest = status()
        print(oldest)
        assert "1800.0s behind live" in oldest
        send("forward 2")
        send("clip 2 oldest.opus")
        status()  # wait for the export before timing playback
        send("resume")
        time.sleep(0.6)
        replay = status()
        print(replay)
        assert float(re.search(r"([0-9.]+)s rendered", replay)[1]) > 0
        peak = validate_clip(root / "oldest.opus")
        assert peak > 0
        send("live")
        live = status()
        assert float(re.search(r"([0-9.]+)s behind", live)[1]) < 1
        print("PASS", live, "clip_peak", peak)
    finally:
        finished.set()
        if player.poll() is None:
            send("quit")
            player.wait(timeout=5)
        server.shutdown()
