"""Exercise the built recorder with no media programs on its PATH."""
import contextlib
import datetime as dt
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
import signal
import subprocess
import sys
import tempfile
import threading
import time

from audit import binary, validate_clip

root = Path(tempfile.mkdtemp(prefix="recording-", dir=binary.parent))
print(root, flush=True)
runtime = tempfile.TemporaryDirectory(prefix="yakker-rec-")
env = {"PATH": "/empty", "HOME": str(root), "XDG_RUNTIME_DIR": runtime.name}
args = [binary, "-data-dir", root]
log = (root / "recorder.log").open("a")


def ctl(*command):
    output = subprocess.run([*args, "-ctl", *command], text=True, capture_output=True,
                            timeout=8, env=env, check=True)
    return json.loads(output.stdout)


def wait_for(test, seconds=12):
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        if daemon.poll() is not None:
            raise RuntimeError("recorder exited, see " + str(root / "recorder.log"))
        try:
            result = test()
            if result:
                return result
        except subprocess.CalledProcessError:
            pass
        time.sleep(0.2)
    raise RuntimeError("condition timed out: " + str(ctl("snapshot")))


def start():
    global daemon
    daemon = subprocess.Popen([*args, "-recorder"], env=env, stderr=log, stdout=log)
    assert wait_for(lambda: ctl("snapshot"))["available"]


def stop(crash=False):
    if daemon.poll() is None:
        daemon.kill() if crash else daemon.terminate()
        assert daemon.wait(timeout=8) == (-signal.SIGKILL if crash else 0)


def check(row):
    assert row["playable"] and row["durationSeconds"] > 0, row
    path = Path(row["folder"]) / row["filename"]
    assert path.stat().st_size == row["bytes"]
    peak = validate_clip(path, round(row["durationSeconds"] * 48000), path.suffix == ".opus")
    assert peak > 0
    print("PASS", row["label"], row["status"], row["reason"], round(row["durationSeconds"], 2), peak, flush=True)


def live():
    for station in ("wbz-fm", "bbc-radio-5-live", "wbur"):
        ctl("record", station, "1", station)
    assert ctl("snapshot")["activeCount"] == 3
    wait_for(lambda: ctl("snapshot")["activeCount"] == 0, 80)
    rows = ctl("recordings")
    assert len(rows) == 3, rows
    for row in rows:
        check(row)
        assert 45 <= row["durationSeconds"] <= 60, row


class Station(BaseHTTPRequestHandler):
    attempts = 0

    def do_GET(self):
        Station.attempts += 1
        first = Station.attempts == 1
        self.send_response(200)
        self.end_headers()
        try:
            chunk = (binary.parent / ("tone.aac" if first else "tone.mp3")).read_bytes()
            while True:
                self.wfile.write(chunk)
                if first:
                    return
                time.sleep(2)
        except (ConnectionResetError, BrokenPipeError):
            pass


def recovery():
    server = ThreadingHTTPServer(("127.0.0.1", 0), Station)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    stack.callback(server.server_close)
    stack.callback(server.shutdown)
    url = f"http://127.0.0.1:{server.server_port}/"
    now = dt.datetime.now(dt.timezone.utc)
    future = now + dt.timedelta(hours=2)
    weekly = ["weekly", url, "sat,sun", future.strftime("%H:%M"),
              (future + dt.timedelta(hours=1)).strftime("%H:%M"), "UTC"]
    rule = ctl("schedule", *weekly)[0]
    assert ctl("disable", rule["id"])[0]["enabled"] is False
    assert ctl("edit", rule["id"], *weekly, "10", "20", "Weekend")[0]["label"] == "Weekend"
    assert ctl("enable", rule["id"])[0]["enabled"]
    # A newly saved one-off whose padded capture starts now.
    start_at = now.replace(second=0, microsecond=0) + dt.timedelta(minutes=1)
    end = start_at + dt.timedelta(minutes=2)
    once = ["once", url, start_at.date().isoformat(), start_at.strftime("%H:%M"),
            end.strftime("%H:%M"), "UTC", "60", "15", "Recovery"]
    assert ctl("preview", *once)["Preflight"]["estimatedBytes"] > 0
    ctl("schedule", *once)

    def active(count):
        rows = [r for r in ctl("recordings") if r["label"] == "Recovery"]
        return len(rows) == count and any(r["status"] == "recording" and r["bytes"] > 1000 for r in rows)

    wait_for(lambda: active(2))
    print("PASS disconnected AAC resumed on MP3", flush=True)
    daemon.send_signal(signal.SIGSTOP)
    time.sleep(6)
    daemon.send_signal(signal.SIGCONT)
    wait_for(lambda: active(3))
    print("PASS suspend and resume", flush=True)
    stop(crash=True)
    start()
    wait_for(lambda: active(4))
    rows = ctl("recordings")
    assert len({r["showId"] for r in rows}) == 1
    assert len(ctl("schedules")) == 2
    active_id = next(r["id"] for r in rows if r["status"] == "recording")
    ctl("stop", active_id)
    wait_for(lambda: ctl("snapshot")["activeCount"] == 0)
    stop()
    start()
    time.sleep(2)
    assert ctl("snapshot")["activeCount"] == 0
    rows = ctl("recordings")
    assert len(rows) == 4
    for row in rows:
        check(row)
    assert len([r for r in rows if r.get("parentId")]) == 3
    assert len(ctl("unschedule", rule["id"])) == 1
    print("PASS linked parts, schedule persistence and no duplicate after stop")
    assert ctl("storage", "256", "0", "1")["concurrency"] == 1
    # Schedule the final seconds of a weekly post-roll. This must trigger
    # even though the nominal show already ended, and stop automatically.
    now = dt.datetime.now(dt.timezone.utc)
    prev = now - dt.timedelta(minutes=1)
    day = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"][prev.weekday()]
    ctl("schedule", "weekly", url, day, prev.strftime("%H:%M"), now.strftime("%H:%M"),
        "UTC", "0", str(now.second + 10), "Weekly")
    wait_for(lambda: ctl("snapshot")["activeCount"] == 1)
    blocked = ctl("record", url, "1", "Blocked")
    assert any(r["status"] == "missed" and "limit" in r["reason"] for r in blocked)
    wait_for(lambda: ctl("snapshot")["activeCount"] == 0, 15)
    weekly = [r for r in ctl("recordings") if r["label"] == "Weekly"]
    assert len(weekly) == 1 and 5 < weekly[0]["durationSeconds"] < 14
    check(weekly[0])
    print("PASS weekly post-roll, automatic stop and concurrency limit")
    assert ctl("sleep", "on") == "standby"
    # The playback client must attach to the running service and leave the
    # recording alive when the listener quits. It has no external helpers.
    with subprocess.Popen([*args, "-null", url], env=env, stdin=subprocess.PIPE,
                          stdout=log, stderr=log, text=True) as listener:
        try:
            print("pause\nmute\nrecord . 1 Independent", file=listener.stdin, flush=True)
            wait_for(lambda: ctl("snapshot")["activeCount"] == 1)
            print("quit", file=listener.stdin, flush=True)
            assert listener.wait(timeout=5) == 0
        finally:
            if listener.poll() is None:
                listener.kill()
    wait_for(lambda: ctl("snapshot")["sleepProtection"] == "unavailable")
    wait_for(lambda: any(r["label"] == "Independent" and r["bytes"] > 1000 for r in ctl("recordings")))
    assert ctl("sleep", "off") == "off"
    part = next(r for r in ctl("recordings") if r["label"] == "Independent")
    assert part["status"] == "recording"
    ctl("stop", part["id"])
    wait_for(lambda: ctl("snapshot")["activeCount"] == 0)
    done = next(r for r in ctl("recordings") if r["id"] == part["id"])
    check(done)
    try:
        ctl("delete-recording", part["id"])
    except subprocess.CalledProcessError:
        pass
    else:
        raise AssertionError("deletion accepted without confirmation")
    assert (Path(done["folder"]) / done["filename"]).is_file()
    remaining = ctl("delete-recording", part["id"], "confirm")
    assert all(r["id"] != part["id"] for r in remaining)
    assert not (Path(done["folder"]) / done["filename"]).exists()
    print("PASS capture independent of playback, unavailable sleep helper and confirmed deletion")
    if "--playback" in sys.argv:
        from playback_audit import exercise
        exercise(args, env, root, ctl, stop, start, url)


with contextlib.ExitStack() as stack:
    stack.callback(runtime.cleanup)
    stack.callback(log.close)
    stack.callback(stop)
    start()
    if "--live" in sys.argv:
        live()
    else:
        recovery()
