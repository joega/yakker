"""Run the packaged Windows GUI and test binaries under Wine on a private display."""
from http.server import ThreadingHTTPServer
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import threading
import zipfile

import compare


def main(archive, fixture):
    if not os.environ.get("WINEPREFIX"):
        raise SystemExit("Set WINEPREFIX to a disposable QA prefix first")
    folder = compare.build / "windows"
    compare.audio = fixture.read_bytes()
    os.environ["YAKKER_MP3"] = subprocess.check_output(
        ["winepath", "-w", fixture.resolve()], text=True, timeout=60).strip()
    for suite in ("desktop", "engine", "recording"):
        # Explorer can keep inherited pipe handles open after the test
        # completes. Wait on the test process and read its log directly.
        with tempfile.TemporaryFile(mode="w+t", errors="replace") as log:
            try:
                run = subprocess.run(["wine", folder / (suite + ".test.exe"), "-test.v", "-test.timeout=3m"],
                                     stdout=log, stderr=log, timeout=210)
            finally:
                log.seek(0)
                output = log.read()
                print(output, flush=True)
        run.check_returncode()
        if suite == "desktop" and "--- PASS: TestWindowsLivePlayer" not in output:
            raise RuntimeError("loopback test did not run")

    with tempfile.TemporaryDirectory(dir=folder) as work, zipfile.ZipFile(archive) as package:
        for name in ("Yakker.exe", "Yakker.exe.sha256"):
            package.extract(name, work)
        subprocess.run(["sha256sum", "-c", "Yakker.exe.sha256"], cwd=work, check=True)
        with ThreadingHTTPServer(("127.0.0.1", 0), compare.Radio) as server:
            threading.Thread(target=server.serve_forever, daemon=True).start()
            url = f"http://127.0.0.1:{server.server_port}/radio.mp3"
            # Wine helpers can outlive the GUI and inherit its stderr pipe.
            # Wait for the actual player and keep its diagnostics on timeout.
            with tempfile.TemporaryFile(mode="w+t") as log:
                try:
                    run = subprocess.run(["wine", "Yakker.exe", "-bench", "-null", "-data", ".", "-stream", url],
                                         cwd=work, stdout=log, stderr=log, timeout=60)
                finally:
                    log.seek(0)
                    output = log.read()
                    print(output, flush=True)
            run.check_returncode()
            frames = [int(n) for n in re.findall(r"rendered=(\d+)", output)]
            if len(frames) != 3 or frames[1] < 4 * 48000 or frames[2] <= frames[1]:
                raise RuntimeError("missing playback before or after expansion and seek")


if __name__ == "__main__":
    if len(sys.argv) != 3 or Path(sys.argv[2]).suffix.lower() != ".mp3":
        raise SystemExit("usage: windows-smoke.py PLAYER.zip FIXTURE.mp3")
    main(Path(sys.argv[1]), Path(sys.argv[2]))
