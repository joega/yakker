#!/usr/bin/env python3
"""Exercise a scheduled capture across real controller restarts with isolated data."""
import argparse
import datetime as dt
import http.server
import importlib.util
import json
import os
from pathlib import Path
import shutil
import signal
import socket
import subprocess
import tempfile
import threading
import time
import uuid

ROOT = Path(__file__).resolve().parent.parent
spec = importlib.util.spec_from_file_location("recovery", ROOT / "tools/test-recording-recovery.py")
recovery = importlib.util.module_from_spec(spec)
spec.loader.exec_module(recovery)
UNIT = "yakker-recording.service"
COMPLETED_ID = "completed-fixture"


def install_systemctl_stub(bin_dir):
    # Run the real stable service binary outside the controller's process tree.
    # The real-manager option redirects every service operation to a unique
    # transient unit. The default launches the recorder without systemd.
    path = bin_dir / "systemctl"
    path.write_text('''#!/usr/bin/env python3
import configparser, os, pathlib, signal, subprocess, sys, time
assert sys.argv[1:3] == ["--user", "--no-ask-password"], sys.argv
action, *flags, unit = sys.argv[3:]
data = pathlib.Path(os.environ["XDG_DATA_HOME"]) / "yakker"
pidfile = data / "background.pid"
transient = os.environ.get("YAKKER_TEST_TRANSIENT_UNIT")
manager_env = dict(os.environ, XDG_RUNTIME_DIR=f"/run/user/{os.getuid()}")

def managed_pid():
    result = subprocess.run(["/usr/bin/systemctl", "--user", "show", "--property=MainPID",
                             "--value", transient], env=manager_env, capture_output=True, text=True, timeout=5)
    return int(result.stdout.strip() or 0)

def running(pid):
    try:
        return pathlib.Path(f"/proc/{pid}/stat").read_text().rsplit(") ", 1)[1][0] != "Z"
    except FileNotFoundError:
        return False

pid = int(pidfile.read_text()) if pidfile.exists() else 0
if action == "enable":
    assert pathlib.Path(unit) == data / "background/yakker-recording.service", sys.argv
    if not flags:
        if (data / "reject-enable").exists():
            sys.exit("fixture user manager unavailable")
        sys.exit(0)
    assert flags == ["--now"], sys.argv
elif action == "start":
    assert unit == "yakker-recording.service" and not flags, sys.argv
elif action == "show":
    assert unit == "yakker-recording.service", sys.argv
    if transient:
        sys.exit(subprocess.run(["/usr/bin/systemctl", "--user", "show", *flags, transient],
                                env=manager_env, timeout=5).returncode)
    print("LoadState=loaded")
    print("ActiveState=" + ("active" if running(pid) else "inactive"))
    print("Result=success")
    sys.exit(0)
if action in ("enable", "start"):
    if not running(pid):
        executable = [str(data / "background/yakker-controller"), "--recording-service", str(data)]
        if transient:
            config = configparser.ConfigParser(interpolation=None)
            config.optionxform = str
            config.read(data / "background/yakker-recording.service")
            properties = ["--property=" + key + "=" + value for group in ("Unit", "Service")
                          for key, value in config[group].items() if key != "ExecStart"]
            keys = ("HOME", "PATH", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_RUNTIME_DIR", "XDG_STATE_HOME")
            environment = [f"--setenv={key}={os.environ[key]}" for key in keys]
            subprocess.run(["/usr/bin/systemd-run", "--user", "--collect", "--unit=" + transient,
                            *properties, *environment, "--", *executable],
                           env=manager_env, check=True, timeout=15)
            pid = managed_pid()
            assert running(pid), "transient service did not start"
        else:
            with (data / "background.log").open("ab") as log:
                service = subprocess.Popen(executable, stdin=subprocess.DEVNULL, stdout=log,
                                           stderr=log, start_new_session=True)
            pid = service.pid
        pidfile.write_text(str(pid))
elif action == "disable":
    assert unit == "yakker-recording.service" and flags == ["--now"], sys.argv
    if transient and managed_pid():
        subprocess.run(["/usr/bin/systemctl", "--user", "stop", transient], env=manager_env,
                       check=True, timeout=20)
    elif running(pid):
        os.kill(pid, signal.SIGTERM)
        for _ in range(100):
            if not running(pid):
                break
            time.sleep(.05)
        assert not running(pid), "service did not shut down"
    pidfile.unlink(missing_ok=True)
else:
    raise AssertionError(sys.argv)
''')
    path.chmod(0o700)


def check(condition, message):
    if not condition:
        raise RuntimeError(message)


def seed_completed_recording(base, recorder_dir, url):
    """An occurrence within the catch-up horizon that already has saved audio."""
    now = dt.datetime.now(dt.timezone.utc).replace(second=0, microsecond=0)
    start, end = now - dt.timedelta(minutes=6), now - dt.timedelta(minutes=5)
    folder = base / "media"
    audio = folder / f"{COMPLETED_ID}.opus"
    recovery.audit.ffmpeg("-f", "lavfi", "-i", "sine=frequency=440:duration=1", "-c:a", "libopus", audio)
    rule = {
        "id": "old-rule", "label": "Completed capture fixture", "kind": "once", "date": start.strftime("%Y-%m-%d"),
        "startTime": start.strftime("%H:%M"), "endTime": end.strftime("%H:%M"), "timezone": "UTC", "enabled": True,
        "stationId": "previous", "stationName": "Previous capture", "streamUrl": url + "/already-complete",
    }
    occurrence = rule["id"] + ":" + rule["date"]
    row = {
        "id": COMPLETED_ID, "scheduleId": rule["id"], "stationId": rule["stationId"], "stationName": rule["stationName"],
        "label": rule["label"], "status": "complete", "plannedStart": start.isoformat(), "plannedEnd": end.isoformat(),
        "startedAt": start.isoformat(), "endedAt": end.isoformat(), "durationSeconds": 1,
        "folder": str(folder), "filename": audio.name, "bytes": audio.stat().st_size, "occurrence": occurrence,
    }
    before = (start - dt.timedelta(minutes=1)).isoformat()
    recorder_dir.mkdir()
    recovery.audit.write_json(recorder_dir / "recordings.json", {
        "version": 1, "revision": 1, "settings": {"folder": str(folder), "storageCapBytes": 5 << 30,
                    "freeSpaceReserveBytes": 0, "concurrency": 3}, "schedules": [rule], "recordings": [row],
        "seen": {occurrence: True}, "ruleFrom": {rule["id"]: before}, "cursor": before,
    })
    return audio.read_bytes()


def unit_pid(unit):
    manager_env = dict(os.environ, XDG_RUNTIME_DIR=f"/run/user/{os.getuid()}")
    result = subprocess.run(["/usr/bin/systemctl", "--user", "show", "--property=MainPID", "--value", unit],
                            env=manager_env, capture_output=True, text=True, timeout=5, check=True)
    return int(result.stdout.strip() or 0)


def capture_rows(snapshot):
    return [row for row in snapshot["recordings"] if row["id"] != COMPLETED_ID]


def verify_crash_recovery(controller, fixture, recorder_dir, unit, pid, row, completed_audio):
    os.kill(pid, signal.SIGKILL)
    replacement = recovery.wait_for(lambda: (p := unit_pid(unit)) and p != pid and p, timeout=20)
    recovered = controller.wait(lambda s: s["backgroundRecording"] == "running"
                                and any(r.get("parentId") == row["id"] and r["status"] == "recording"
                                        for r in capture_rows(s["recordings"])), timeout=20)["recordings"]
    parts = capture_rows(recovered)
    check(len(parts) == 2, "Service restart created duplicate recording parts")
    original = next(r for r in parts if r["id"] == row["id"])
    remainder = next(r for r in parts if r.get("parentId") == row["id"])
    check(original["status"] == "partial" and original["playable"], "Service crash did not keep playable audio")
    recovery.audit.ffmpeg("-i", Path(original["folder"]) / original["filename"], "-f", "null", "-")
    check(remainder["showId"] == original["showId"] and remainder["captureEnd"] == row["captureEnd"],
          "Recovered segment changed its show identity or capture window")
    deadline = recovery.audit.timestamp(row["captureEnd"])
    check(recovery.audit.timestamp(remainder["startedAt"]) < deadline, "Capture resumed after its recording window")
    finished = controller.wait(lambda s: s["recordings"]["activeCount"] == 0
                               and len(capture_rows(s["recordings"])) == 2,
                               timeout=max(15, deadline - time.time() + 15))["recordings"]
    recovery.audit.ffmpeg("-i", Path(remainder["folder"]) / next(
        r["filename"] for r in finished["recordings"] if r["id"] == remainder["id"]), "-f", "null", "-")
    disk = json.loads((recorder_dir / "recordings.json").read_text())
    copies = [r for r in disk["recordings"] if r["scheduleId"] == "old-rule"]
    check(len(copies) == 1 and copies[0]["id"] == COMPLETED_ID and copies[0]["status"] == "complete",
          "Previously completed occurrence was recorded again")
    check((Path(copies[0]["folder"]) / copies[0]["filename"]).read_bytes() == completed_audio
          and not fixture.requests.get("already-complete"), "Previously completed audio changed")
    check(len(fixture.requests["background"]) == 2 and len(disk["seen"]) == 2, "Service restart duplicated an occurrence")
    print("PASS: systemd restarted the crashed recorder and saved a linked remainder in the original window")
    return replacement


def run(binary, output, real_systemd=False):
    with tempfile.TemporaryDirectory(prefix="yr-", dir="/tmp") as tmp:
        base = Path(tmp)
        for name in ("home", "runtime", "data", "config", "bundle", "bin", "media"):
            (base / name).mkdir(mode=0o700)
        env = dict(os.environ, HOME=str(base / "home"), XDG_RUNTIME_DIR=str(base / "runtime"),
                   XDG_DATA_HOME=str(base / "data"), XDG_CONFIG_HOME=str(base / "config"),
                   XDG_STATE_HOME=str(base / "state"), PATH=str(base / "bin") + os.pathsep + os.environ["PATH"])
        for key in ("DBUS_SESSION_BUS_ADDRESS", "DBUS_SYSTEM_BUS_ADDRESS"):
            env.pop(key, None)
        transient = f"yakker-recording-test-{uuid.uuid4().hex}.service" if real_systemd else None
        env.pop("YAKKER_TEST_TRANSIENT_UNIT", None)
        if transient:
            env["YAKKER_TEST_TRANSIENT_UNIT"] = transient
        controller_path = base / "bundle/yakker-controller"
        shutil.copy2(binary, controller_path)
        install_systemctl_stub(base / "bin")
        # A controlled inhibitor handshake proves persistence without calling logind.
        inhibitor = base / "bin/systemd-inhibit"
        inhibitor.write_text("#!/bin/sh\nexec /usr/bin/cat\n")
        inhibitor.chmod(0o700)
        fixture = recovery.Fixture(time.time())
        server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), fixture.handler())
        server.daemon_threads = True
        threading.Thread(target=server.serve_forever, daemon=True).start()
        url = f"http://127.0.0.1:{server.server_port}"
        recovery.audit.write_json(base / "bundle/stations.json", [
            {"id": "background", "name": "Loopback radio", "subtitle": "Isolated fixture",
             "streamUrl": url + "/background"}
        ])
        recorder_dir = base / "data/yakker"
        pidfile = recorder_dir / "background.pid"
        controller = None

        def launch(generation):
            return recovery.audit.Controller(controller_path, env, output, generation)

        def stop_owner(forced):
            if forced:
                controller.process.kill()
                controller.process.wait(timeout=5)
            controller.close()

        def mode(name):
            return controller.wait(lambda status: status.get("backgroundRecording") == name)

        try:
            completed_audio = seed_completed_recording(base, recorder_dir, url) if transient else None
            controller = launch(1)
            check(controller.latest["backgroundRecording"] == "off" and not pidfile.exists(), "Service started without opt-in")
            settings = dict(controller.latest["recordings"]["settings"], folder=str(base / "media"), freeSpaceReserveBytes=0)
            controller.mutate("recordingSettings", settings=settings)
            controller.command("recordingSleepProtection", enabled=True)
            interrupted = base / "state/yakker/updates/transaction.json"
            interrupted.parent.mkdir(parents=True)
            interrupted.write_text('{"phase":"activated"}')
            controller.command("backgroundRecording", operation="enable")
            blocked = controller.wait(lambda s: s["backgroundRecording"] == "off" and "update or recovery" in s["backgroundError"])
            check(blocked["recordings"]["available"], "Interrupted update abandoned the shell recorder")
            interrupted.unlink()
            reject_enable = recorder_dir / "reject-enable"
            reject_enable.touch()
            controller.command("backgroundRecording", operation="enable")
            failed = controller.wait(lambda s: s["backgroundRecording"] == "off" and s["backgroundError"])
            check(failed["recordings"]["available"] and not pidfile.exists(), "Failed opt-in abandoned the shell recorder")
            reject_enable.unlink()
            controller.command("backgroundRecording", operation="enable")
            ready = mode("running")
            pid = int(pidfile.read_text())
            check(ready["recordings"]["sleepProtectionEnabled"], "Sleep preference lost during handoff")
            stable = recorder_dir / "background/yakker-controller"
            unit = recorder_dir / "background" / UNIT
            check(unit.is_file() and stable.is_file(), "Stable unit or executable missing")
            (output / UNIT).write_text(unit.read_text())
            other = subprocess.run([stable, "--recording-service", recorder_dir], env=env,
                                   capture_output=True, text=True, timeout=10)
            check(other.returncode != 0 and "already owned" in other.stderr, "A second recorder acquired the index")
            peer = next((base / "runtime/yakker-recording").glob("*.sock"))
            with socket.socket(socket.AF_UNIX) as connection:
                connection.settimeout(5)
                connection.connect(str(peer))
                message = {"Version": 999, "Request": {"Action": "recordingSleepProtection", "Enabled": False}}
                connection.sendall(json.dumps(message).encode() + b"\n")
                with connection.makefile() as response:
                    check(json.load(response)["Version"] != 999, "Incompatible recorder protocol was accepted")

            now = dt.datetime.now(dt.timezone.utc)
            if transient:
                end = now.replace(second=0, microsecond=0) + dt.timedelta(minutes=1)
                if (end - now).total_seconds() < 35:
                    end += dt.timedelta(minutes=1)
                start = end - dt.timedelta(minutes=1)
            else:
                start = now.replace(second=0, microsecond=0) + dt.timedelta(minutes=2)
                end = start + dt.timedelta(minutes=1)
            controller.mutate("upsertSchedule", schedule={
                "stationId": "background", "label": "Background continuity fixture", "kind": "once",
                "date": start.strftime("%Y-%m-%d"), "startTime": start.strftime("%H:%M"),
                "endTime": end.strftime("%H:%M"), "timezone": "UTC",
                "preRollSeconds": max(0, int((start - now).total_seconds()) - 4), "enabled": True,
            })
            running = controller.wait(lambda s: s["recordings"]["activeCount"] == 1
                                               and s["recordings"]["sleepProtection"] == "active")
            row = capture_rows(running["recordings"])[0]
            media = Path(row["folder"]) / row["filename"]
            size = recovery.wait_for(lambda: media.stat().st_size if media.stat().st_size > 512 else 0)
            controller.command("backgroundRecording", operation="disable")
            refused = controller.wait(lambda s: s["backgroundRecording"] == "running"
                                               and "Finish active recordings" in s["backgroundError"])
            check(refused["recordings"]["activeCount"] == 1, "Disable interrupted an active recording")
            pids = recovery.children(pid)
            check(pids, "Service did not own capture children")

            stop_owner(forced=False)
            controller = None
            # Temporarily remove the complete widget bundle while audio grows.
            installed = base / "bundle"
            removed = base / "widget-removed"
            installed.rename(removed)
            recovery.wait_for(lambda: media.stat().st_size > size)
            check(recovery.alive(pid), "Widget removal stopped the service")
            removed.rename(installed)
            controller = launch(2)
            check(capture_rows(controller.latest["recordings"])[0]["id"] == row["id"], "Reconnect changed recording ID")
            reservation = controller.command("prepareUpdate")
            check(reservation["updateReady"], "An active service-owned capture blocked a widget-only update")
            size = media.stat().st_size

            stop_owner(forced=True)
            controller = None
            recovery.wait_for(lambda: media.stat().st_size > size)
            controller = launch(3)
            snapshot = mode("running")["recordings"]
            check(snapshot["activeCount"] == 1 and [r["id"] for r in capture_rows(snapshot)] == [row["id"]],
                  "Forced shell exit duplicated or interrupted the scheduled recording")
            check(pids.issubset(recovery.children(pid)), "Capture children were replaced after shell exit")
            check(len(fixture.requests["background"]) == 1, "Capture reopened the broadcaster connection")

            if transient:
                pid = verify_crash_recovery(controller, fixture, recorder_dir, transient, pid, row, completed_audio)
                pidfile.write_text(str(pid))
            else:
                controller.mutate("stopRecording", id=row["id"])
                stopped = controller.wait(lambda s: s["recordings"]["activeCount"] == 0
                                                   and s["recordings"]["recordings"][0]["status"] == "partial")
                retained = stopped["recordings"]["recordings"][0]
                check(retained["playable"], "Stopped capture did not retain playable audio")
                check(stopped["recordings"]["sleepProtection"] == "standby", "Sleep protection was not released")
                recovery.audit.ffmpeg("-i", Path(retained["folder"]) / retained["filename"], "-f", "null", "-")
                rule = dict(stopped["recordings"]["schedules"][0], enabled=False)
                controller.mutate("upsertSchedule", schedule=rule)

            # An opted-in widget stays a client during an outage and can reconnect.
            os.kill(pid, signal.SIGTERM)
            recovery.wait_for(lambda: not recovery.alive(pid))
            unavailable = mode("unavailable")
            rejected = controller.command("startRecording", stationId="background", durationMinutes=1,
                                          revision=unavailable["recordings"]["revision"])
            check(not rejected["recordingMutationOK"] and len(fixture.requests["background"]) == (2 if transient else 1),
                  "Widget started a second scheduler while the service was down")
            controller.command("backgroundRecording", operation="retry")
            reattached = mode("running")["recordings"]
            check(reattached["sleepProtectionEnabled"], "Service restart lost opt-in sleep protection")
            check(len(capture_rows(reattached)) == (2 if transient else 1) and reattached["activeCount"] == 0,
                  "The service reopened a finished capture window")
            controller.command("backgroundRecording", operation="disable")
            off = mode("off")
            check(off["recordings"]["available"] and any(r["id"] == row["id"] for r in capture_rows(off["recordings"]))
                  and not pidfile.exists(), "Recorder did not hand the index back to the widget")
            print("PASS: scheduled audio and sleep protection continued through widget removal and two controller restarts")
        finally:
            if controller is not None:
                controller.close()
            fixture.stop.set()
            server.shutdown()
            server.server_close()
            if pidfile.exists():
                pid = int(pidfile.read_text())
                if recovery.alive(pid):
                    os.kill(pid, signal.SIGTERM)
                    recovery.wait_for(lambda: not recovery.alive(pid))
            if transient:
                manager_env = dict(os.environ, XDG_RUNTIME_DIR=f"/run/user/{os.getuid()}")
                subprocess.run(["/usr/bin/systemctl", "--user", "stop", transient], env=manager_env,
                               stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=25, check=False)
                with (output / "systemd.log").open("w") as journal:
                    subprocess.run(["/usr/bin/journalctl", "--user", "-u", transient, "--no-pager", "-n", "100"],
                                   env=manager_env, stdout=journal, stderr=subprocess.STDOUT, timeout=10, check=False)
            if (recorder_dir / "background.log").exists():
                shutil.copy2(recorder_dir / "background.log", output / "background.log")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--controller", type=Path, default=ROOT / "yakker-controller")
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--transient-systemd", action="store_true", help="Run recording under a temporary unit in the host user manager")
    args = parser.parse_args()
    args.output.mkdir(parents=True)
    run(args.controller.resolve(strict=True), args.output.resolve(), args.transient_systemd)
