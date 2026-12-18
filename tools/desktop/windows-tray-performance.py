"""Sample the Windows player's owner and GUI under Wine on a private display."""
import os
from pathlib import Path
from statistics import median
import subprocess
import sys
import threading
import time

import compare


def player_pids(case):
    # Wine may spawn through wineserver. Match the case-specific -data path
    # inherited by the GUI instead of relying on Unix parent IDs.
    pids = []
    for name in Path("/proc").glob("[0-9]*/comm"):
        try:
            if (name.read_text().strip().lower() == "yakker.exe"
                    and case in (name.parent / "cmdline").read_bytes()
                    and os.path.samefile(name.parent / "cwd", Path.cwd())):
                pids.append(int(name.parent.name))
        except OSError:
            continue
    return sorted(pids)


def sample(case, expected, done, samples):
    # Each four-second test interval has a stable process set. Discover it
    # once and reject incomplete sets rather than reporting just the owner.
    pids = []
    while not done.wait(.15):
        if len(pids) != expected:
            pids = player_pids(case)
            if len(pids) != expected:
                continue
        try:
            counters = [compare.sample(pid) for pid in pids]
        except (OSError, ValueError, IndexError):
            return
        samples.append((time.monotonic(), *(sum(x) for x in list(zip(*counters))[1:])))


def measure(exe):
    env = os.environ.copy()
    for key, path in (("YAKKER_QA_EXE", exe), ("YAKKER_MP3", compare.build / "windows/tone.mp3")):
        env[key] = subprocess.check_output(["winepath", "-w", path.resolve()], text=True).strip()
    driver = compare.build / "windows/desktop.test.exe"
    count = 0
    with subprocess.Popen(["wine", driver, "-test.v", "-test.run=^TestWindows(PlayerShell|ScheduledTray|TrayOnly)$"],
                          env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True) as player:
        case = None
        done = threading.Event()
        for line in player.stdout:
            print(line.strip(), flush=True)
            if "tray_case=" in line:
                case = line.split("tray_case=", 1)[1].strip().encode()
            elif "tray_sample=" in line and case:
                expected = int(line.split("tray_sample=", 1)[1])
                samples = []
                done = threading.Event()
                worker = threading.Thread(target=sample, args=(case, expected, done, samples), daemon=True)
                worker.start()
            elif "working_set_mib=" in line and case:
                done.set()
                worker.join()
                now = time.monotonic()
                points = [s for s in samples if .15 < now-s[0] < 3.85]
                if len(points) < 12:
                    print(f"Insufficient samples for {expected} processes, found {player_pids(case)}", flush=True)
                    continue
                t, cpu, rss, pss = zip(*points)
                load = 100 * (cpu[-1]-cpu[0])/(t[-1]-t[0])
                print(f"host RSS={median(rss):.2f} PSS={median(pss):.2f} CPU={load:.2f}%", flush=True)
                count += 1
        done.set()
        if player.wait() or count != 7:
            raise RuntimeError(f"{exe}: captured {count}/7 states, check test log")


if __name__ == "__main__":
    if not os.environ.get("WINEPREFIX") or len(sys.argv) != 2:
        raise SystemExit("Use a private Wine prefix and pass the path to Yakker.exe")
    measure(Path(sys.argv[1]))
