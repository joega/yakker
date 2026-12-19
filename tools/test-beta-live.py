#!/usr/bin/env python3
"""Opt-in online beta rehearsal with the local widget UI and CLI on private Sway.

Run after make build, or use --archive to test a newly built release.
Downloads and extracts the public channel's verified Linux AppImage. Never loads
the login session's shell, settings, desktop bus or recordings.
"""
import argparse
from contextlib import contextmanager
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
PLUGIN = "io.github.joega.yakker"
OMARCHY = Path(os.environ.get("OMARCHY_PATH", "/usr/share/omarchy")).resolve()
STUB = """#!/bin/sh
set -eu
test "$1" = io.github.joega.yakker
echo "$2" >> "$HOME/holds"
case "$2" in
    checkUpdate) echo 7 ;;
    status)
      # Startup backup checks may independently poll status.
      if [ "$(grep -c '^checkUpdate$' "$HOME/holds")" = 3 ] && [ ! -f "$HOME/blocked" ]; then
        touch "$HOME/blocked"
        echo '{"ready":true,"wanted":true,"controllerSerial":7,"activeRecordings":0,"updateHold":""}'
        exit 0
      fi
      echo '{"ready":true,"wanted":false,"controllerSerial":7,"activeRecordings":0,"updateHold":""}' ;;
    *) exit 1 ;;
esac
"""
BUS = """<busconfig>
  <type>session</type><listen>unix:tmpdir=/tmp</listen><auth>EXTERNAL</auth>
  <policy context="default"><allow send_destination="*"/><allow receive_sender="*"/><allow own="*"/></policy>
</busconfig>"""


def check(value, why):
    if not value:
        raise SystemExit(why)


def stage(home, local):
    dest = home / ".config/omarchy/plugins" / PLUGIN
    dest.parent.mkdir(parents=True)
    if local:
        dest.mkdir()
        for path in [*ROOT.glob("*.qml"), *(ROOT / name for name in (
                "manifest.json", "RecordingNotices.js", "qmldir", "stations.json",
                "recording-protocol.json", "yakker", "yakker-controller"))]:
            shutil.copy2(path, dest / path.name)
        shutil.copytree(ROOT / "assets", dest / "assets")
    else:
        version = json.loads((ROOT / "manifest.json").read_text())["version"]
        release = ROOT / f"dist/yakker-{version}-linux-amd64.tar.gz"
        sha = hashlib.sha256(release.read_bytes()).hexdigest()
        check(Path(str(release) + ".sha256").read_text().strip() == sha + "  " + release.name, "bad release digest")
        with tarfile.open(release) as archive:
            check(all(f.isfile() and f.name.startswith("yakker/") and ".." not in Path(f.name).parts for f in archive), "invalid release entries")
            archive.extractall(home, filter="data")
        (home / "yakker").rename(dest)
    manifest = json.loads((dest / "manifest.json").read_text())
    check(manifest["id"] == PLUGIN and (local or manifest["version"] == version), "unexpected widget")
    return dest, manifest["version"]


@contextmanager
def service(cmd, env, log):
    with subprocess.Popen(cmd, env=env, cwd=env["HOME"], stdout=log, stderr=subprocess.STDOUT) as child:
        try:
            yield child
        finally:
            child.terminate()
            try:
                child.wait(5)
            except subprocess.TimeoutExpired:
                child.kill()


def wait_for(path, child, log):
    for _ in range(200):
        if path.exists():
            return
        if child.poll() is not None:
            break
        time.sleep(.05)
    raise SystemExit(log.read_text())


def fingerprint(plugin):
    return {path.relative_to(plugin): (path.stat().st_mode, hashlib.sha256(path.read_bytes()).digest())
            for path in plugin.rglob("*") if path.is_file()}


def run(home, local):
    plugin, version = stage(home, local)
    before = fingerprint(plugin)
    config = home / "shell"
    config.mkdir()
    for item in (OMARCHY / "shell").iterdir():
        if item.name != "shell.qml":
            (config / item.name).symlink_to(item)
    # A file URL lets UpdateService resolve its executable beside the installed
    # component. Relative imports outside the shell root are blocked by qs.
    template = (ROOT / "tools/test-beta-live.qml").read_text()
    (config / "shell.qml").write_text(template.replace("__PLUGIN__", plugin.as_uri()))
    stub = home / "bin/omarchy-shell"
    stub.parent.mkdir()
    stub.write_text(STUB)
    stub.chmod(0o700)
    notify = stub.with_name("notify-send")
    notify.write_text('#!/bin/sh\necho "$@" >> "$HOME/notifications"\n')
    notify.chmod(0o700)
    beta = json.loads((ROOT / "packaging/desktop-preview.json").read_text())["version"]
    stable = json.loads((ROOT / "packaging/desktop-stable.json").read_text())["version"]
    env = {k: v for k, v in os.environ.items() if k.lower() in (
        "https_proxy", "http_proxy", "no_proxy", "ssl_cert_file", "ssl_cert_dir", "lang")}
    env.update(HOME=str(home), PATH=f"{stub.parent}:{OMARCHY}/bin:/usr/bin:/bin",
               TMPDIR=str(home), XDG_RUNTIME_DIR=str(home), XDG_CONFIG_HOME=str(home / ".config"),
               XDG_STATE_HOME=str(home / "state"), XDG_DATA_HOME=str(home / "data"),
               XDG_CACHE_HOME=str(home / "cache"), OMARCHY_PATH=str(OMARCHY),
               WLR_BACKENDS="headless", WLR_RENDERER="pixman", QT_QPA_PLATFORM="wayland",
               QT_QUICK_BACKEND="software", LIVE_VERSION=beta, LIVE_STABLE=stable, LIVE_CLI=str(plugin / "yakker"))
    bus = home / "bus.conf"
    bus.write_text(BUS.replace("unix:tmpdir=/tmp", f"unix:path={home}/bus"))
    sway = home / "sway.conf"
    sway.write_text("output * mode 1280x1000\nxwayland disable\n")
    log = home / "session.log"
    with log.open("w") as output, service(["dbus-daemon", "--nofork", "--config-file", bus], env, output) as daemon:
        wait_for(home / "bus", daemon, log)
        env["DBUS_SESSION_BUS_ADDRESS"] = env["DBUS_SYSTEM_BUS_ADDRESS"] = f"unix:path={home}/bus"
        with service(["sway", "-c", sway], env, output) as compositor:
            wait_for(home / "wayland-1", compositor, log)
            env["WAYLAND_DISPLAY"] = "wayland-1"
            result = subprocess.run([plugin / "yakker-controller"], cwd=plugin, env=env, text=True,
                                    input='{"action":"status","serial":7}\n{"action":"quit"}\n',
                                    capture_output=True, timeout=12, check=True)
            states = [json.loads(line) for line in result.stdout.splitlines()]
            check(any(s.get("version") == version and not s.get("wanted") for s in states), "controller not ready")
            result = subprocess.run(["quickshell", "--no-color", "-p", config], cwd=home, env=env,
                                    text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=530)
            print(result.stdout, flush=True)
            check(result.returncode == 0 and "BETA_LIVE_PASS" in result.stdout and not any(
                error in result.stdout for error in ("BETA_LIVE_FAILED", "TypeError", "ReferenceError", "FAIL!")),
                "beta controls failed")
            result = subprocess.run([plugin / "yakker", "beta", "status"], cwd=plugin, env=env, text=True,
                                    capture_output=True, timeout=10, check=True)
            state = json.loads(result.stdout)
            check(state["ok"] and not state["enabled"] and not state["installed"] and not state["canRollback"],
                  "rollback did not persist")
    notices = (home / "notifications").read_text()
    check(notices.count(f"Yakker Desktop {beta} is available") == 1, "wrong daily update notice")
    check(notices.count("Welcome to Yakker Desktop") == 1 and "monitor icon" in notices
          and "middle-click Yakker and choose Roll back Desktop" in notices, "wrong Desktop welcome")
    check(before == fingerprint(plugin), "1.x widget files changed")
    prefs = home / "data/yakker-go/desktop.json"
    data = json.loads(prefs.read_text())
    check(data["Listening"] == dict(Station="wzgc-fm", Muted=True, Volume=41) and data["Buffer"] == 15
          and data["Favorites"] == {"wbz-fm": True, "wzgc-fm": True} and data["AnnounceStarts"]
          and not data["Quiet"] and prefs.stat().st_mode & 0o777 == 0o600, "listening import differs")
    check(not (plugin.parent / (PLUGIN + "-gio")).exists(), "beta still active")
    [retired] = (home / ".config/omarchy").glob(".yakker-desktop-*/widget/manifest.json")
    desktop = json.loads(retired.read_text())
    check(desktop["id"] == PLUGIN + "-gio" and desktop["version"] == beta, "wrong rolled-back widget")
    calls = (home / "holds").read_text().splitlines()
    check(calls.count("checkUpdate") == 4 and (home / "blocked").exists()
          and all(calls[i+1:i+2] == ["status"] for i, op in enumerate(calls) if op == "checkUpdate"),
          "unexpected hold checks")
    print(f"Live beta passed: {version} -> {beta}, preferences copied, stable widget retained after rollback")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--archive", action="store_true")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="yakker-live-") as tmp:
        run(Path(tmp), not args.archive)
