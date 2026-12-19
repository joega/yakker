#!/usr/bin/env python3
"""Stage the desktop widget from shared 1.x QML. Packaging adds yakker-controller."""
import argparse
import json
from pathlib import Path
import shutil
import subprocess

ORIGINAL = "io.github.joega.yakker"
DESKTOP = ORIGINAL + "-gio"
HERE = Path(__file__).resolve().parent


def stage(repo, dest, plugin_id, version):
    if plugin_id not in (ORIGINAL, DESKTOP):
        raise ValueError("unexpected plugin id")
    dest.mkdir(parents=True, exist_ok=True)
    if any(dest.iterdir()):
        raise ValueError("use an empty staging directory")
    manifest = json.loads((repo / "manifest.json").read_text())
    manifest.update(id=plugin_id, name="Yakker Desktop", version=version,
                    description="Control Yakker Desktop playback, clips, recordings and schedules from the bar.")
    manifest["barWidget"]["displayName"] = manifest["name"]
    (dest / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")
    # Only ship components in the desktop module. No 1.x updater, backup tool
    # or external media diagnostics. Recording metadata stays with the engine.
    files = {"BarWidget.qml", "Panel.qml"}
    with (dest / "qmldir").open("w") as out:
        for line in (repo / "qmldir").read_text().splitlines():
            name = line.split()[-1]
            if name in {"UpdateCard.qml", "UpdateService.qml", "BackupCard.qml", "DiagnosticsCard.qml"}:
                continue
            files.add(name)
            print(line, file=out)
        print("LiveTools 1.0 LiveTools.qml", file=out)
    shutil.copyfile(HERE / "LiveTools.qml", dest / "LiveTools.qml")
    for name in files:
        shutil.copyfile(repo / name, dest / name)
    subprocess.run(["patch", "-p1", "--batch", "--forward", "--fuzz=0",
                    "-i", str(HERE / "desktop.patch")], cwd=dest, check=True)
    for name in ("Panel.qml", "BarWidget.qml"):
        path = dest / name
        content = path.read_text()
        key = f'moduleName: "{ORIGINAL}"'
        if content.count(key) != 1:
            raise ValueError(f"unexpected moduleName in {name}")
        path.write_text(content.replace(key, f'moduleName: "{plugin_id}"'))
    shutil.copytree(repo / "assets", dest / "assets")
    shutil.copyfile(repo / "stations.json", dest / "stations.json")
    shutil.copytree(HERE / "i18n", dest / "i18n")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("repo", type=Path)
    parser.add_argument("dest", type=Path)
    parser.add_argument("plugin_id", choices=(DESKTOP, ORIGINAL))
    parser.add_argument("version")
    stage(**vars(parser.parse_args()))
