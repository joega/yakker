"""Test network changes in a new, isolated Linux user and network namespace."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import threading
import time

from audit import binary, validate_clip

# Never change the caller's interfaces. Only the newly created namespace
# contains our test loopback and disposable addresses.
namespace = os.readlink("/proc/self/ns/net")
if len(sys.argv) == 1:
    os.execvp("unshare", ["unshare", "--user", "--map-root-user", "--net",
                          sys.executable, "-B", __file__, namespace])
if namespace == sys.argv[1] or not sys.argv[1].startswith("net:["):
    raise RuntimeError("expected a private network namespace")
if subprocess.check_output(["ip", "-o", "link"], text=True).count("\n") != 1:
    raise RuntimeError("expected only a private loopback interface")

def ip(*args):
    subprocess.run(["ip", *args], check=True)


ip("link", "set", "lo", "up")
ip("addr", "add", "192.0.2.1/32", "dev", "lo")
work = Path(tempfile.mkdtemp(prefix="network-", dir=binary.parent))
print(work, flush=True)
fixture = (binary.parent / "tone.aac").read_bytes()
events = [threading.Event() for _ in range(4)]
finish = threading.Event()


class Station(BaseHTTPRequestHandler):
    count = 0

    def do_GET(self):
        index = Station.count
        Station.count += 1
        self.send_response(200)
        self.end_headers()
        if index < len(events):
            events[index].set()
        try:
            if index == 2:
                # Keep reads active with empty ID3 tags but produce no audio.
                while not finish.wait(0.25):
                    self.wfile.write(b"ID3\x04" + bytes(6))
            else:
                self.wfile.write(fixture * 2)
                finish.wait(45)  # open socket, no further bytes
        except (ConnectionResetError, BrokenPipeError):
            pass


server = ThreadingHTTPServer(("127.0.0.1", 0), Station)
threading.Thread(target=server.serve_forever, daemon=True).start()
url = f"http://127.0.0.1:{server.server_port}/"
with subprocess.Popen([binary, "-null", url], cwd=work, stdin=subprocess.PIPE,
                      text=True, env={"PATH": "/empty"}) as player:
    try:
        assert events[0].wait(5)
        time.sleep(2.5)
        for index, action, address in [(1, "del", "192.0.2.1"), (2, "add", "198.51.100.1")]:
            start = time.monotonic()
            ip("addr", action, address + "/32", "dev", "lo")
            assert events[index].wait(4), "missed interface change"
            print(f"PASS address {action} to fresh HTTP request in {time.monotonic()-start:.2f}s")
        print("pause", file=player.stdin, flush=True)
        assert events[3].wait(32), "no recovery from metadata-only stream"
        print("PASS stalled decoder triggered a fresh HTTP request")
        time.sleep(0.5)
        print("forward 1800", file=player.stdin, flush=True)
        print("status\nclip 2 switched.opus\nquit", file=player.stdin, flush=True)
        assert player.wait(timeout=6) == 0
        assert validate_clip(work / "switched.opus") > 0
        print("PASS non-silent clip after network and decoder recovery")
    finally:
        finish.set()
        if player.poll() is None:
            player.kill()
        server.shutdown()
        server.server_close()
