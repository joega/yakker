#!/usr/bin/env python3
"""Install the pinned Quickshell package inside the disposable CI container."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import urllib.request

ROOT = Path(__file__).resolve().parents[2]


def main():
    if os.geteuid() != 0 or not Path("/.dockerenv").exists():
        raise SystemExit("Run only inside the disposable native CI container as root.")
    lock = json.loads((ROOT / "tools/ci/native-runtime.json").read_text())
    with tempfile.TemporaryDirectory(prefix="yakker-native-runtime-") as tmp:
        package = Path(tmp) / Path(lock["quickshellUrl"]).name
        with urllib.request.urlopen(lock["quickshellUrl"], timeout=45) as response:
            raw = response.read((32 << 20) + 1)
        if len(raw) > 32 << 20 or hashlib.sha256(raw).hexdigest() != lock["quickshellSha256"]:
            raise SystemExit("Pinned Quickshell download failed its size/checksum check.")
        package.write_bytes(raw)
        subprocess.run(["pacman", "-U", "--noconfirm", str(package)], check=True)
    for package, key in (("qt6-base", "qtBase"), ("qt6-declarative", "qtDeclarative"), ("quickshell", "quickshellVersion")):
        actual = subprocess.check_output(["pacman", "-Q", package], text=True).strip().split()[1]
        if actual != lock[key]:
            raise SystemExit(f"Native runtime mismatch: {package} {actual}, expected {lock[key]}")


if __name__ == "__main__":
    main()
