"""Fill the normal 30-minute history quickly, then measure paced playback."""
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import selectors
from statistics import median
import subprocess as sp
import sys
import threading
import time

from compare import sample
from graphics import footprint

exe = Path(sys.argv[1]).resolve()
audio = Path(sys.argv[2]).read_bytes()
assert 31000 <= len(audio) <= 33500
assert Path.home() == Path(os.environ["XDG_RUNTIME_DIR"])
name = "org.mpris.MediaPlayer2.Yakker"


class Feed(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-Type", "audio/mpeg")
        self.end_headers()
        try:
            for _ in range(920):
                self.wfile.write(audio)
            deadline = time.monotonic()
            while True:
                for offset in range(0, len(audio), 1600):
                    chunk = audio[offset:offset+1600]
                    self.wfile.write(chunk)
                    deadline += len(chunk)/16000
                    time.sleep(max(0, deadline-time.monotonic()))
        except ConnectionError:
            pass


def command(method, *args):
    sp.run(["gdbus", "call", "--session", "--dest", name, "--object-path",
            "/org/mpris/MediaPlayer2", "--method", name.rsplit(".", 1)[0]+".Player."+method,
            "--", *args], check=True, timeout=5, stdout=sp.DEVNULL)


def measure(p):
    sp.run(["gdbus", "wait", "--session", "--timeout", "12", name], check=True)
    command("Play")
    with selectors.DefaultSelector() as reader:
        reader.register(p.stdout, selectors.EVENT_READ)

        def counters():
            assert reader.select(12), "missing playback report"
            line = p.stdout.readline()
            assert line.startswith("frames "), line
            return [int(v)/48000 for v in line.split()[1:]]

        deadline = time.monotonic() + 90
        while True:
            end, pos, played = counters()
            if end > 1800:
                break
            assert time.monotonic() < deadline
        command("Seek", "1800000000")
        end, pos, played = counters()
        assert end-pos < 2
        command("Seek", "-10000000")
        end, pos, previous = counters()
        assert 8 < end-pos < 12 and previous > played
        samples = [sample(p.pid)]
        for _ in range(40):
            time.sleep(.25)
            samples.append(sample(p.pid))
        t, cpu, rss, pss = zip(*samples)
        end, pos, played = counters()
        assert 8 < end-pos < 12 and played > previous+4
        print(json.dumps(dict(received=end, behind=end-pos, rss=round(median(rss), 2),
                              pss=round(median(pss), 2), cpu=round(100*(cpu[-1]-cpu[0])/(t[-1]-t[0]), 2),
                              **footprint(p.pid, exe))), flush=True)
        command("Stop")


with ThreadingHTTPServer(("127.0.0.1", 0), Feed) as server:
    threading.Thread(target=server.serve_forever, daemon=True).start()
    with sp.Popen([exe, "-null", "-diagnostics", *sys.argv[3:], "-stream",
                   f"http://127.0.0.1:{server.server_port}/radio.mp3"], stdout=sp.PIPE, text=True) as player:
        try:
            measure(player)
        finally:
            player.terminate()
            player.wait(timeout=5)
