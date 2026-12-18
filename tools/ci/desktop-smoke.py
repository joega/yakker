"""Exercise the packaged Gio executable against a paced, offline MP3 stream."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import threading
import time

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


with tempfile.TemporaryDirectory() as data, ThreadingHTTPServer(("127.0.0.1", 0), Station) as server:
    threading.Thread(target=server.serve_forever, daemon=True).start()
    url = f"http://127.0.0.1:{server.server_port}/radio.mp3"
    try:
        run = subprocess.run([Path(sys.argv[1]).resolve(), "-bench", "-null", "-data", data,
                              "-stream", url], stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                             timeout=75, text=True, errors="replace")
    finally:
        server.shutdown()
    print(run.stdout)
    run.check_returncode()
    phases = re.findall(r"PHASE (\d+) rendered=(\d+)", run.stdout)
    if "YAKKER_READY" not in run.stdout or [p for p, _ in phases] != ["1", "2", "3"]:
        raise SystemExit("Gio did not complete the idle, playback and expanded phases")
    _, live, expanded = [int(n) for _, n in phases]
    if live < 4*48000 or expanded <= live:
        raise SystemExit("audio failed to advance through expansion and rewind")
