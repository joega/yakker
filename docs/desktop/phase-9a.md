# Phase 9A · Yakker 2.0 baseline

December 19, 2026. Use the [published 2.0.0 packages](https://github.com/joega/yakker/releases/tag/v2.0.0)
from commit `5fb80ba` as the reference for 2.1. All four downloads matched
the release checksums. The extracted Linux executable was 18,688,856 bytes
with SHA-256 `42b5c33e6cd0218cd969db6194b7a81ac421dc1ad366a61424162b60e39a5934`.

[All 37 stations passed](phase-9a-stations.md) including rewind and decoded
clips. KDKA-FM needed a second attempt on the delayed return-to-live check.

## Memory and CPU

CPU percentages use one logical core. Linux and Mac use resident memory.
Windows uses working set. The platforms use different machines and sampling
intervals. Compare future builds on the same platform under the same workload.

| Platform | Download bytes | Visible playback MiB / CPU | Background playback MiB / CPU |
| --- | ---: | ---: | ---: |
| Linux x86-64 | 8,497,656 | 141.29 / 4.67% | 26.18 / 2.06% |
| Windows x64 | 6,996,898 | 89.87 / 2.73% | 23.49 / 3.12% |
| Mac Intel | 7,100,068 | 74.04 / 5.22% | 31.76 / 2.45% |
| Mac Apple Silicon | 6,487,837 | 115.53 / 4.07% | 44.05 / 2.02% |

Windows and Mac values come from the [native 2.0 release run](https://github.com/joega/yakker/actions/runs/50516071451).
They are short hosted samples. Windows private memory was 138.86 MiB visible
and 51.53 MiB with the GUI closed. The Mac runs sampled approximately five
seconds per state. Both recovered the GUI after a forced exit.

### Linux detail

Ryzen 9 5900HX, isolated Sway, local 128 kb/s MP3 and timed silent output.
Each visible row is the median of three runs with fresh settings. RSS counts
shared pages in full. PSS divides them among processes sharing each page.

| State | Sample per run | RSS MiB | PSS MiB | CPU |
| --- | ---: | ---: | ---: | ---: |
| Idle | 20 s | 116.58 | 61.72 | 0.59% |
| Compact playback | 30 s | 123.18 | 67.38 | 2.63% |
| Full playback | 30 s | 141.29 | 83.48 | 4.67% |
| Background playback | 120 s | 26.18 | 16.21 | 2.06% |

The visible benchmark uses the single-process player. The separate background
sample measured just the owner with its GUI closed, once per second during
the reconnect test. RSS ranged from 25.80 to 26.39 MiB. All three benchmark runs emitted complete frame counts. The outer runner
received SIGTERM after the last result. A separate short comparison exited
cleanly with both release and staged binaries. These are short-buffer
measurements. Other QA workloads ran concurrently. PSS and startup time in
particular can vary with shared libraries and warm caches.

## Reliability

- The [disk test](../../tools/go-player/engine/disk_soak_test.go) processed
  21,693.84 seconds of stereo audio in 133 seconds. Across 12 wraps of the
  30-minute history, the disk file stayed at 28,917,760 bytes. Waveforms,
  clip snapshots and playback matched the memory reference with no fallback.
- Linux recovered from eight forced stream interruptions in 361.4 seconds,
  rendered 353.2 of 353.4 received seconds, rewound 10.05 seconds and
  returned to live. The split player closed and restored its GUI. Peak
  combined RSS was 165.5 MiB including shared pages in both processes.
- Windows 2.0 under Wine passed six minutes of concurrent playback and
  recording, three playback interruptions, repeated tray restores and
  forced GUI termination. Recording used its own uninterrupted connection.
  Input was 366.759 seconds including setup and teardown, saved audio
  was 366.610 seconds and the full decode yielded 17,597,270 stereo frames.
  The 149 ms difference matches the [short 8E result](phase-8e.md).
  To repeat, run the Windows endurance kit with the published executable,
  matching test driver, CI tone and `YAKKER_WINDOWS_SOAK=6m`.
- The development branch passed 100 Linux desktop tests and 38 engine tests
  under the race detector. The opt-in disk wrap test ran separately. The live
  sweep used the published desktop executable.

These runs do not measure overnight wall-clock stability, physical speaker
routing, laptop suspend or real network handoffs. Wine tests cover the Windows
executable in a compatibility environment. Native Windows and Mac observations
above are from release CI.

## Repeat on Linux

Verify the AppImage against the release checksum before extraction. Set
`APPIMAGE` to its absolute path and run from the repository root.

```sh
mkdir -p build/9a/linux
(cd build/9a/linux && "$APPIMAGE" --appimage-extract)
app="$PWD/build/9a/linux/squashfs-root/usr/bin/yakker-gio"
YAKKER_BENCH_LONG=1 tools/desktop/compositor.sh sway python3 -Bu \
  tools/desktop/compare.py tools/ci/tone.mp3 "$app" "$app" "$app"
tools/desktop/compositor.sh sway python3 -Bu tools/desktop/endurance.py \
  "$app" tools/ci/tone.mp3 --seconds 360 --drop 40 --history disk --split
```

The endurance log's CPU field is cumulative, including startup and GUI time.
For background-only CPU, take the difference in owner process CPU time
between two samples while the GUI is absent and divide by elapsed wall time.

## Preparing the 2.1 update

The [release sequence](../../packaging/README.md#preparing-for-21) preserves
the old widget's 2.0.x feed. Publish the new Preview file before shipping
clients that read it. Offer a 2.0.x maintenance release to existing standalone
Preview readers and a compatible widget update to managed users. Standalone
Stable users can move directly from 2.0.0 to 2.1.0.

Release tooling tests used synthetic 2.1 packages. The separate widget
branch `codex/phase-9a-widget` tested a real 1.11.4 installation with 2.0,
then simulated 2.1 beta, RC, stable and patch installations. Rollback restored
the original widget and preserved listening preferences. No 2.1 build has
been published.
