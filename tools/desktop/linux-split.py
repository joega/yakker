"""Run only inside compositor.sh with a disposable home, bus and display."""
import os
from pathlib import Path
import signal
import subprocess as sp
import sys
import threading
import time
from http.server import ThreadingHTTPServer

import compare

if not __debug__ or os.environ["HOME"] != os.environ["XDG_RUNTIME_DIR"] or not os.environ["DBUS_SESSION_BUS_ADDRESS"]:
    raise RuntimeError("use compositor.sh with assertions enabled")
exe = Path(sys.argv[1]).resolve()
compare.audio = Path(sys.argv[2]).read_bytes()
name = "org.mpris.MediaPlayer2.Yakker"
requests = []


class Station(compare.Radio):
    def do_GET(self):
        requests.append(self.path)
        super().do_GET()


def await_state(check):
    until = time.monotonic()+12
    while time.monotonic() < until:
        assert player.poll() is None, player.returncode
        result = check()
        if result:
            return result
        time.sleep(.1)
    raise TimeoutError(check)


def gui():
    for task in Path(f"/proc/{player.pid}/task").glob("*/children"):
        try:
            for pid in task.read_text().split():
                proc = Path("/proc")/pid
                if b"-gui-child" in (proc/"cmdline").read_bytes().split(b"\0") and (proc/"exe").samefile(exe):
                    return int(pid)
        except FileNotFoundError:
            continue


def media(method, *args):
    return sp.check_output(["gdbus", "call", "--session", "--dest", name,
                            "--object-path", "/org/mpris/MediaPlayer2", "--method", method, *args],
                           timeout=5, text=True)


def status():
    return media("org.freedesktop.DBus.Properties.Get", "org.mpris.MediaPlayer2.Player", "PlaybackStatus")


def launch(*args):
    return sp.run([exe, *args], timeout=6, capture_output=True, text=True)


with ThreadingHTTPServer(("127.0.0.1", 0), Station) as server:
    threading.Thread(target=server.serve_forever, daemon=True).start()
    url = f"http://127.0.0.1:{server.server_port}/station.mp3"
    with sp.Popen([exe, "-background", "-expanded", "-null", "-stream", url]) as player:
        try:
            sp.run(["gdbus", "wait", "--session", "--timeout", "10", name], check=True)
            launch("-background").check_returncode()
            assert not gui()
            media("org.mpris.MediaPlayer2.Player.Play")
            await_state(lambda: requests and "Playing" in status())
            for cycle in range(2):
                launch().check_returncode()
                pid = await_state(gui)
                await_state(lambda: compare.sample(pid)[2] > 60)
                time.sleep(1)
                assert "close the player window" in launch("-quit-background").stderr
                handle = os.pidfd_open(pid)
                try:
                    assert gui() == pid
                    signal.pidfd_send_signal(handle, signal.SIGKILL)
                finally:
                    os.close(handle)
                await_state(lambda: not gui())
                media("org.mpris.MediaPlayer2.Player.Pause")
                await_state(lambda: "Paused" in status())
                media("org.mpris.MediaPlayer2.Player.Play")
                await_state(lambda: "Playing" in status())
            assert len(requests) == 1, requests
            launch("-quit-background").check_returncode()
            assert player.wait(timeout=8) == 0
            print(os.environ["XDG_CURRENT_DESKTOP"], "passed two relaunch and GUI crash cycles on one stream")
        finally:
            if player.poll() is None:
                player.terminate()
            server.shutdown()
