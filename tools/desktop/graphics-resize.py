"""Verify repeated player resizing and compare the rendered idle windows in private Sway."""
import hashlib
import json
import os
from pathlib import Path
from statistics import median
import subprocess as sp
import sys
import time

from compare import sample

assert Path.home() == Path(os.environ["XDG_RUNTIME_DIR"]) and os.environ["XDG_CURRENT_DESKTOP"] == "sway"
exe = Path(sys.argv[1]).resolve()


def geometry(pid):
    tree = json.loads(sp.check_output(["swaymsg", "-rt", "get_tree"]))
    todo = [tree]
    while todo:
        node = todo.pop()
        if node.get("pid") == pid and node["visible"]:
            return node["rect"]
        todo.extend(node["nodes"]+node["floating_nodes"])


def wait_for(pid, expanded):
    start = time.monotonic()
    while time.monotonic()-start < 8:
        rect = geometry(pid)
        if rect and (rect["width"] > 800) == expanded:
            return rect
        time.sleep(.01)
    raise TimeoutError("player size did not change")


def capture(pid):
    # Sway can reposition the first mapped window after its initial configure.
    rect = geometry(pid)
    assert rect
    region = "{x},{y} {width}x{height}".format(**rect)
    return hashlib.sha256(sp.check_output(["grim", "-g", region, "-t", "ppm", "-"])).hexdigest()


sp.run(["swaymsg", "seat seat0 cursor set 5 5"], check=True, stdout=sp.DEVNULL)
start = time.monotonic()
with sp.Popen([exe, "-compact", "-null"]) as p:
    try:
        rect = wait_for(p.pid, False)
        mapped = round(1000*(time.monotonic()-start))
        time.sleep(2)
        hashes = {"compact": capture(p.pid)}
        times, rss = [], []
        for i in range(12):
            start = time.monotonic()
            sp.run(["wtype", "-M", "ctrl", "-s", "60", "-k", "e", "-s", "60", "-m", "ctrl"], check=True)
            rect = wait_for(p.pid, i % 2 == 0)
            times.append(round(1000*(time.monotonic()-start)))
            time.sleep(2)
            key = "expanded" if i % 2 == 0 else "compact"
            digest = capture(p.pid)
            assert hashes.setdefault(key, digest) == digest, (key, i, digest, hashes)
            rss.append(round(sample(p.pid)[2], 2))
        print(json.dumps(dict(map_ms=mapped, resize_ms=times, median_ms=median(times), rss=rss, hashes=hashes)))
        sp.run(["swaymsg", f"[pid={p.pid}] kill"], check=True, stdout=sp.DEVNULL)
        assert p.wait(timeout=8) == 0
    finally:
        if p.poll() is None:
            p.kill()
