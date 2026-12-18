"""Run the opt-in RC4 engine station test and decode every clip with system libopus."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time

from audit import repo, stations, validate_clip


def build(root):
    native = repo / "build/go-player/native"
    if not (native / "include/yakker_mp3.h").exists():
        raise SystemExit("Stage the native dependencies with tools/go-player/build.sh first")
    binary = root / "check-station"
    env = dict(os.environ, CGO_ENABLED="1", CGO_CPPFLAGS=f"-I{native}/include -I{native}/include/opus",
               CGO_LDFLAGS=f"-L{native}/lib")
    subprocess.run(["go", "test", "-c", "-tags", "netgo osusergo", "-o", binary, "./engine"],
                   cwd=Path(__file__).parent, env=env, check=True)
    return binary


def check(binary, station, cross_page=False):
    start = time.monotonic()
    result = {"station": station["id"], "ok": False, "clip_start_s": 5 if cross_page else 2}
    with tempfile.TemporaryDirectory(dir=binary.parent) as work:
        # Keep the anonymous ring on the build filesystem rather than /tmp (often tmpfs).
        env = dict(os.environ, TMPDIR=work, YAKKER_AUDIT_DIR=work, YAKKER_AUDIT_URL=station["streamUrl"],
                   YAKKER_AUDIT_CLIP="cross-page" if cross_page else "first-page")
        runner = [binary]
        if binary.suffix == ".exe":
            # Both the audit export and the disk ring stay in this disposable folder.
            folder = subprocess.check_output(["winepath", "-w", work], text=True, timeout=60).strip()
            env.update(TEMP=folder, TMP=folder, YAKKER_AUDIT_DIR=folder)
            runner = ["wine", binary]
        run = subprocess.run([*runner, "-test.run=^TestDiskStation$", "-test.v", "-test.timeout=70s"],
                             env=env, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        result["reconnects"] = run.stdout.count("reconnect in ")
        if run.returncode or "--- PASS: TestDiskStation" not in run.stdout:
            result["error"] = "engine check failed"
            # Diagnostics can contain redirected URLs. Keep them out of the shared summary.
            (binary.parent / (station["id"] + ".log")).write_text(run.stdout)
        else:
            try:
                result["clip_peak"] = validate_clip(Path(work) / "clip.opus")
                if not result["clip_peak"]:
                    raise ValueError("silent clip")
                result["ok"] = True
            except Exception as exc:
                result["error"] = repr(exc)
    result["seconds"] = round(time.monotonic() - start, 2)
    print(json.dumps(result), flush=True)
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, default=repo / "build/go-player")
    parser.add_argument("--wine", action="store_true", help="run the Windows engine built by windows.sh test")
    parser.add_argument("--cross-page", action="store_true", help="check seconds 5–7 instead of 2–4")
    parser.add_argument("ids", nargs="*", help="station IDs to check (default all)")
    args = parser.parse_args()
    if not __debug__:
        parser.error("clip validation requires Python assertions")
    selected = [s for s in stations if not args.ids or s["id"] in args.ids]
    if not selected or (args.ids and len(selected) != len(args.ids)):
        parser.error("empty catalog, unknown or repeated station ID")
    args.output.mkdir(parents=True, exist_ok=True)
    root = Path(tempfile.mkdtemp(dir=args.output.resolve(), prefix="disk-audit-"))
    print(root, flush=True)
    if args.wine:
        target = repo / "build/windows/engine.test.exe"
        if not target.is_file() or not os.environ.get("WINEPREFIX"):
            parser.error("run tools/desktop/windows.sh test and set an isolated WINEPREFIX")
        binary = root / target.name
        binary.symlink_to(target)
    else:
        binary = build(root)
    with ThreadPoolExecutor(max_workers=4) as pool:
        results = list(pool.map(lambda s: check(binary, s, args.cross_page), selected))
    (root / "results.json").write_text(json.dumps(results, indent=2) + "\n")
    raise SystemExit(any(not r["ok"] for r in results))
