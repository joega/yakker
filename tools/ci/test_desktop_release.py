import plistlib
import struct
import tempfile
import unittest
import zipfile
from pathlib import Path

from desktop_release import TARGETS, assemble, promote, rank, sha, verify


class ReleaseTests(unittest.TestCase):
    def test_channels(self):
        def pin(version):
            return dict(schemaVersion=1, version=version, linuxAMD64=dict(size=1, sha256="a"*64))
        current = {"desktop-lock.json": pin("2.0.0-beta.4"), "beta-lock.json": pin("2.0.0-beta.4"),
                   "desktop-stable.json": dict(schemaVersion=1, version="")}
        for v in ["2.0.0-beta.10", "2.0.0-rc.1", "2.0.0-rc.2", "2.0.0", "2.0.1"]:
            current.update(promote(current, pin(v)))
            self.assertEqual(current["desktop-lock.json"], pin(v))
            self.assertEqual(current["beta-lock.json"], pin("2.0.0-beta.10"))
            self.assertEqual(current["desktop-stable.json"]["version"], "" if "-" in v else v)
        for v in ["2.0.0", "2.0.0-rc.3", "2.0.0-beta.11"]:
            with self.assertRaises(ValueError):
                promote(current, pin(v))
        with self.assertRaises(ValueError):
            promote(current, dict(pin("2.0.1"), linuxAMD64={}))
        for v in ["2.0.0-rc.0", "2.0.0-beta.01", "1.11.4", "2.0.0+extra", "2.0.1-rc.1", "2.0.00"]:
            with self.assertRaises(ValueError):
                rank(v)

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.out = self.root / "release"
        self.version = "2.0.0-rc.1"
        for target, suffix in TARGETS.items():
            folder = self.root / ("Yakker-" + target)
            folder.mkdir()
            path = folder / ("Yakker-" + self.version + "-" + suffix)
            if target.startswith("linux"):
                path.write_bytes(b"\x7fELF\x02\x01\0\0AI\x02" + bytes(7) + b">\0")
                self.image = path
            else:
                with zipfile.ZipFile(path, "w") as z:
                    if target.startswith("windows"):
                        raw = b"MZ" + bytes(58) + struct.pack("<I", 64) + b"PE\0\0\x64\x86" + self.version.encode()
                        z.writestr("Yakker.exe", raw)
                        z.writestr("Yakker.exe.sha256", sha(raw) + "  Yakker.exe")
                    else:
                        cpu = 0x100000c if target.endswith("silicon") else 0x1000007
                        z.writestr("Yakker.app/Contents/Info.plist", plistlib.dumps(dict(
                            CFBundleShortVersionString="2.0.0", CFBundleIdentifier="io.github.joega.Yakker")))
                        z.writestr("Yakker.app/Contents/MacOS/Yakker", struct.pack("<II", 0xfeedfacf, cpu)
                                   + self.version.encode())
            (folder / (path.name + ".sha256")).write_text(sha(path.read_bytes()) + "  " + path.name)

    def test_public_release(self):
        assemble(self.root, self.out, self.version)
        tag = "v" + self.version
        meta = dict(tagName=tag, url="https://github.com/joega/yakker/releases/tag/" + tag,
                    isDraft=False, isPrerelease=True,
                    assets=[dict(name=p.name, size=p.stat().st_size, digest="sha256:" + sha(p.read_bytes()))
                            for p in self.out.iterdir()])
        self.assertEqual(verify(self.out, meta, self.version)["linuxAMD64"]["sha256"], sha(self.image.read_bytes()))
        for change in [dict(isDraft=True), dict(isPrerelease=False), dict(tagName="v2.0.0"),
                       dict(assets=meta["assets"][:-1]), dict(url="https://example.com")]:
            with self.assertRaises(ValueError):
                verify(self.out, dict(meta, **change), self.version)
        meta["assets"][0]["digest"] = "sha256:" + "0"*64
        with self.assertRaises(ValueError):
            verify(self.out, meta, self.version)

    def test_tampering(self):
        self.image.write_bytes(self.image.read_bytes() + b"changed")
        with self.assertRaises(ValueError):
            assemble(self.root, self.out, self.version)
        self.assertFalse(self.out.exists())


if __name__ == "__main__":
    unittest.main()
