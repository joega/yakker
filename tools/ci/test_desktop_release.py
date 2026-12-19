import plistlib
import struct
import tempfile
import unittest
import zipfile
from pathlib import Path

from desktop_release import LEGACY, PREVIEW, STABLE, TARGETS, assemble, promote, rank, sha, verify


def pin(version):
    return dict(schemaVersion=1, version=version, linuxAMD64=dict(size=1, sha256="a"*64))


class ChannelTests(unittest.TestCase):
    def test_version_order(self):
        versions = ["2.0.0-beta.4", "2.0.0-beta.10", "2.0.0-rc.1", "2.0.0-rc.2", "2.0.0",
                    "2.0.9999999", "2.1.0-beta.1", "2.1.0-beta.10", "2.1.0-beta.9999999",
                    "2.1.0-rc.1", "2.1.0-rc.9999999", "2.1.0", "2.1.1", "2.1.9999999"]
        for old, new in zip(versions, versions[1:]):
            self.assertLess(rank(old), rank(new))
        for v in ["2.0.0-rc.0", "2.0.0-beta.01", "1.11.4", "2.0.0+extra", "2.0.1-rc.1",
                  "2.0.00", "2.0.0-beta.1", "2.1.0-beta.0", "2.1.0-rc.01", "2.1.1-rc.1",
                  "2.1.10000000", "2.1.0-beta.10000000", "2.01.0", "2.2.0", "3.0.0"]:
            with self.subTest(v=v), self.assertRaises(ValueError):
                rank(v)

    def test_channels(self):
        current = {name: pin("2.0.0") for name in [LEGACY, PREVIEW, STABLE]}
        # Include a 2.0 patch on each side of the 2.1 stable release.
        for version, expected in [
            ("2.0.1", [PREVIEW, STABLE, LEGACY]),
            ("2.1.0-beta.1", [PREVIEW]),
            ("2.1.0-beta.10", [PREVIEW]),
            ("2.0.2", [STABLE, LEGACY]),
            ("2.1.0-rc.1", [PREVIEW]),
            ("2.1.0", [PREVIEW, STABLE]),
            ("2.0.3", [LEGACY]),
            ("2.1.1", [PREVIEW, STABLE]),
        ]:
            updates = promote(current, pin(version))
            self.assertEqual(updates, {name: pin(version) for name in expected})
            current.update(updates)
            self.assertEqual(promote(current, pin(version)), updates)
            with self.assertRaises(ValueError):
                promote(current, dict(pin(version), linuxAMD64=dict(size=1, sha256="b"*64)))
        for v in ["2.0.0", "2.0.0-rc.3", "2.0.0-beta.11", "2.0.2", "2.1.0", "2.1.0-beta.11"]:
            with self.subTest(v=v), self.assertRaises(ValueError):
                promote(current, pin(v))

    def test_invalid_existing_channel(self):
        current = {name: pin("2.0.0") for name in [LEGACY, PREVIEW, STABLE]}
        for name, bad in [(STABLE, pin("2.1.0-rc.1")), (LEGACY, pin("2.1.0")),
                          (PREVIEW, dict(pin("2.0.0"), schemaVersion=2))]:
            with self.subTest(name=name), self.assertRaises(ValueError):
                promote({**current, name: bad}, pin("2.0.1"))


class ReleaseTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.out = self.root / "release"

    def build_packages(self, version):
        self.version = version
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
                            CFBundleShortVersionString=self.version.split("-")[0], CFBundleIdentifier="io.github.joega.Yakker")))
                        z.writestr("Yakker.app/Contents/MacOS/Yakker", struct.pack("<II", 0xfeedfacf, cpu)
                                   + self.version.encode())
            (folder / (path.name + ".sha256")).write_text(sha(path.read_bytes()) + "  " + path.name)

    def test_prerelease(self):
        self.check_release("2.1.0-rc.1", True)

    def test_stable(self):
        self.check_release("2.1.1", False)

    def check_release(self, version, prerelease):
        self.build_packages(version)
        assemble(self.root, self.out, self.version)
        tag = "v" + self.version
        meta = dict(tagName=tag, url="https://github.com/joega/yakker/releases/tag/" + tag,
                    isDraft=False, isPrerelease=prerelease,
                    assets=[dict(name=p.name, size=p.stat().st_size, digest="sha256:" + sha(p.read_bytes()))
                            for p in self.out.iterdir()])
        self.assertEqual(verify(self.out, meta, self.version)["linuxAMD64"]["sha256"], sha(self.image.read_bytes()))
        for change in [dict(isDraft=True), dict(isPrerelease=not prerelease), dict(tagName="v2.0.0"),
                       dict(assets=meta["assets"][:-1]), dict(url="https://example.com")]:
            with self.assertRaises(ValueError):
                verify(self.out, dict(meta, **change), self.version)
        meta["assets"][0]["digest"] = "sha256:" + "0"*64
        with self.assertRaises(ValueError):
            verify(self.out, meta, self.version)

    def test_tampering(self):
        self.build_packages("2.1.0-beta.1")
        self.image.write_bytes(self.image.read_bytes() + b"changed")
        with self.assertRaises(ValueError):
            assemble(self.root, self.out, self.version)
        self.assertFalse(self.out.exists())


if __name__ == "__main__":
    unittest.main()
