"""Check CRC recovery on a private test player's own disposable audio fixture."""
from http.server import ThreadingHTTPServer
import json
import os
from pathlib import Path
import selectors
import subprocess as sp
import sys
import tempfile
import threading

import compare


def flip_bit(player, cache):
    # Restrict the fault to an unlinked file created under this invocation's
    # unique cache by this exact child. Open without truncating and recheck
    # the inode after opening in case the descriptor was recycled.
    directory = cache / "yakker"
    files = []
    for fd in Path(f"/proc/{player.pid}/fd").iterdir():
        try:
            target = fd.readlink()
            if target.parent == directory and target.match("yakker-rewind-* (deleted)"):
                files.append((fd, fd.stat()))
        except FileNotFoundError:
            continue
    (fd, info), = files
    if player.poll() is not None or info.st_nlink or info.st_size < 4 * 81920:
        raise RuntimeError("expected four completed private pages")
    with fd.open("r+b", buffering=0) as f:
        opened = os.fstat(f.fileno())
        if not os.path.samestat(info, opened) or opened.st_nlink:
            raise RuntimeError("test descriptor changed")
        original = os.pread(f.fileno(), 1, 0)
        if os.pwrite(f.fileno(), bytes([original[0] ^ 1]), 0) != 1:
            raise RuntimeError("fault injection failed")
    return fd, info


def verify(player, cache):
    name = "org.mpris.MediaPlayer2.Yakker"
    sp.run(["gdbus", "wait", "--session", "--timeout", "12", name], check=True)

    def command(method, *args):
        sp.run(["gdbus", "call", "--session", "--dest", name, "--object-path",
                "/org/mpris/MediaPlayer2", "--method",
                "org.mpris.MediaPlayer2.Player." + method, "--", *args],
               check=True, timeout=5, stdout=sp.DEVNULL)

    with selectors.DefaultSelector() as ready:
        ready.register(player.stdout, selectors.EVENT_READ)

        def frames():
            assert ready.select(10), "missing frame report"
            line = player.stdout.readline()
            assert line.startswith("frames "), line
            return [int(n) / 48000 for n in line.split()[1:]]

        command("Play")
        for _ in range(9):
            end, cursor, played = frames()
            if end > 24:
                break
        assert end > 24 and end - cursor < 2
        fd, info = flip_bit(player, cache)
        command("Seek", "-1800000000")
        recovered, position, after = frames()
        assert recovered - position < 2 and after - played > 3
        end2, cursor2, played2 = frames()
        assert end2 - cursor2 < 2 and played2 - after > 4
        # The new RAM ring should have enough history for this cold seek.
        command("Seek", "-5000000")
        end3, cursor3, played3 = frames()
        assert 4 < end3 - cursor3 < 6 and played3 - played2 > 4
        assert info.st_size == fd.stat().st_size, "disk history still growing"
        command("Stop")
        print(json.dumps(dict(injected_at=round(end, 2), file_bytes=info.st_size,
                              recovery_lag=round(recovered-position, 2),
                              ram_rewind_lag=round(end3-cursor3, 2),
                              rendered_after=round(played3-played, 2))))


if not __debug__ or Path.home() != Path(os.environ["XDG_RUNTIME_DIR"]):
    raise RuntimeError("run inside compositor.sh with Python assertions enabled")
exe = Path(sys.argv[1]).resolve()
compare.audio = Path(sys.argv[2]).read_bytes()
Path(os.environ["XDG_CACHE_HOME"]).mkdir(parents=True, exist_ok=True)
with tempfile.TemporaryDirectory(dir=os.environ["XDG_CACHE_HOME"]) as tmp, \
        ThreadingHTTPServer(("127.0.0.1", 0), compare.Radio) as server:
    threading.Thread(target=server.serve_forever, daemon=True).start()
    with sp.Popen([exe, "-null", "-diagnostics", "-stream",
                   f"http://127.0.0.1:{server.server_port}/test.mp3"],
                  stdout=sp.PIPE, text=True,
                  env=dict(os.environ, XDG_CACHE_HOME=tmp, YAKKER_REWIND="disk")) as proc:
        try:
            verify(proc, Path(tmp))
        finally:
            proc.terminate()
            proc.wait(timeout=5)
