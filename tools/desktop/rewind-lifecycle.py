"""Check disk → unavailable cache → disk in one isolated packaged player."""
from http.server import ThreadingHTTPServer
import json
import os
from pathlib import Path
import selectors
import subprocess as sp
import sys
import tempfile
import threading
import time

import compare

binary = Path(sys.argv[1]).resolve()
compare.audio = Path(sys.argv[2]).read_bytes()
assert Path.home() == Path(os.environ['XDG_RUNTIME_DIR'])
assert os.environ['XDG_CURRENT_DESKTOP'] == 'sway'
name = 'org.mpris.MediaPlayer2.Yakker'


def call(method, *values):
    sp.run(['gdbus', 'call', '--session', '--dest', name, '--object-path',
            '/org/mpris/MediaPlayer2', '--method', 'org.mpris.MediaPlayer2.Player.' + method,
            '--', *values], timeout=5, check=True, stdout=sp.DEVNULL)


def rings(p):
    found = []
    for fd in Path(f'/proc/{p.pid}/fd').iterdir():
        try:
            target = os.readlink(fd)
            if '/yakker-rewind-' in target:
                info = fd.stat()
                assert info.st_nlink == 0 and target.endswith(' (deleted)')
                found.append(info.st_size)
        except FileNotFoundError:
            continue
    return found


def exercise(p, cache):
    sp.run(['gdbus', 'wait', '--session', '--timeout', '12', name], check=True)
    with selectors.DefaultSelector() as ready:
        ready.register(p.stdout, selectors.EVENT_READ)

        def counters():
            assert ready.select(12), 'missing diagnostic'
            line = p.stdout.readline()
            assert line.startswith('frames '), line
            return [int(v)/48000 for v in line.split()[1:]]

        path = cache / 'yakker'
        for cycle in range(3):
            if cycle == 1:
                path.rmdir()  # Must be empty after Stop.
                path.write_text('cache unavailable')
            elif cycle == 2:
                assert path.read_text() == 'cache unavailable'
                path.unlink()
            call('Play')
            deadline = time.monotonic() + 25
            while True:
                end, pos, before = counters()
                if before >= 12:
                    break
                assert time.monotonic() < deadline
            assert end-pos < 2
            files = rings(p)
            if cycle == 1:
                assert not files
            else:
                assert len(files) == 1 and files[0] >= 2*81920
            call('Seek', '-10000000')
            end, pos, after = counters()
            assert 8 < end-pos < 12 and after-before > 3, (end, pos, before, after)
            call('Stop')
            deadline = time.monotonic() + 5
            while rings(p):
                assert time.monotonic() < deadline, 'rewind descriptor leaked'
                time.sleep(.05)
            time.sleep(.5)
            print(json.dumps(dict(cycle=cycle+1, disk=files, behind=round(end-pos, 2),
                                  advanced=round(after-before, 2), released=True)), flush=True)
    sp.run(['swaymsg', f'[pid={p.pid}] kill'], check=True, stdout=sp.DEVNULL)
    assert p.wait(timeout=10) == 0


Path(os.environ["XDG_CACHE_HOME"]).mkdir(parents=True, exist_ok=True)
with tempfile.TemporaryDirectory(dir=os.environ["XDG_CACHE_HOME"]) as cache:
    env = dict(os.environ, XDG_CACHE_HOME=cache, YAKKER_REWIND='disk')
    with ThreadingHTTPServer(('127.0.0.1', 0), compare.Radio) as server:
        threading.Thread(target=server.serve_forever, daemon=True).start()
        with sp.Popen([binary, '-null', '-diagnostics', '-stream',
                       f'http://127.0.0.1:{server.server_port}/tone.mp3'],
                      env=env, stdout=sp.PIPE, text=True) as player:
            try:
                exercise(player, Path(cache))
            finally:
                if player.poll() is None:
                    player.kill()
