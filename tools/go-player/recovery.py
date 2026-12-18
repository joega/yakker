"""Linux integration test. Run under dbus-run-session with two tone fixtures."""
import contextlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import re
import signal
import shutil
import subprocess
import tempfile
import threading
import time

from audit import binary, validate_clip

work = Path(tempfile.mkdtemp(prefix="recovery-", dir=binary.parent))
print(work, flush=True)
fixtures = [(binary.parent / ("tone." + ext)).read_bytes() for ext in ("aac", "mp3")]
runtime = Path(tempfile.mkdtemp(prefix="yakker-audio-"))
# All client tools target the private sockets explicitly. The policy-only
# session manager never enumerates physical audio or Bluetooth hardware.
env = dict(PATH="/usr/bin:/bin", HOME=str(runtime), XDG_RUNTIME_DIR=str(runtime),
           PIPEWIRE_RUNTIME_DIR=str(runtime), PIPEWIRE_REMOTE="pipewire-0",
           PULSE_SERVER="unix:" + str(runtime / "pulse/native"),
           ALSA_CONFIG_PATH="/dev/null", DBUS_SESSION_BUS_ADDRESS=os.environ["DBUS_SESSION_BUS_ADDRESS"])


class Station(BaseHTTPRequestHandler):
    connections = 0

    def do_GET(self):
        Station.connections += 1
        chunk = fixtures[min(Station.connections - 1, 1)]
        self.send_response(200)
        self.end_headers()
        try:
            while True:
                self.wfile.write(chunk)
                time.sleep(2)
        except (BrokenPipeError, ConnectionResetError):
            pass


def wait_for(predicate, description, seconds=12):
    until = time.monotonic() + seconds
    while time.monotonic() < until:
        try:
            if predicate():
                print("PASS", description, flush=True)
                return
        except subprocess.CalledProcessError:
            pass
        time.sleep(0.2)
    raise RuntimeError("timed out waiting for " + description)


def pulse(*args):
    return subprocess.check_output(["pactl", *args], env=env, text=True,
                                   stderr=subprocess.DEVNULL, timeout=3).strip()


def routed(name):
    sinks = json.loads(pulse("-f", "json", "list", "sinks"))
    inputs = json.loads(pulse("-f", "json", "list", "sink-inputs"))
    return any(s["name"] == name and s["state"] == "RUNNING" and
               any(i["sink"] == s["index"] for i in inputs) for s in sinks)


def stop(process):
    if process.poll() is None:
        process.terminate()
        try:
            process.wait(timeout=3)
        except subprocess.TimeoutExpired:
            process.kill()
            process.wait()


with contextlib.ExitStack() as stack:
    stack.callback(shutil.rmtree, runtime)
    log = stack.enter_context((work / "services.log").open("w"))

    def launch(*args, **kwargs):
        process = subprocess.Popen(args, env=env, cwd=work, stderr=log, **kwargs)
        stack.callback(stop, process)
        return process

    launch("pipewire", stdout=log)
    wait_for(lambda: (runtime / "pipewire-0").exists(), "private PipeWire core")
    launch("wireplumber", "-p", "policy", stdout=log)
    bridge = launch("pipewire-pulse", stdout=log)
    wait_for(lambda: pulse("info"), "private Pulse server")

    def speaker(name):
        return pulse("load-module", "module-null-sink", "sink_name=" + name)

    speaker("speaker_a")
    second = speaker("speaker_b")
    pulse("set-default-sink", "speaker_a")
    station = ThreadingHTTPServer(("127.0.0.1", 0), Station)
    threading.Thread(target=station.serve_forever, daemon=True).start()
    stack.callback(station.server_close)
    stack.callback(station.shutdown)
    player = launch(binary, f"http://127.0.0.1:{station.server_port}/",
                    stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True, bufsize=1)

    def send(line):
        print(line, file=player.stdin, flush=True)

    def status():
        send("status")
        while True:
            line = player.stdout.readline()
            if not line:
                raise RuntimeError("player exited")
            print(line.strip(), flush=True)
            if "buffered," in line:
                return float(re.search(r"([0-9.]+)s rendered", line)[1])

    wait_for(lambda: routed("speaker_a"), "first virtual speaker")
    wait_for(lambda: status() >= 3, "rendered audio")
    pulse("set-default-sink", "speaker_b")
    wait_for(lambda: routed("speaker_b"), "default output switch")
    pulse("unload-module", second)
    wait_for(lambda: routed("speaker_a"), "output removal")
    send("pause")
    before = status()
    player.send_signal(signal.SIGSTOP)
    try:
        time.sleep(6)
    finally:
        player.send_signal(signal.SIGCONT)
    wait_for(lambda: Station.connections >= 2, "resume and new stream connection")
    wait_for(lambda: routed("speaker_a"), "output after resume")
    assert status() == before, "pause lost on resume"
    send("clip 2 before.opus")
    send("resume")
    wait_for(lambda: status() > before + 2, "progress after resume")
    assert validate_clip(work / "before.opus") > 0
    stop(bridge)
    time.sleep(5)
    launch("pipewire-pulse", stdout=log)
    wait_for(lambda: pulse("info"), "Pulse restart")
    speaker("speaker_c")
    pulse("set-default-sink", "speaker_c")
    wait_for(lambda: routed("speaker_c"), "reconnected audio device", 20)
    send("live")
    baseline = status()
    wait_for(lambda: status() > baseline + 3, "rendering after output recovery")
    send("clip 2 after.opus")
    send("quit")
    assert player.wait(timeout=6) == 0
    assert validate_clip(work / "after.opus") > 0
    print("PASS non-silent clips before and after recovery")
