#!/usr/bin/env python3
"""Opt-in Linux check of the bundled stations using the extracted release player."""
import argparse
from array import array
from concurrent.futures import ThreadPoolExecutor, as_completed
import json
import os
from pathlib import Path
import subprocess as sp
import sys
import tempfile
import time


HERE = Path(__file__).resolve().parent
CATALOG = json.loads((HERE.parents[1] / "stations.json").read_text())


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def check(exe, station, clip_start, result):
    base = Path.home()
    # A client should fail if the owner exits, never autostart a replacement.
    client = dict(os.environ, DBUS_SESSION_BUS_ADDRESS="")
    serial = 0

    def send(action, **kwargs):
        nonlocal serial
        serial += 1
        req = json.dumps(dict(serial=serial, action=action, **kwargs))
        out = sp.check_output([exe, "-quickshell", "-null"], env=client,
                              text=True, input=req+"\n", timeout=5)
        for response in map(json.loads, out.splitlines()):
            if response.get("serial") == serial:
                return response
        raise RuntimeError("missing widget reply")

    clip = base / "sample.opus"
    with (base / "frames").open("w") as stdout, (base / "errors").open("w") as stderr, \
            sp.Popen([exe, "-background", "-widget-owner", "-null", "-diagnostics"],
                     stdout=stdout, stderr=stderr) as owner:
        try:
            for _ in range(50):
                time.sleep(.1)
                require(owner.poll() is None, "player exited at startup")
                if (base / "data/yakker-go/recordings.lock").exists():
                    break
            time.sleep(.15)
            state = send("status")
            result["version"] = state["version"]
            require({s["id"]: s["streamUrl"] for s in state["stations"]} ==
                    {s["id"]: s["streamUrl"] for s in CATALOG}, "release catalog mismatch")
            state = send("configure", stationId=station, bufferMinutes=30)
            require(state["station"]["id"] == station, "station selection failed")
            start = time.monotonic()
            state = send("play")
            while state.get("position", 0) < 13 or state["state"] != "playing":
                require(time.monotonic()-start < 45, state.get("error") or "insufficient playback")
                time.sleep(.5)
                state = send("status")
            result["live_s"] = round(state["position"], 2)
            require(state["dvr"] and state["activeBufferMinutes"] == 30, "missing rewind")
            paths = Path(f"/proc/{owner.pid}/fd")
            for fd in paths.iterdir():
                try:
                    if "/yakker-rewind-" in os.readlink(fd) and fd.stat().st_size > 0:
                        break
                except FileNotFoundError:
                    continue
            else:
                raise RuntimeError("disk rewind not opened")
            before = state["position"]
            send("skip", value=-10)
            time.sleep(.45)
            state = send("status")
            result["back_s"] = round(before-state["position"], 2)
            require(8 < result["back_s"] < 11, "rewind position")
            first = state["position"]
            send("saveClip", source=state["clipSource"], path=str(clip),
                 start=clip_start, end=clip_start+2)
            time.sleep(2)
            state = send("status")
            result["replay_s"] = round(state["position"] - first, 2)
            require(1.5 < result["replay_s"] < 3, "replay progress")
            require(state.get("clipSaved") and state.get("clipInLibrary"), "clip export")
            # Observe both the seek and subsequent movement of the stream edge.
            seek = send("live")
            result["seek_gap_s"] = round(seek["bufferEnd"] - seek["position"], 3)
            require(0 <= result["seek_gap_s"] < 2, "go live position")
            time.sleep(.5)
            state = send("status")
            result["edge_advance_s"] = round(state["bufferEnd"] - seek["bufferEnd"], 3)
            result["live_gap_s"] = round(state["bufferEnd"] - state["position"], 2)
            require(state["state"] == "playing" and 0 <= result["live_gap_s"] < 2, "return to live")
            frames = [int(line.split()[-1]) for line in (base / "frames").read_text().splitlines()
                      if line.startswith("frames ")]
            result["rendered_s"] = round(max(frames, default=0)/48000, 2)
            require(result["rendered_s"] > 8, "rendered frame counter")
            send("stop")
            sp.run([exe, "-quit-background"], timeout=6, check=True)
            require(owner.wait(timeout=6) == 0, "unclean quit")
        finally:
            if owner.poll() is None:
                owner.kill()
            result["reconnects"] = (base / "errors").read_text().count("reconnecting in")
    # FFmpeg is an independent test decoder only. No broadcast audio is retained.
    pcm = sp.check_output(["ffmpeg", "-nostdin", "-v", "error", "-xerror", "-i", clip,
                           "-f", "s16le", "-ac", "2", "-ar", "48000", "-"], timeout=8)
    result["clip_frames"] = len(pcm)//4
    require(result["clip_frames"] == 96000, "unexpected clip duration")
    result["peak"] = max(map(abs, array("h", pcm)))
    require(result["peak"] > 0, "silent clip")


def trial(exe, station, attempt):
    with tempfile.TemporaryDirectory(prefix="yakker-station-") as tmp:
        env = dict(os.environ, HOME=tmp, XDG_RUNTIME_DIR=tmp, XDG_DATA_HOME=tmp+"/data",
                   XDG_STATE_HOME=tmp+"/state", XDG_CONFIG_HOME=tmp+"/config",
                   XDG_CACHE_HOME=tmp+"/cache", TMPDIR=tmp)
        for key in ("DISPLAY", "WAYLAND_DISPLAY", "SWAYSOCK", "HYPRLAND_INSTANCE_SIGNATURE",
                    "DBUS_SESSION_BUS_ADDRESS", "DBUS_SYSTEM_BUS_ADDRESS"):
            env.pop(key, None)
        out = sp.check_output(["dbus-run-session", "--config-file="+str(HERE/"test-bus.conf"),
                               "--", sys.executable, str(Path(__file__).resolve()), exe, "--worker", station,
                               "--attempt", str(attempt)], cwd=tmp, env=env, text=True)
        return json.loads(out)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("exe", type=Path)
    parser.add_argument("--worker", help=argparse.SUPPRESS)
    parser.add_argument("--attempt", type=int, default=1, help=argparse.SUPPRESS)
    parser.add_argument("--only", nargs="+", choices=[s["id"] for s in CATALOG])
    args = parser.parse_args()
    if args.worker:
        require(Path.home() == Path.cwd() and Path.home().name.startswith("yakker-station-"),
                "need a private test home")
        result = dict(station=args.worker, attempt=args.attempt, clip_start=2 if args.attempt == 1 else 5,
                      utc=time.strftime("%FT%TZ", time.gmtime()), passed=False)
        try:
            check(args.exe, args.worker, result["clip_start"], result)
            result["passed"] = True
        except (OSError, RuntimeError, sp.SubprocessError, KeyError) as exc:
            result["error"] = str(exc)
        print(json.dumps(result))
        return
    remaining = args.only or [s["id"] for s in CATALOG]
    with ThreadPoolExecutor(max_workers=4) as pool:
        for attempt in (1, 2):
            tasks = [pool.submit(trial, args.exe.resolve(), sid, attempt) for sid in remaining]
            remaining = []
            for task in as_completed(tasks):
                result = task.result()
                print(json.dumps(result), flush=True)
                if not result["passed"]:
                    remaining.append(result["station"])
    sys.exit(bool(remaining))


if __name__ == "__main__":
    main()
