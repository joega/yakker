"""Sample a staged player inside compositor.sh. Report resident pages, not VM size."""
from collections import defaultdict
from http.server import ThreadingHTTPServer
import json
import os
from pathlib import Path
import re
from statistics import median
import subprocess
import sys
import threading
import time

import compare


def footprint(pid, exe):
    proc = Path("/proc") / str(pid)
    groups = defaultdict(int)
    for line in (proc / "smaps").read_text().splitlines():
        if re.match(r"^[0-9a-f]+-", line):
            parts = line.split(maxsplit=5)
            path = parts[5] if len(parts) > 5 else ""
            if path == str(exe):
                group = "player"
            elif "nvidia" in path.lower():
                group = "nvidia"
            elif "libLLVM" in path:
                group = "llvm"
            elif any(s in path for s in ("gallium", "libEGL", "libGL", "libdrm", "libgbm", "libvulkan")):
                group = "graphics"
            elif path.startswith("/usr/share/fonts"):
                group = "fonts"
            elif not path or path.startswith("["):
                group = "anonymous"
            else:
                group = "other"
        elif line.startswith("Rss:"):
            groups[group] += int(line.split()[1])
    drivers = set()
    for fd in (proc / "fdinfo").iterdir():
        try:
            info = fd.read_text()
        except FileNotFoundError:
            continue
        drivers.update(re.findall(r"^drm-driver:\s+(\S+)", info, re.M))
    return dict(rss_by_mapping={k: round(v/1024, 2) for k, v in groups.items()}, drivers=sorted(drivers))


def measure(exe, server):
    args = [exe, "-null", "-data", os.environ["XDG_DATA_HOME"], "-bench", "-stream",
            f"http://127.0.0.1:{server.server_port}/radio.mp3"]
    result = dict(desktop=os.environ["XDG_CURRENT_DESKTOP"])
    start = time.monotonic()
    with subprocess.Popen(args, stderr=subprocess.PIPE, text=True) as p:
        try:
            for phase, offset, duration in (("idle", 1.5, 3.5), ("live", 9, 4), ("expanded", 16.5, 3)):
                time.sleep(max(0, start + offset - time.monotonic()))
                samples = [compare.sample(p.pid)]
                for _ in range(round(duration * 5)):
                    time.sleep(.2)
                    samples.append(compare.sample(p.pid))
                t, cpu, rss, pss = zip(*samples)
                result[phase] = dict(rss=round(median(rss), 2), pss=round(median(pss), 2),
                                     cpu=round(100*(cpu[-1]-cpu[0])/(t[-1]-t[0]), 2),
                                     **footprint(p.pid, exe))
            _, log = p.communicate(timeout=8)
            frames = [int(n) for n in re.findall(r"rendered=(\d+)", log)]
            if p.returncode or len(frames) != 3 or frames[1] < 4*48000 or frames[2] <= frames[1]:
                raise RuntimeError(log)
            result["frames"] = frames
            print(json.dumps(result), flush=True)
        finally:
            if p.poll() is None:
                p.kill()


if __name__ == "__main__":
    assert Path.home() == Path(os.environ["XDG_RUNTIME_DIR"])
    compare.audio = Path(sys.argv[2]).read_bytes()
    with ThreadingHTTPServer(("127.0.0.1", 0), compare.Radio) as server:
        threading.Thread(target=server.serve_forever, daemon=True).start()
        measure(Path(sys.argv[1]).resolve(), server)
