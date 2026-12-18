"""Linux acceptance run in an empty mount namespace, with only libc and TLS roots."""
import argparse
import concurrent.futures
import ctypes
import ctypes.util
import json
from pathlib import Path
import re
import struct
import subprocess
import tempfile
import time

repo = Path(__file__).resolve().parents[2]
binary = repo / "build/go-player/yakker-go"
stations = json.loads((repo / "stations.json").read_text())

def validate_clip(path, expected_frames=96000, require_end=True):
    # Reassemble Ogg lacing and independently decode each Opus packet.
    data = path.read_bytes()
    packets = []
    partial = bytearray()
    pos = 0
    last_flags = 0
    granule = 0
    while pos < len(data):
        assert data[pos:pos+4] == b"OggS"
        last_flags = data[pos+5]
        granule, = struct.unpack_from("<Q", data, pos+6)
        n = data[pos+26]
        sizes = data[pos+27:pos+27+n]
        pos += 27+n
        for size in sizes:
            partial.extend(data[pos:pos+size])
            pos += size
            if size < 255:
                packets.append(bytes(partial))
                partial.clear()
    assert pos == len(data) and not partial and (not require_end or last_flags & 4)
    assert packets[0].startswith(b"OpusHead") and packets[1].startswith(b"OpusTags")
    skip, = struct.unpack_from("<H", packets[0], 10)
    assert granule-skip == expected_frames, (granule, skip)
    lib = ctypes.CDLL(ctypes.util.find_library("opus"))
    lib.opus_decoder_create.argtypes = [ctypes.c_int, ctypes.c_int, ctypes.POINTER(ctypes.c_int)]
    lib.opus_decoder_create.restype = ctypes.c_void_p
    lib.opus_decode.argtypes = [ctypes.c_void_p, ctypes.c_char_p, ctypes.c_int, ctypes.POINTER(ctypes.c_int16), ctypes.c_int, ctypes.c_int]
    lib.opus_decoder_destroy.argtypes = [ctypes.c_void_p]
    error = ctypes.c_int()
    decoder = lib.opus_decoder_create(48000, 2, ctypes.byref(error))
    assert decoder and error.value == 0
    pcm = (ctypes.c_int16 * (5760*2))()
    peak = frames = 0
    try:
        for packet in packets[2:]:
            n = lib.opus_decode(decoder, packet, len(packet), pcm, 5760, 0)
            assert n > 0, n
            frames += n
            peak = max(peak, max(abs(v) for v in pcm[:2*n]))
    finally:
        lib.opus_decoder_destroy(decoder)
    assert frames >= granule
    return peak

def check(station, rewind, root):
    dest = root / station
    dest.mkdir()
    command = ["bwrap", "--die-with-parent", "--unshare-pid", "--dev", "/dev", "--proc", "/proc",
               "--tmpfs", "/tmp", "--clearenv", "--setenv", "PATH", "/empty", "--setenv", "HOME", "/tmp",
               "--ro-bind", binary, "/yakker", "--bind", dest, "/output"]
    for lib in ("libc.so.6", "libm.so.6", "libpthread.so.0", "libdl.so.2"):
        path = Path("/usr/lib") / lib
        if path.exists():
            command += ["--ro-bind", path.resolve(), "/usr/lib/"+lib]
    command += ["--symlink","usr/lib","/lib", "--ro-bind",Path("/usr/lib/ld-linux-x86-64.so.2").resolve(),"/lib64/ld-linux-x86-64.so.2"]
    for path in ("/etc/resolv.conf","/etc/hosts","/etc/ssl/certs/ca-certificates.crt"):
        command += ["--ro-bind",Path(path).resolve(),path]
    command += ["/yakker", "-null", "-verify", str(rewind)+"s", "-clip-file", "/output/clip.opus", station]
    start=time.monotonic()
    with (dest/"run.log").open("w") as log:
        with subprocess.Popen(command,stdout=log,stderr=subprocess.STDOUT) as p:
            try:
                p.wait(timeout=rewind+65)
            except subprocess.TimeoutExpired:
                p.kill()
                p.wait()
                print("player exceeded verification deadline", file=log)
    elapsed=time.monotonic()-start
    result=dict(station=station,ok=p.returncode==0,elapsed_s=round(elapsed,2),exit_code=p.returncode)
    if result["ok"]:
        try:
            result["clip_peak"]=validate_clip(dest/"clip.opus")
            assert result["clip_peak"] > 0, "silent clip"
            result["reconnects"] = (dest/"run.log").read_text().count("Reconnecting in")
            metrics = re.search(r"cpu_s=([0-9.]+) peak_rss_kib=(\d+)", (dest/"run.log").read_text())
            if metrics: result.update(cpu_s=float(metrics[1]),peak_rss_kib=int(metrics[2]))
        except Exception as e: result.update(ok=False,error=repr(e))
    else: result["error"]=(dest/"run.log").read_text()[-350:]
    print(json.dumps(result),flush=True)
    return result

if __name__=="__main__":
    parser=argparse.ArgumentParser()
    parser.add_argument("--all", action="store_true")
    parser.add_argument("--rewind",type=int,default=30)
    args=parser.parse_args()
    root=Path(tempfile.mkdtemp(prefix="audit-",dir=binary.parent))
    ids=[s["id"] for s in stations] if args.all else ["wbz-fm","espn-new-york","bbc-radio-5-live","wbur"]
    print(root,flush=True)
    with concurrent.futures.ThreadPoolExecutor(max_workers=6) as pool:
        results=list(pool.map(lambda s: check(s,args.rewind,root),ids))
    (root/"results.json").write_text(json.dumps(results,indent=2)+"\n")
    raise SystemExit(any(not r["ok"] for r in results))
