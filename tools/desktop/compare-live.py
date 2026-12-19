"""Compare catalog playback with station art on a private Sway desktop."""
import json
import os
from pathlib import Path
from statistics import median
import subprocess as sp
import sys
import tempfile
import time

from compare import sample


def measure(exe):
    result = dict(ui=exe.name)
    with tempfile.TemporaryDirectory() as root:
        args = [exe, "-compact", "-null", "-data", root, "-diagnostics"]
        with sp.Popen(args, stdout=sp.PIPE, text=True) as player:
            try:
                time.sleep(1.4)
                for key, view in (("p", "live"), ("e", "expanded")):
                    sp.run(["wtype", "-M", "ctrl", "-s", "100", "-k", key,
                            "-s", "100", "-m", "ctrl"], check=True, timeout=5)
                    time.sleep(3)
                    samples = [sample(player.pid)]
                    for _ in range(30):
                        time.sleep(.2)
                        samples.append(sample(player.pid))
                    t, cpu, rss, _ = zip(*samples)
                    result[view] = dict(rss=round(median(rss), 2),
                                        cpu=round(100*(cpu[-1]-cpu[0])/(t[-1]-t[0]), 2))
                sp.run(["swaymsg", f"[pid={player.pid}] kill"], stdout=sp.DEVNULL, check=True)
                out = player.communicate(timeout=8)[0]
                frames = [int(line.split()[3]) for line in out.splitlines() if line.startswith("frames ")]
                if player.returncode or len(frames) < 3 or frames[-1] <= 8*48000 or frames[-1] <= frames[-2]:
                    raise RuntimeError(f"check live stream and player exit ({player.returncode}): {frames}")
                result["frames"] = frames
                print(json.dumps(result), flush=True)
            finally:
                if player.poll() is None:
                    player.kill()


if __name__ == "__main__":
    if Path.home() != Path(os.environ["XDG_RUNTIME_DIR"]) or os.environ["XDG_CURRENT_DESKTOP"] != "sway":
        raise RuntimeError("use compositor.sh sway")
    if not sys.argv[1:]:
        raise SystemExit("provide paths to the executables to compare")
    for path in sys.argv[1:]:
        measure(Path(path).resolve())
