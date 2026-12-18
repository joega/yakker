"""Measure the packaged player's Linux process under Wine on a dedicated display."""
import os
from pathlib import Path
from statistics import median
import subprocess
import sys
import threading
import time

import compare


def sample(player, samples):
    pid = None
    while player.poll() is None:
        if pid is None:
            for name in Path("/proc").glob("[0-9]*/comm"):
                try:
                    if (name.read_text().strip() == "Yakker.exe"
                            and b"TestWindows" in (name.parent / "cmdline").read_bytes()
                            and os.path.samefile(name.parent / "cwd", Path.cwd())):
                        pid = int(name.parent.name)
                        break
                except OSError:
                    continue
        if pid:
            try:
                samples.append(compare.sample(pid))
            except (OSError, ValueError, IndexError):
                pid = None
        time.sleep(.15)


def measure(exe):
    env = os.environ.copy()
    for key, path in (("YAKKER_QA_EXE", exe), ("YAKKER_MP3", compare.build / "windows/tone.mp3")):
        env[key] = subprocess.check_output(["winepath", "-w", path.resolve()], text=True).strip()
    driver = compare.build / "windows/desktop.test.exe"
    count = 0
    with subprocess.Popen(["wine", driver, "-test.v", "-test.run=^TestWindows(PlayerShell|ScheduledTray|TrayOnly)$"],
                          env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True) as player:
        samples = []
        threading.Thread(target=sample, args=(player, samples), daemon=True).start()
        for line in player.stdout:
            print(line.strip(), flush=True)
            if "working_set_mib=" in line:
                now = time.monotonic()
                points = [s for s in samples if .15 < now-s[0] < 3.85]
                if len(points) < 12:
                    continue
                t, cpu, rss, pss = zip(*points)
                load = 100 * (cpu[-1]-cpu[0])/(t[-1]-t[0])
                print(f"host RSS={median(rss):.2f} PSS={median(pss):.2f} CPU={load:.2f}%", flush=True)
                count += 1
        if player.wait() or count != 7:
            raise RuntimeError(f"{exe}: captured {count}/7 states, check test log")


if __name__ == "__main__":
    if not os.environ.get("WINEPREFIX") or len(sys.argv) != 2:
        raise SystemExit("Use a private Wine prefix and pass the path to Yakker.exe")
    measure(Path(sys.argv[1]))
