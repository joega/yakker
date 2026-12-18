"""Sample the unlinked rewind file of a local disk endurance run.

Run alongside endurance.py --history disk, passing its JSONL log and the
executable under test. Size alone cannot detect a fallback to RAM after
the first wrap. Check write activity without reading any audio.
"""
import json
import os
from pathlib import Path
import sys
import time

log, exe = map(Path, sys.argv[1:])
with log.open() as f:
    header = json.loads(f.readline())
assert header["started"] and header["history"] == "disk"
proc = Path("/proc") / str(header["pid"])
last_mtime = inode = None
deadline = time.monotonic() + header["seconds"] + 120
while time.monotonic() < deadline:
    if not proc.exists():
        break
    try:
        assert (proc/"exe").samefile(exe)
        files = []
        for fd in (proc/"fd").iterdir():
            try:
                name = os.readlink(fd)
                if "/yakker-rewind-" in name:
                    assert name.endswith(" (deleted)")
                    files.append(fd.stat())
            except FileNotFoundError:
                continue
        stat, = files
        assert stat.st_nlink == 0 and stat.st_size <= 353 * 81920
        assert inode is None or stat.st_ino == inode
        assert last_mtime is None or stat.st_mtime_ns > last_mtime, "disk writes stopped"
        last_mtime, inode = stat.st_mtime_ns, stat.st_ino
        io = dict(line.split(": ") for line in (proc/"io").read_text().splitlines())
        print(json.dumps(dict(utc=time.strftime("%FT%TZ", time.gmtime()),
                              size=stat.st_size, mtime_ns=last_mtime,
                              wchar=int(io["wchar"]))), flush=True)
    except FileNotFoundError:
        if proc.exists():
            raise
        break
    time.sleep(60)
else:
    raise RuntimeError("player still running after endurance deadline")
