"""Compare Windows builds on one isolated Wine/Xvfb display with a 128 kb/s test stream."""
import json
from pathlib import Path
import re
from statistics import median
import subprocess
import sys
import tempfile
import threading
import time
import zipfile

import compare


def benchmark(package, url):
    with tempfile.TemporaryDirectory() as work, zipfile.ZipFile(package) as archive:
        archive.extract("Yakker.exe", work)
        args = ["wine", "Yakker.exe", "-bench", "-null", "-data", ".", "-stream", url]
        with tempfile.TemporaryFile(mode="w+t") as log, subprocess.Popen(args, cwd=work, stdout=log, stderr=log) as p:
            result = {"package": package.name}
            try:
                deadline = time.monotonic()+30
                while time.monotonic() < deadline and p.poll() is None:
                    with open(f"/proc/self/fd/{log.fileno()}") as read:
                        if "YAKKER_READY" in read.read():
                            break
                    time.sleep(.05)
                else:
                    raise RuntimeError("no first frame")
                start = time.monotonic()
                for label, offset in (("idle", 1.5), ("playing", 9), ("expanded", 16)):
                    time.sleep(max(0, start + offset - time.monotonic()))
                    samples = [compare.sample(p.pid)]
                    for _ in range(15):
                        time.sleep(.2)
                        samples.append(compare.sample(p.pid))
                    t, cpu, rss, pss = zip(*samples)
                    result[label] = dict(cpu=round(100*(cpu[-1]-cpu[0])/(t[-1]-t[0]), 2),
                                         rss=round(median(rss), 2), pss=round(median(pss), 2))
                if p.wait(timeout=10):
                    raise RuntimeError("player exited with error")
            finally:
                if p.poll() is None:
                    p.kill()
                log.seek(0)
                output = log.read()
                print(output, file=sys.stderr, flush=True)
            frames = [int(n) for n in re.findall(r"rendered=(\d+)", output)]
            if len(frames)!=3 or frames[1]<4*48000 or frames[2]<=frames[1]:
                raise RuntimeError("playback stalled")
            result["frames"] = frames
            print(json.dumps(result),flush=True)


if __name__ == "__main__":
    compare.audio = Path(sys.argv[1]).read_bytes()
    with compare.ThreadingHTTPServer(("127.0.0.1", 0), compare.Radio) as server:
        threading.Thread(target=server.serve_forever,daemon=True).start()
        for package in sys.argv[2:]:
            benchmark(Path(package), f"http://127.0.0.1:{server.server_port}/radio.mp3")
