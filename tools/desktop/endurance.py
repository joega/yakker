"""Run inside compositor.sh sway. The default duration is eight real hours."""
import argparse
import hashlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import selectors
from statistics import median
import subprocess as sp
import threading
import time

from compare import sample

parser = argparse.ArgumentParser()
parser.add_argument("binary", type=Path)
parser.add_argument("fixture", type=Path)
parser.add_argument("--seconds", type=int, default=8*3600)
parser.add_argument("--drop", type=int, default=900)
parser.add_argument("--history", choices=("disk", "memory"),
                    help="check RC4 storage and exercise the oldest retained audio")
parser.add_argument("--split", action="store_true", help="close and restore a disposable Linux GUI")
parser.add_argument("--owner-window", nargs=2, type=int, metavar=("START", "END"),
                    help="sample the owner alone between elapsed seconds while the split GUI is closed")
parser.add_argument("--live-only", action="store_true",
                    help="measure live-only playback and exercise temporary rewind near the end")
args = parser.parse_args()
if args.owner_window:
    first, stop = args.owner_window
    if not args.split or first < 16 or stop - first < 20 or stop > args.seconds - 12:
        parser.error("--owner-window needs --split and at least 20 seconds from 16 to duration minus 12")
if args.history:
    assert not args.live_only
    os.environ["YAKKER_REWIND"] = args.history
audio = args.fixture.read_bytes()
assert 31000 <= len(audio) <= 33500 and args.seconds >= 60 and args.drop >= 15
assert os.environ["XDG_CURRENT_DESKTOP"] == "sway" and os.environ["HOME"] == os.environ["XDG_RUNTIME_DIR"]
connections = []


class Radio(BaseHTTPRequestHandler):
    def do_GET(self):
        start = time.monotonic()
        connections.append(start)
        self.send_response(200)
        self.send_header("Content-Type", "audio/mpeg")
        self.end_headers()
        deadline = start
        try:
            while deadline-start < args.drop:
                for offset in range(0, len(audio), 1600):
                    block = audio[offset:offset+1600]
                    self.wfile.write(block)
                    deadline += len(block)/16000
                    time.sleep(max(0, deadline-time.monotonic()))
        except ConnectionError:
            pass


name = "org.mpris.MediaPlayer2.Yakker"


def command(method, *args):
    interface = "org.mpris.MediaPlayer2." if method in ("Raise","Quit") else "org.mpris.MediaPlayer2.Player."
    sp.run(["gdbus", "call", "--session", "--dest", name, "--object-path",
            "/org/mpris/MediaPlayer2", "--method", interface+method,
            "--", *args], check=True, timeout=5, stdout=sp.DEVNULL)


def log(**values):
    print(json.dumps(dict(utc=time.strftime("%FT%TZ", time.gmtime()), **values)), flush=True)


def history_size(pid, received):
    sizes = []
    for fd in Path(f"/proc/{pid}/fd").iterdir():
        try:
            target = os.readlink(fd)
            if "/yakker-rewind-" in target:
                assert target.endswith(" (deleted)"), target
                sizes.append(fd.stat().st_size)
        except FileNotFoundError:
            continue
    if args.history == "memory":
        assert not sizes, sizes
        return 0
    assert len(sizes) == 1, sizes
    size, = sizes
    # Input may advance between the diagnostic report and reading procfs.
    assert min(353, int(received / 5.12)) * 81920 <= size <= 353 * 81920, (size, received)
    return size


def child_pid(pid):
    for task in Path(f"/proc/{pid}/task").glob("*/children"):
        try:
            for child in task.read_text().split():
                if b"-gui-child" in Path(f"/proc/{child}/cmdline").read_bytes():
                    return int(child)
        except FileNotFoundError:
            continue


def wait_gui(pid, visible):
    deadline = time.monotonic()+10
    while time.monotonic()<deadline:
        child = child_pid(pid)
        if bool(child)==visible:
            return child
        time.sleep(.05)
    raise RuntimeError("GUI did not change state")


def monitor(player):
    sp.run(["gdbus", "wait", "--session", "--timeout", "12", name], check=True)
    gui = wait_gui(player.pid, True) if args.split else None
    command("Play")
    start, cpu, _, _ = sample(player.pid)
    log(started=True, history=args.history, seconds=args.seconds, pid=player.pid, sha256=hashlib.sha256(args.binary.read_bytes()).hexdigest())
    gui_ticks = 0
    last = last_input = played = received = peak = 0
    pending = False
    checks = deep = 0
    verify_live = False
    disk_bytes = 0
    next_check = min(30, args.seconds/3)
    next_visible = args.seconds-12
    paused = False
    pause_at = None
    if args.live_only:
        assert args.seconds >= 120
        pause_at = args.seconds-55
        next_check = args.seconds-35
    hidden = False
    owner_samples = []
    with selectors.DefaultSelector() as ready:
        ready.register(player.stdout, selectors.EVENT_READ)
        while True:
            if not ready.select(20):
                raise RuntimeError("missing frame report")
            line = player.stdout.readline()
            if not line:
                raise RuntimeError("player exited")
            if not line.startswith("frames "):
                continue
            end, cursor, rendered = [int(n)/48000 for n in line.split()[1:]]
            now, ticks, rss, pss = sample(player.pid)
            if gui:
                _, child_ticks, child_rss, child_pss = sample(gui)
                rss += child_rss
                pss += child_pss
                ticks += child_ticks
            elapsed = now-start
            # Exclude both GUI lifetimes, including the first GUI's exit cost.
            if args.owner_window and first <= elapsed < stop:
                if not hidden or gui is not None or child_pid(player.pid):
                    raise RuntimeError("GUI active inside the owner-only measurement window")
                owner_samples.append((now, ticks, rss, pss, rendered))
            ticks += gui_ticks
            peak = max(peak, rss)
            assert 0 <= end-cursor <= 1800.01
            assert player.poll() is None
            if end > received:
                received = end
                last_input = elapsed
            if rendered > played:
                played = rendered
                last = elapsed
            if (not paused and elapsed-last > 20) or elapsed-last_input > 20:
                raise RuntimeError("playback or ingestion stalled")
            if elapsed >= 10 and not hidden and elapsed < next_visible:
                if args.split:
                    sp.run(["swaymsg", f"[pid={gui}] kill"], check=True, stdout=sp.DEVNULL)
                    wait_gui(player.pid, False)
                    gui_ticks += child_ticks
                    gui = None
                    log(gui_closed=True, elapsed=elapsed)
                else:
                    sp.run(["swaymsg", "workspace", "2"], check=True, stdout=sp.DEVNULL)
                hidden = True
            if elapsed >= next_visible and hidden:
                if args.split:
                    command("Raise")
                    gui = wait_gui(player.pid, True)
                    log(gui_restored=gui, elapsed=elapsed)
                else:
                    sp.run(["swaymsg", "workspace", "1"], check=True, stdout=sp.DEVNULL)
                hidden = False
            if pause_at is not None and elapsed >= pause_at:
                command("Pause")
                paused = True
                pause_at = None
                log(before_pause=True, duration=round(elapsed, 1), cpu=round(100*(ticks-cpu)/elapsed, 2),
                    rss=round(rss, 1), pss=round(pss, 1))
            if args.history and end > 0:
                disk_bytes = history_size(player.pid, end)
            if verify_live:
                assert end-cursor < 3, ("return to live", end-cursor)
                verify_live = False
            if elapsed >= next_check and elapsed < next_visible:
                if args.live_only:
                    assert end-cursor > 12, "temporary pause did not retain audio"
                    command("Play")
                    paused = False
                    last = elapsed
                    command("Seek", "1800000000")
                    # Allow the desktop loop to publish the new position.
                    time.sleep(1)
                oldest = args.history and end > 1800 and checks % 2 == 1
                command("Seek", "-1800000000" if oldest else "-10000000")
                before = rendered
                next_check += 1800
                checks += 1
                pending = True
            elif checks and pending:
                if oldest:
                    assert end-cursor > 1796, ("oldest audio", end-cursor)
                    deep += 1
                else:
                    assert 6 < end-cursor < 14, ("rewind failed", end-cursor)
                if args.history:
                    assert rendered-before > 3, ("silent rewind", rendered-before)
                    log(seek=checks, elapsed_s=round(elapsed, 1), behind=round(end-cursor, 2),
                        advanced=round(rendered-before, 2), disk_bytes=disk_bytes)
                    verify_live = True
                command("Seek", "1800000000")
                pending = False
            if int(elapsed//60) != int((elapsed-5)//60) or elapsed >= args.seconds or elapsed < 12:
                log(elapsed=round(elapsed, 1), received=round(end, 1), rendered=round(rendered, 1),
                    behind=round(end-cursor, 2), rss=round(rss, 1), pss=round(pss, 1),
                    disk_bytes=disk_bytes, fds=len(list(Path(f"/proc/{player.pid}/fd").iterdir())),
                    cpu=round(100*(ticks-cpu)/max(elapsed, .01), 2), connections=len(connections))
            if elapsed >= args.seconds:
                break
    if args.owner_window:
        if len(owner_samples) < 2:
            raise RuntimeError("insufficient owner-only samples")
        ts, cs, rs, ps, fs = zip(*owner_samples)
        duration = ts[-1] - ts[0]
        if duration < stop - first - 12:
            raise RuntimeError("owner-only samples did not cover the requested window")
        log(hidden_samples=len(ts), duration=round(duration, 3),
            cpu=round(100 * (cs[-1] - cs[0]) / duration, 2), rss=round(median(rs), 2),
            pss=round(median(ps), 2), rendered=round(fs[-1] - fs[0], 3))
    assert checks and not pending and not hidden and not verify_live
    listening = elapsed - (20 if args.live_only else 0)
    assert played >= .94*listening-5 and received >= .94*elapsed-5
    assert len(connections) >= max(1, int(elapsed/(args.drop+5)))
    command("Stop")
    sp.run(["swaymsg", f"[pid={gui or player.pid}] kill"], check=True, stdout=sp.DEVNULL)
    if args.split:
        wait_gui(player.pid, False)
        command("Quit")
    assert player.wait(timeout=12) == 0
    log(passed=True, duration=round(elapsed, 1), checks=checks, oldest_checks=deep, peak_rss=round(peak, 1),
        connections=len(connections), rendered=round(played, 1))


if args.live_only:
    data = Path(os.environ["XDG_DATA_HOME"])
    assert data.parent == Path.home() and not data.is_symlink()
    library = data / "yakker-go"
    library.mkdir(parents=True, exist_ok=True)
    with (library / "desktop.json").open("x") as f:
        json.dump({"Buffer": -1}, f)

with ThreadingHTTPServer(("127.0.0.1", 0), Radio) as server:
    threading.Thread(target=server.serve_forever, daemon=True).start()
    with sp.Popen([args.binary.resolve(), *(["-split"] if args.split else []), "-null", "-diagnostics", "-expanded", "-stream",
                   f"http://127.0.0.1:{server.server_port}/tone.mp3"], text=True, stdout=sp.PIPE) as player:
        try:
            monitor(player)
        finally:
            if player.poll() is None:
                player.kill()
