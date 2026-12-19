#!/usr/bin/env python3
"""Rehearse 1.11.0 through 1.11.3 -> current release in a temporary HOME without contacting GitHub or the shell.

Run after building both Linux release archives at HEAD. Only GNU tar, Go, Git and
the Go module cache are needed. --original-only validates the old inputs alone.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

REPO = Path(__file__).resolve().parents[1]
# Pinned from the published v1.11.0 release lock. The tag itself contains the
# previous lock, and a future checkout of main may point at a newer release.
OLD = "7529d7aa88b3dac9a7e50b676e9e013f02d0793b"
SHA256 = {
    "amd64": "43dbb9fcd021fc48ee1304eb575cb2d4c992645182fafd4ebb4431c4fa45ffe1",
    "arm64": "cc641bae55542ee807d96a8eb7e7a7796feb08cece512666ff58f18d46bc735c",
}


def git(*args):
    return subprocess.check_output(["git", *args], cwd=REPO)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--legacy", type=Path, default=REPO / "../../dist")
    parser.add_argument("--dist", type=Path, default=REPO / "dist")
    parser.add_argument("--original-only", action="store_true")
    args = parser.parse_args()
    previous = json.loads((REPO / "packaging/release-lock.json").read_text())
    current = json.loads((REPO / "manifest.json").read_text())["version"]
    for tag, commit, digests, folder in [
        ("v1.11.0", OLD, SHA256, args.legacy),
        ("v1.11.1", "f8ad1128dc4a0a43c1a897113126023a1b20e2d1", {
            "amd64": "002838ef79e0d980c8fbb831a1f7dd7d5910f84ca596760417e6c99af8e50b3c",
            "arm64": "b45300b54b777ab837c17d53be6fe77b88617e073799e68130d527bf390291df",
        }, args.dist),
        ("v1.11.2", "2d4bd8f179bab3a84386bf1eafe197b2f6aa28e3", {
            "amd64": "dc9cb372889f5d8f1a2456c5814fb2da676545ed96767325317d15561249188c",
            "arm64": "3186f36f911817afec1a4c0ca370dca6ff9362892bfba3f78e06c267b1c62529",
        }, args.dist),
        (previous["tag"], previous["sourceCommit"],
         {k: v["sha256"] for k, v in previous["archives"].items()}, args.dist),
    ]:
        if git("rev-parse", tag + "^{commit}").decode().strip() != commit:
            raise SystemExit(f"unexpected {tag} tag")
        print(f"Testing {tag} -> {current}", flush=True)
        rehearse(args, tag, commit, digests, folder, current)


def rehearse(args, tag, commit, digests, folder, current):
    head = git("rev-parse", "HEAD").decode().strip()
    with tempfile.TemporaryDirectory(prefix="yakker-upgrade-") as tmp:
        root = Path(tmp)
        for arch, expected in digests.items():
            name = f"yakker-{tag[1:]}-linux-{arch}.tar.gz"
            data = (folder / name).read_bytes()
            if hashlib.sha256(data).hexdigest() != expected:
                raise SystemExit(f"unexpected published archive digest: {name}")
            (root / name).write_bytes(data)
            if not args.original_only:
                name = f"yakker-{current}-linux-{arch}.tar.gz"
                for suffix in ("", ".sha256"):
                    shutil.copyfile(args.dist / (name + suffix), root / (name + suffix))
        source = root / "tag"
        source.mkdir()
        subprocess.run(["tar", "-x", "-C", source], check=True, input=git("archive", commit))
        shutil.copyfile(REPO / "tools/test-bridge-release.go.in", source / "internal/tool/bridge_test.go")
        env = dict(os.environ, BRIDGE_TEST_ROOT=tmp, BRIDGE_TEST_COMMIT=head, TMPDIR=tmp,
                   BRIDGE_OLD=tag[1:], BRIDGE_SOURCE=commit, BRIDGE_NEW=current,
                   GOWORK="off", GOPROXY="off", GOFLAGS="-mod=readonly")
        pattern = "^TestBridgeOriginal$" if args.original_only else "^TestBridge(Original|Release)$"
        subprocess.run(["go", "test", "-count=1", "-run", pattern, "-v", "./internal/tool"],
                       cwd=source, env=env, check=True)


if __name__ == "__main__":
    main()
