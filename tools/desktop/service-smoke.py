"""Exercise a transient systemd --user recorder without enabling anything at login."""
import hashlib
import json
from pathlib import Path
import socket
import subprocess
import tempfile
import time

exe = Path("build/desktop/yakker-gio").resolve()
with tempfile.TemporaryDirectory(prefix="yakker-service-") as temp:
    root = Path(temp)
    unit = root.name + ".service"
    library = root / "yakker-go"
    prefs = library / "background"
    prefs.mkdir(parents=True, mode=0o700)
    (prefs / "preferences.json").write_text('{"enabled":true,"protocol":1}')
    name = hashlib.sha256(str(library).encode()).hexdigest()[:16] + ".sock"
    endpoint = root / "yakker-recording" / name
    subprocess.run(["systemd-run", "--user", "--collect", "--unit", unit,
                    "--property=RuntimeMaxSec=35", "--property=UMask=0077",
                    "--setenv=XDG_RUNTIME_DIR="+temp, "--setenv=HOME="+temp,
                    "--setenv=DBUS_SESSION_BUS_ADDRESS=", str(exe),
                    "--recording-service", str(library)], check=True)
    try:
        for i in range(100):
            if endpoint.is_socket():
                break
            time.sleep(.05)
        with socket.socket(socket.AF_UNIX) as client:
            client.settimeout(5)
            client.connect(str(endpoint))
            client.sendall(b'{"Version":1,"Request":{"Action":"snapshot"}}\n')
            data = json.load(client.makefile())
            assert not data["Error"] and data["Reply"]["Snapshot"]["available"]
            assert data["Reply"]["ServiceDigest"] == hashlib.sha256(exe.read_bytes()).hexdigest()
    finally:
        subprocess.run(["systemctl", "--user", "stop", unit], check=True)
    assert not endpoint.exists()
    print("PASS transient service, private library, executable digest and socket cleanup")
