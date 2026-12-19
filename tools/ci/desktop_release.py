"""Assemble tested native artifacts and generate reviewable pins. Never publish."""
import argparse
import hashlib
import json
import plistlib
import re
import struct
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
TARGETS = {
    "linux-x86_64": "linux-x86_64.AppImage",
    "windows-x64": "windows-x64.zip",
    "macos-apple-silicon": "macos-arm64.zip",
    "macos-intel": "macos-amd64.zip",
}


def require(condition, reason):
    if not condition:
        raise ValueError(reason)


def rank(version):
    # Match the managed widget's seven-digit bounds. Only .0 gets prereleases.
    m = re.fullmatch(r"2\.([01])\.(?:0-(beta|rc)\.([1-9][0-9]{0,6})|(0|[1-9][0-9]{0,6}))", version)
    require(m and version != "2.0.0-beta.1", f"Unsupported version {version}")
    return int(m[1]), {"beta": 0, "rc": 1, None: 2}[m[2]], int(m[3] or m[4])


def sha(data):
    return hashlib.sha256(data).hexdigest()


def check_hash(line, name, data):
    require(line.strip() in (sha(data) + "  " + name, sha(data) + " *" + name),
            f"Bad checksum for {name}")


def validate(path, target, version):
    require(not path.is_symlink() and 0 < path.stat().st_size <= 32 << 20, path.name)
    data = path.read_bytes()
    if target == "linux-x86_64":
        # Linux CI also extracts and checks the embedded version before upload.
        require(data[:6] == b"\x7fELF\x02\x01" and data[8:11] == b"AI\x02"
                and data[18:20] == b"\x3e\x00", "Expected an x86-64 type 2 AppImage")
        return data
    with zipfile.ZipFile(path) as z:
        names = z.namelist()
        require(len(names) == len(set(names)) and sum(x.file_size for x in z.infolist()) < 128 << 20
                and all(not n.startswith("/") and ".." not in n.split("/") and "\\" not in n
                        and ":" not in n for n in names) and z.testzip() is None, "Invalid ZIP")
        if target == "windows-x64":
            raw = z.read("Yakker.exe")
            check_hash(z.read("Yakker.exe.sha256").decode(), "Yakker.exe", raw)
            offset = struct.unpack_from("<I", raw, 60)[0]
            require(raw[:2] == b"MZ" and raw[offset:offset+6] == b"PE\0\0\x64\x86", target)
        else:
            info = plistlib.loads(z.read("Yakker.app/Contents/Info.plist"))
            require(info["CFBundleShortVersionString"] == version.split("-")[0]
                    and info["CFBundleIdentifier"] == "io.github.joega.Yakker", "Wrong app")
            raw = z.read("Yakker.app/Contents/MacOS/Yakker")
            cpu = 0x100000c if target.endswith("silicon") else 0x1000007
            require(struct.unpack_from("<II", raw) == (0xfeedfacf, cpu), target)
        require(version.encode() in raw, "Wrong executable version")
    return data


def assemble(source, output, version):
    rank(version)
    assets = {}
    for target, suffix in TARGETS.items():
        name = f"Yakker-{version}-{suffix}"
        folder = source / ("Yakker-" + target)
        require({p.name for p in folder.iterdir()} == {name, name + ".sha256"}, target)
        data = validate(folder / name, target, version)
        check_hash((folder / (name + ".sha256")).read_text(), name, data)
        assets[name] = data
    assets["SHA256SUMS"] = "".join(f"{sha(assets[n])}  {n}\n" for n in sorted(assets)).encode()
    output.mkdir(parents=True, exist_ok=False)
    for name, data in assets.items():
        (output / name).write_bytes(data)
        if name.endswith(".AppImage"):
            (output / name).chmod(0o755)


def verify(folder, meta, version):
    rank(version)
    tag = "v" + version
    require(meta["tagName"] == tag and meta["isDraft"] is False
            and meta["isPrerelease"] is ("-" in version)
            and meta["url"] == "https://github.com/joega/yakker/releases/tag/" + tag,
            "Wrong public release or channel")
    assets = {}
    for target, suffix in TARGETS.items():
        name = f"Yakker-{version}-{suffix}"
        assets[name] = validate(folder / name, target, version)
    sums = "".join(f"{sha(assets[n])}  {n}\n" for n in sorted(assets)).encode()
    require((folder / "SHA256SUMS").read_bytes() == sums, "Bad SHA256SUMS")
    assets["SHA256SUMS"] = sums
    require({p.name for p in folder.iterdir()} == assets.keys(), "Unexpected release files")
    expected = {n: ("sha256:" + sha(b), len(b)) for n, b in assets.items()}
    require(len(meta["assets"]) == len(expected) and expected ==
            {a["name"]: (a["digest"], a["size"]) for a in meta["assets"]}, "GitHub digest mismatch")
    data = assets[f"Yakker-{version}-linux-x86_64.AppImage"]
    return dict(schemaVersion=1, version=version, linuxAMD64=dict(size=len(data), sha256=sha(data)))


PREVIEW = "desktop-preview.json"
STABLE = "desktop-stable.json"
LEGACY = "desktop-lock.json"  # 1.11.4 can only parse 2.0.x.


def promote(current, pin):
    version = pin["version"]
    candidate = rank(version)
    files = [PREVIEW]
    if "-" not in version:
        files.append(STABLE)
    if version.startswith("2.0."):
        files.append(LEGACY)
    updates = {}
    for name in files:
        previous = current[name]
        current_version = previous["version"]
        old = rank(current_version)
        require(previous["schemaVersion"] == 1 and
                (name != LEGACY or current_version.startswith("2.0.")) and
                (name != STABLE or "-" not in current_version),
                f"Invalid existing pin for {name}")
        # A 2.0 maintenance release may follow a 2.1 preview or stable release.
        # Advance only those channels that are still on 2.0.
        if old[0] > candidate[0]:
            continue
        require(old < candidate or previous == pin,
                f"Refusing downgrade or changed bytes for {name}")
        updates[name] = pin
    return updates


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=["assemble", "verify", "pins"])
    parser.add_argument("source", type=Path)
    parser.add_argument("--output", type=Path)
    parser.add_argument("--metadata", type=Path)
    args = parser.parse_args()
    version = (ROOT / "tools/desktop/VERSION").read_text().strip()
    if args.mode == "assemble":
        require(args.output, "Provide a new --output directory")
        assemble(args.source, args.output, version)
    else:
        require(args.metadata, "Provide --metadata from gh release view")
        pin = verify(args.source, json.loads(args.metadata.read_text()), version)
        if args.mode == "pins":
            require(args.output, "Provide a new --output directory")
            current = {n: json.loads((ROOT / "packaging" / n).read_text())
                       for n in [PREVIEW, STABLE, LEGACY]}
            pins = promote(current, pin)
            args.output.mkdir(parents=True, exist_ok=False)
            for name, value in pins.items():
                (args.output / name).write_text(json.dumps(value, indent=2) + "\n")
    print(args.mode, version, "OK")


if __name__ == "__main__":
    main()
