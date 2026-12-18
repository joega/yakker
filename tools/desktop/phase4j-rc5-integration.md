# Phase 4J • RC5 desktop verification

The packaged RC5 player recovered from a damaged page, returned to live
playback and supported a new five-second rewind in RAM. All three private
desktop sessions also passed ordinary recovery and full file-backed rewind.
See [RC5 measurements and hashes](phase4j-rc5-integration.json) and the
[separate RC4 results and test procedure](phase4j-integration.md).

## Damaged history

The [fault test](rewind-damage.py) started a private test player on a
loopback MP3. It allocated a unique temporary Btrfs cache for that child.
After 25.82 seconds of input, it flipped a single bit in the first page
of the child's unlinked rewind file and requested the oldest audio.
At the next frame report playback was 0.11 seconds behind live. This
measures position relative to live, not recovery latency. The file stayed
at 409,600 bytes, the player rendered 15.92 more seconds and a new seek
put it 5.10 seconds behind live. The temporary cache was removed on exit.

To repeat, set `exe` to the extracted RC5 AppRun and use a disk cache
inside the build directory. The test only changes a byte in its own
child's disposable file.

```sh
cache=$(mktemp -d "$PWD/build/desktop/cache.XXXXXXXX")
tools/desktop/compositor.sh hyprland env XDG_CACHE_HOME="$cache" \
    python3 tools/desktop/rewind-damage.py "$exe" build/go-player/tone.mp3
```

## Desktop checks

| Desktop | Forced EOF recoveries | Expanded RSS after recovery | Compact RSS with full rewind | Oldest playback behind live |
|---|---:|---:|---:|---:|
| Hyprland with Omarchy Tokyo Night | 3/3 | 161.67 MiB | 116.99 MiB | 1,799.90 s |
| GNOME Shell | 3/3 | 158.37 MiB | 116.58 MiB | 1,799.87 s |
| KDE Plasma | 3/3 | 151.47 MiB | 116.09 MiB | 1,799.92 s |

All 120-sample recovery runs passed pause, five-second rewind, resume
and continued playback. Plasma minimized and restored successfully.
Compact runs used tmpfs and verified one unlinked 28,917,760-byte file,
playback at the oldest available position and return to live. Expanded
Hyprland with a Btrfs cache reached 1,799.95 seconds behind live with
138.45 MiB median RSS and 2.77% CPU on one logical core. The accelerated
runs used timed silent output and overlapped on one AMD host. Small
differences from RC4 are inconclusive. Physical output was tested on RC4.

The RC4 to RC5 launcher upgrade, rollback, reinstall and removal preserved
preferences. The transient RC5 service passed digest, snapshot and socket
cleanup checks. Isolated Sway passed hidden MPRIS controls, Quickshell
playback and recording status, background growth and Opus finalization
after closing Gio, lease renewal and expiry. The tested companion files
matched the package byte for byte. AppImage tests used extraction.
