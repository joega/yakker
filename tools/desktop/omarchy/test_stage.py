"""Portable staging checks. For a real Quickshell session run smoke.sh."""
import json
from pathlib import Path
import tempfile
import unittest

from stage import DESKTOP, ORIGINAL, stage


REPO = Path(__file__).resolve().parents[3]


class StageTest(unittest.TestCase):
    def test_desktop_module(self):
        for plugin_id in (DESKTOP, ORIGINAL):
            with self.subTest(plugin_id=plugin_id), tempfile.TemporaryDirectory() as tmp:
                dest = Path(tmp) / plugin_id
                stage(REPO, dest, plugin_id, "2.0.0-beta.2")
                manifest = json.loads((dest / "manifest.json").read_text())
                self.assertEqual(manifest["id"], plugin_id)
                self.assertEqual(manifest["version"], "2.0.0-beta.2")
                for filename in ("BarWidget.qml", "Panel.qml"):
                    self.assertIn(f'moduleName: "{plugin_id}"', (dest / filename).read_text())
                for entry in (dest / "qmldir").read_text().splitlines():
                    self.assertTrue((dest / entry.split()[-1]).is_file())
                for station in json.loads((dest / "stations.json").read_text()):
                    if station.get("artwork"):
                        self.assertTrue((dest / station["artwork"]).is_file())
                sources = "\n".join(src.read_text() for src in dest.glob("*.qml"))
                for stale in ("UpdateService", "BackupCard", "DiagnosticsCard", "notify-send",
                              "RecordingNotices", "updateEntryInline", "configureSettings",
                              "mpv", "FFmpeg", "stays in memory"):
                    self.assertNotIn(stale, sources, f"desktop plugin references {stale}")
                self.assertIn('"-quickshell"', sources)
                self.assertEqual(sources.count("Process {"), 1)

    def test_no_in_place_upgrade(self):
        with tempfile.TemporaryDirectory() as tmp:
            dest = Path(tmp)
            existing = dest / "BarWidget.qml"
            existing.write_text("local edit")
            with self.assertRaises(ValueError):
                stage(REPO, dest, DESKTOP, "2.0.0")
            self.assertEqual(existing.read_text(), "local edit")


if __name__ == "__main__":
    unittest.main()
