"""Run via compositor.sh kwin or plasma with a staged Yakker executable.

Use normal playback with timed silent audio. Observe the actual Wayland
surface and rendered audio separately, including while the window is hidden.
"""
import argparse
from http.server import ThreadingHTTPServer
import os
from pathlib import Path
import re
import subprocess as sp
import threading
import time

import compare


def call(dest, path, method, *args):
    return sp.check_output(["gdbus", "call", "--session", "--dest", dest,
                            "--object-path", path, "--method", method, "--", *args],
                           text=True, timeout=6).strip()


def wait_for(check, description, seconds=6):
    until = time.monotonic() + seconds
    while time.monotonic() < until:
        result = check()
        if result:
            return result
        time.sleep(.1)
    raise RuntimeError("Timed out waiting for " + description)


kwin = "org.kde.KWin"
media = "org.mpris.MediaPlayer2"
home = Path.home()


def owner_pid(name):
    bus = "org.freedesktop.DBus"
    owner = call(bus, "/org/freedesktop/DBus", bus + ".GetConnectionUnixProcessID", name)
    return int(re.search(r"uint32 (\d+)", owner)[1])


def private_session():
    # A workspace change or script must never reach the login compositor.
    if (os.getenv("XDG_CURRENT_DESKTOP") != "KDE" or
            str(home) != os.getenv("XDG_RUNTIME_DIR") or
            not (home / "compositor.log").is_file()):
        raise SystemExit("Use compositor.sh kwin or plasma")
    sp.run(["gdbus", "wait", "--session", "--timeout", "8", kwin], check=True)
    pid = owner_pid(kwin)
    cmd = Path(f"/proc/{pid}/cmdline").read_bytes().split(b"\0")
    if b"--virtual" not in cmd or not os.path.samefile(f"/proc/{pid}/fd/1", home / "compositor.log"):
        raise SystemExit("KWin is not the virtual compositor owned by this test")
    return pid


def lock_virtual_display(pid):
    # Only request a lock from this test's own virtual KWin. The disposable
    # session exits while still locked. No credentials or unlock are needed.
    saver = "org.freedesktop.ScreenSaver"
    sp.run(["gdbus", "wait", "--session", "--timeout", "8", saver], check=True)
    if owner_pid(saver) != pid:
        raise SystemExit("Screen locker does not belong to this virtual KWin")
    call(saver, "/ScreenSaver", saver + ".Lock")
    wait_for(lambda: call(saver, "/ScreenSaver", saver + ".GetActive") == "(true,)",
             "virtual lock screen")


def media_command(action):
    call(media + ".Yakker", "/org/mpris/MediaPlayer2", media + ".Player." + action)


def change(player, action, expected):
    # Use the disposable second desktop's name for a synchronous readback
    # of the window state. KWin script logging depends on distro defaults.
    script = home / "yakker-test.js"
    script.write_text(f"""
const w = workspace.windowList().find(win => win.pid === {player.pid});
if (w) {{
    {action}
    workspace.desktops[1].name = "Yakker-" + w.minimized + "-" +
        (workspace.currentDesktop === w.desktops[0]);
}}
""")
    api = "org.kde.kwin.Scripting."
    result = call(kwin, "/Scripting", api + "loadScript", str(script), "yakker-test")
    ident = int(result.strip("(),"))
    if ident < 0:
        raise RuntimeError("Unable to load KWin test script")
    try:
        call(kwin, f"/Scripting/Script{ident}", "org.kde.kwin.Script.run")
        state = call(kwin, "/VirtualDesktopManager", "org.freedesktop.DBus.Properties.Get",
                     kwin + ".VirtualDesktopManager", "desktops")
        if "Yakker-" + expected not in state:
            raise RuntimeError(f"KWin action {action} failed: {state}")
    finally:
        call(kwin, "/Scripting", api + "unloadScript", "yakker-test")


def exercise(player, locked):
    trace = home / "wayland.log"
    diagnostics = home / "audio.log"

    def commits():
        log = trace.read_text(errors="replace")
        match = re.search(r"get_xdg_surface\(.*?, (wl_surface[#@]\d+)\)", log)
        return log.count(match[1] + ".commit()") if match else 0

    def advancing():
        initial = commits()
        wait_for(lambda: commits() >= initial + 2, "two new visible surface commits")

    def played():
        frames = re.findall(r"^frames \d+ \d+ (\d+)$", diagnostics.read_text(), re.M)
        return int(frames[-1]) if frames else 0

    sp.run(["gdbus", "wait", "--session", "--timeout", "10", media + ".Yakker"], check=True)
    wait_for(lambda: commits() >= 2, "initial surface and buffer commits")
    media_command("Play")
    if not locked:
        advancing()
    wait_for(played, "rendered audio", 12)
    call(kwin, "/VirtualDesktopManager", kwin + ".VirtualDesktopManager.createDesktop", "1", "Test")
    if locked:
        # A blocked eglSwapBuffers can leave MPRIS and audio healthy. Only a
        # window-system close proves the GUI is still dispatching events.
        hidden = commits()
        start = played()
        wait_for(lambda: played() >= start + 4 * 48000, "locked playback", 8)
        if commits() != hidden:
            raise RuntimeError("Player continued drawing under the lock screen")
        close(player)
        print("Locked launch, playback and Wayland close passed")
        return
    transitions = [
        ("minimize", "w.minimized = true;", "true-true", "w.minimized = false;"),
        ("workspace", "workspace.currentDesktop = workspace.desktops[1];", "false-false",
         "workspace.currentDesktop = workspace.desktops[0];"),
    ]
    for name, hide, expected, restore in transitions:
        change(player, hide, expected)
        time.sleep(1.5)  # Let the transition animation and final frame settle.
        hidden = commits()
        start = played()
        wait_for(lambda: played() > start, "first hidden audio report", 8)
        first = played()
        wait_for(lambda: played() >= first + 4 * 48000, "ongoing hidden playback", 8)
        if commits() != hidden:
            raise RuntimeError(f"{name}: window continued committing hidden frames")
        change(player, restore, "false-true")
        advancing()
        print(f"{name}: {(played()-first)/48000:.2f}s of hidden playback, "
              "no hidden redraws, resumed frame commits", flush=True)

    # The long hides above check steady state. Rapid transitions can also
    # suspend the surface while a frame is already queued.
    start = played()
    for _ in range(10):
        for _, hide, expected, restore in transitions:
            change(player, hide, expected)
            change(player, restore, "false-true")
        before = commits()
        wait_for(lambda: commits() > before, "redraw after rapid workspace switch")
    advancing()
    wait_for(lambda: played() > start, "audio after rapid transitions", 8)
    close(player)
    print("Ten rapid minimize and desktop round trips passed")


def close(player):
    change(player, "w.closeWindow();", "false-true")
    if player.wait(timeout=8) != 0:
        raise RuntimeError("Abnormal exit")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--compact", action="store_true")
    parser.add_argument("--locked", action="store_true", help="start behind the private KWin lock screen")
    args = parser.parse_args()
    pid = private_session()
    if args.locked:
        lock_virtual_display(pid)
    compare.audio = (Path(__file__).resolve().parents[1] / "ci/tone.mp3").read_bytes()
    with (ThreadingHTTPServer(("127.0.0.1", 0), compare.Radio) as radio,
          (home / "wayland.log").open("w") as trace, (home / "audio.log").open("w") as diagnostics):
        threading.Thread(target=radio.serve_forever, daemon=True).start()
        cmd = [args.binary.resolve(), "-null", "-diagnostics", "-compact" if args.compact else "-expanded",
               "-stream", f"http://127.0.0.1:{radio.server_port}/radio.mp3"]
        with sp.Popen(cmd, env=dict(os.environ, WAYLAND_DEBUG="client"),
                      stdout=diagnostics, stderr=trace) as player:
            try:
                exercise(player, args.locked)
            finally:
                if player.poll() is None:
                    player.kill()
                radio.shutdown()


if __name__ == "__main__":
    main()
