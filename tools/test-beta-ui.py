#!/usr/bin/env python3
"""Drive the real Listening panel with a local CLI fixture, no live Omarchy session."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
SHELL = Path(os.environ.get("OMARCHY_PATH", "/usr/share/omarchy")) / "shell"
MOCK = '''#!/usr/bin/env python3
import json, sys
from pathlib import Path
assert sys.argv[1] == "beta"
op = sys.argv[2]
log = Path.home() / "actions"
with log.open("a") as out:
    print(*sys.argv[2:], file=out)
state = Path.home() / "status"
if op == "status" and state.exists():
    print("usage: yakker update")
    sys.exit(2)
data = json.loads(state.read_text()) if state.exists() else dict(
    ok=True, enabled=False, supported=True, version="", installed="", message="", canRollback=False)
data.update(message=op, ok=True)
if op == "enable" or op == "disable":
    data.update(enabled=op == "enable", preview=False, version="")
elif op == "preview" or op == "stable":
    assert data["enabled"]
    data.update(preview=op == "preview", version="")
elif op == "check":
    assert data["enabled"] and data["preview"]
    data.update(version="2.1.0-beta.1", message="<b>Beta checked</b>")
elif op == "install":
    assert data["enabled"] and sys.argv[3] == data["version"]
    data.update(installed=data["version"], canRollback=True)
elif op == "import":
    (Path.home() / "import.json").write_text(sys.stdin.readline())
    data.update(ok=False, message="Existing settings kept.")
elif op == "rollback":
    assert data["canRollback"]
    data.update(installed="", canRollback=False)
else:
    assert op == "status"
state.write_text(json.dumps(data))
print(json.dumps(data))
sys.exit(0 if data["ok"] else 1)
'''


def main():
    with tempfile.TemporaryDirectory(prefix="yakker beta ") as tmp:
        base = Path(tmp)
        plugin, imports = base / "plugin", base / "imports/qs"
        plugin.mkdir()
        imports.mkdir(parents=True)
        shutil.copytree(SHELL / "Ui", imports / "Ui")
        shutil.copyfile(ROOT / "tools/qml-smoke/KeyboardPanel.qml", imports / "Ui/KeyboardPanel.qml")
        for name in ("Commons", "services"):
            (imports / name).symlink_to(SHELL / name)
        for path in [*ROOT.glob("*.qml"), ROOT / "qmldir", ROOT / "RecordingNotices.js"]:
            shutil.copyfile(path, plugin / path.name)
        (plugin / "assets").symlink_to(ROOT / "assets")
        (plugin / "yakker").write_text(MOCK)
        (plugin / "yakker").chmod(0o700)
        path = plugin / "Panel.qml"
        path.write_text(path.read_text().replace("  id: root", """  id: root
  property alias updates: updatesCard
  property alias catcher: keyCatcher
  property alias scroll: scroller""", 1))
        shutil.copyfile(ROOT / "tools/test-beta-ui.qml", base / "shell.qml")
        env = {k: v for k, v in os.environ.items() if k not in (
            "DBUS_SESSION_BUS_ADDRESS", "DBUS_SYSTEM_BUS_ADDRESS", "DISPLAY", "WAYLAND_DISPLAY",
            "HYPRLAND_INSTANCE_SIGNATURE", "QT_QPA_PLATFORMTHEME")}
        env.update(HOME=tmp, XDG_RUNTIME_DIR=tmp, XDG_DATA_HOME=str(base / "data"),
                   XDG_STATE_HOME=str(base / "state"), XDG_CONFIG_HOME=str(base / "config"),
                   XDG_CACHE_HOME=str(base / "cache"), QML_IMPORT_PATH=str(imports.parent),
                   QT_QPA_PLATFORM="offscreen", QT_QUICK_BACKEND="software")
        try:
            result = subprocess.run(["quickshell", "--no-color", "-p", base / "shell.qml"],
                                    env=env, text=True, stdout=subprocess.PIPE,
                                    stderr=subprocess.STDOUT, timeout=20)
        except subprocess.TimeoutExpired as e:
            raise SystemExit((e.stdout or b"").decode()) from e
        if result.returncode or "BETA_UI_PASS" not in result.stdout or any(
                s in result.stdout for s in ("TypeError", "ReferenceError", "Unable to assign", "FAIL!")):
            raise SystemExit(result.stdout)
        actions = (base / "actions").read_text().splitlines()
        assert actions == ["status", "enable", "preview", "check", "stable", "preview", "check", "install 2.1.0-beta.1", "import", "disable", "rollback", "status"], actions
        assert json.loads((base / "import.json").read_text()) == dict(
            station="wfan", volume=41, muted=True, buffer=15, favorites=["wfan"],
            notifications=True, starts=False)
        print("Beta UI passed:", ", ".join(actions))


if __name__ == "__main__":
    main()
