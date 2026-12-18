#!/usr/bin/env python3
"""Rehearse the 1.11 stable update locally. No publishing or production pin writes."""
import argparse
import gzip
import hashlib
import io
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tarfile
import tempfile

HERE = Path(__file__).resolve().parent
REPO = HERE.parents[3]
VERSION = "1.12.0"
OLD = "v1.11.0"
PLUGIN = "io.github.joega.yakker-gio"


def check(value, message):
    if not value:
        raise SystemExit(message)


def git(*args):
    return subprocess.check_output(["git", *args], cwd=REPO).decode().strip()


def digest(data):
    return hashlib.sha256(data).hexdigest()


def encode(obj):
    return (json.dumps(obj, indent=2, sort_keys=True) + "\n").encode()


def add_handoff(files, image):
    files["desktop.AppImage"] = image
    files["install-desktop.sh"] = (HERE.parent / "install.sh").read_bytes()
    files["import-listening.sh"] = (HERE / "import-listening.sh").read_bytes()
    card = files["UpdateCard.qml"].decode().rstrip()
    check(card.endswith("\n}"), "unexpected UpdateCard.qml")
    card = card.replace("automaticButton]", "automaticButton, desktopButton, importButton]")
    card = card.replace("enabled: root.updater.available", "enabled: !root.desktopBusy && root.updater.available")
    handoff = (HERE / "Handoff.qml.in").read_text().replace("@IMAGE_SHA256@", digest(image))
    files["UpdateCard.qml"] = ("import Quickshell.Io\n" + card[:-1] + handoff + "}\n").encode()
    panel = files["Panel.qml"].decode()
    check(panel.count("cursor <= 46") == 2 and panel.count("order.push(46)") == 1,
          "unexpected 1.11 keyboard order")
    panel = panel.replace("cursor <= 46", "cursor <= 48").replace(
        "order.push(46)", "order.push(46)\n"
        "        if (updatesCard.controls[3].enabled) order.push(47)\n"
        "        if (updatesCard.controls[4].enabled) order.push(48)")
    files["Panel.qml"] = panel.encode()


def package(work, arch, original, image, commit, rehearsal):
    # Read only the pinned archives. Preserve the 1.x CLI, controller and protocol.
    with tarfile.open(fileobj=io.BytesIO(original), mode="r:gz") as tar:
        files = {m.name.removeprefix("yakker/"): tar.extractfile(m).read() for m in tar}
    manifest = json.loads(files["manifest.json"])
    build = json.loads(files["BUILDINFO.json"])
    check(manifest["version"] == OLD[1:] and build["platform"] == "linux/" + arch,
          "incorrect legacy release")
    manifest["version"] = VERSION
    build.update(version=VERSION, legacySourceCommit=build["sourceCommit"],
                 sourceCommit=commit, rehearsal=rehearsal)
    if arch == "amd64":
        add_handoff(files, image)
        build.update(desktopSHA256=digest(image))
        (work / "original.tar.gz").write_bytes(original)
    files["manifest.json"] = encode(manifest)
    (work / "manifest.json").write_bytes(files["manifest.json"])
    files["BUILDINFO.json"] = encode(build)
    files.pop("INVENTORY.json")
    files["INVENTORY.json"] = encode({"schemaVersion": 1, "files": {k: digest(v) for k, v in files.items()}})
    archive = work / f"yakker-{VERSION}-linux-{arch}.tar.gz"
    with archive.open("wb") as out, gzip.GzipFile(fileobj=out, filename="", mode="wb", mtime=0) as gz:
        for name, data in sorted(files.items()):
            member = tarfile.TarInfo("yakker/" + name)
            member.size = len(data)
            member.mode = 0o755 if name in ("yakker-controller", "yakker") else 0o644
            # tarfile normally pads to 10 KiB. The 1.11 reader rejects that trailer.
            gz.write(member.tobuf(format=tarfile.USTAR_FORMAT))
            gz.write(data)
            gz.write(bytes(-len(data) % tarfile.BLOCKSIZE))
        gz.write(bytes(2 * tarfile.BLOCKSIZE))
    archive.with_suffix(".gz.sha256").write_text(f"{digest(archive.read_bytes())}  {archive.name}\n")
    print(archive.name, archive.stat().st_size, flush=True)


def rehearse(work, commit):
    # Compile the real old updater and its existing fake HTTP/shell boundary in isolation.
    source = work / "tag"
    source.mkdir()
    subprocess.run(["tar", "-x", "-C", source], check=True,
                   input=subprocess.check_output(["git", "archive", OLD], cwd=REPO))
    shutil.copyfile(HERE / "bridge_test.go.in", source / "internal/tool/bridge_test.go")
    env = dict(os.environ, BRIDGE_TEST_ROOT=str(work), BRIDGE_TEST_COMMIT=commit,
               TMPDIR=str(work), GOWORK="off")
    subprocess.run(["go", "test", "-count=1", "-run", "^TestLegacyDesktopBridge$", "-v",
                    "./internal/tool"], cwd=source, env=env, check=True)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--legacy", type=Path, default=REPO / "dist")
    p.add_argument("--image", type=Path, required=True, help="trusted local x86_64 build")
    p.add_argument("--sha256", required=True, help="expected digest of the reviewed AppImage")
    p.add_argument("--candidate", type=Path, help="retain verified artifacts in a new directory (stable builds only)")
    p.add_argument("--smoke", action="store_true", help="also click through the real installer in a private Omarchy shell")
    args = p.parse_args()
    lock = json.loads((REPO / "packaging/release-lock.json").read_bytes())
    check(lock["tag"] == OLD and lock["sourceCommit"] == git("rev-parse", OLD + "^{commit}"),
          "expected the v1.11.0 release pin and source tag")
    commit = git("rev-parse", "HEAD")
    version = (HERE.parents[1] / "VERSION").read_text().strip()
    if args.candidate:
        check(not args.candidate.exists(), "choose a new output directory")
        check(re.fullmatch(r"2\.\d+\.\d+", version) and not git("status", "--porcelain"),
              "candidate requires a clean checkout and stable 2.x desktop")
    image = args.image.read_bytes()
    check(len(image) <= 32 << 20 and digest(image) == args.sha256, "wrong image checksum or size")
    with tempfile.TemporaryDirectory(prefix="yakker-bridge-") as tmp:
        work = Path(tmp)
        # Execute only the reviewed bytes, never a substituted input path.
        app = work / "desktop.AppImage"
        app.write_bytes(image)
        app.chmod(0o700)
        subprocess.run([app, "--appimage-extract"], check=True, cwd=work, stdout=subprocess.DEVNULL)
        extracted = work / "squashfs-root"
        plugin = extracted / "usr/share/omarchy/plugins" / PLUGIN
        check((plugin / "yakker-controller").is_file() and
              json.loads((plugin / "manifest.json").read_bytes())["id"] == PLUGIN and
              subprocess.check_output([extracted / "AppRun", "-version"], text=True).strip() == "Yakker " + version,
              "expected current desktop version and bundled Phase 7 widget")
        for arch in ("amd64", "arm64"):
            original = (args.legacy / f"yakker-{OLD[1:]}-linux-{arch}.tar.gz").read_bytes()
            check(lock["archives"][arch] == {"sha256": digest(original), "size": len(original)},
                  f"unverified {arch} release")
            package(work, arch, original, image, commit, not args.candidate)
        rehearse(work, commit)
        if args.smoke or args.candidate:
            subprocess.run(["bash", HERE.parents[1] / "compositor.sh", "sway", "bash",
                            HERE / "check.sh", work / "installed"], check=True)
        if args.candidate:
            args.candidate.mkdir()
            for path in [*work.glob("yakker-*.tar.gz*"), work / "candidate-lock.json"]:
                shutil.copyfile(path, args.candidate / path.name)
        else:
            print("Rehearsal only. Discarding all temporary artifacts.")


if __name__ == "__main__":
    main()
