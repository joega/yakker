# Phase 9C · Expanded CPU and native verification

The [Phase 9B](phase-9b.md) expanded playback check showed 4.27% CPU for
2.0 and 4.93% for 9B. Its three-second samples covered roughly three
scheduled redraws each. On this host the process counters advance in
10 ms ticks, so one tick changes a three-second result by 0.33 percentage
points. We repeated the test with 30 seconds per playback mode.

## Linux result

The original 0.66 percentage point increase did not repeat at that size.
Keep the controls and existing refresh rate. The GPU comparison found no
consistent penalty from the new row. The software-rendered difference was
smaller than the spread of the two 9B runs (4.73% and 5.00%).

| Sway client rendering | Build | Compact CPU | Expanded CPU | Expanded RSS |
| --- | --- | ---: | ---: | ---: |
| llvmpipe | 2.0 | 2.69% | 4.76% | 145.7 MiB |
| llvmpipe | 9B | 2.76% | 4.87% | 147.5 MiB |
| AMD GPU | 2.0 | 2.51% | 2.92% | 106.8 MiB |
| AMD GPU | 9B | 2.31% | 2.91% | 103.7 MiB |
| AMD GPU | 9B without live row | 2.39% | 2.94% | 103.5 MiB |

Each row averages two completed runs, with CPU as a percentage of one
logical core and RSS averaged from the per-run medians. See the
[individual samples and binary hashes](phase-9c-linux.csv). The 9B build
had the same application code as 9C. The diagnostic Go build overlay
omitted only the call to `p.liveControls(g, y+1)` in the waveform caption.
Rebuilding without that overlay reproduced the 9B executable byte for byte.

The software order was 2.0, 9B, 9B, 2.0. On the GPU the two diagnostic
launches went between the 9B launches. The last 2.0 process received
SIGTERM during playback, so its replacement ran in a fresh Sway session.
Both 2.0 GPU samples therefore include a cold compositor. These small
samples cannot establish a speedup or identify a unique cause for the
earlier short-run difference.

## What the controls cost

[BenchmarkLiveLayout](../../tools/desktop/live_performance_test.go) runs
Gio layout and event routing with warm caches, an advancing playhead and
a synthetic waveform. The expanded view plays 18 seconds behind live.
Two 180 ms benchmark trials per build with GOMAXPROCS=1 gave these ranges.

| Work per frame | 2.0 desktop sources | 9B desktop sources |
| --- | ---: | ---: |
| Compact layout | 61.9–62.0 µs | 74.6–78.0 µs |
| Expanded layout | 243–255 µs | 260–265 µs |
| Expanded waveform caption alone | 6.1–6.3 µs | 22–25 µs |

About 17 µs more work per one-second refresh costs roughly 0.0017
percentage points of one core. The benchmark excludes GPU submission,
driver work, decoding and IPC. It measures only the layout portion of the
new row. Both desktop revisions used the same staged dependencies.

## Native results

The [first run](https://github.com/joega/yakker/actions/runs/50522010329)
caught a Windows-specific test fixture error. The Preview migration test
wrote the old JSON with a Unix mode. That left the file with inherited
permissions on Windows and the private metadata reader refused it. The
test now writes the same old JSON with Yakker's existing private file
writer. The production reader and writer are unchanged.

The [corrected run](https://github.com/joega/yakker/actions/runs/50522975058)
at `d2fce2c` passed the four platform builds, the native tests and the
distribution and checksum checks. [Linux checks](https://github.com/joega/yakker/actions/runs/50522753784)
and [native UI checks](https://github.com/joega/yakker/actions/runs/50522753803)
passed on that commit too. All four desktop logs contain passes for the
Preview transition and eight live control tests. Linux had 109 desktop
passes. Each Mac had 88. Windows had 89 plus three packaged shell tests.

The following measurements come from the corrected run, one launch per
hosted runner with about 29 seconds per playback view. CPU is percent of
one logical core. Memory is median combined RSS on Mac or working set on
Windows. Shared pages may count twice. The expansion includes a rewind to
the middle of the buffer, which also changes the audio decoding workload.

| Runner | Compact CPU / MiB | Expanded CPU / MiB | Expanded playback process CPU | Expanded GUI CPU |
| --- | ---: | ---: | ---: | ---: |
| Windows x64 | 1.88% / 69.8 | 3.59% / 93.1 | 2.04% | 1.55% |
| Intel Mac | 3.67% / 76.4 | 5.00% / 83.0 | 3.37% | 1.63% |
| Apple Silicon | 2.47% / 116.3 | 2.31% / 122.5 | 1.61% | 0.70% |

Both Mac jobs restored the GUI after forced termination during playback
(0.40 s Intel, 0.51 s Apple Silicon) and recovered the interrupted stream
in about one second. Windows passed tray-only playback, reopening the
player and scheduled recording. The optional 35-minute soak was disabled.
These are hosted smoke and recovery tests with silent audio. They do
not measure physical audio routing, power consumption or a paired native
regression against 2.0. For example, Apple Silicon measured 3.65% expanded
CPU in the first run with the same application code.

## Repeating the native checks

The [Standalone desktop workflow](../../.github/workflows/desktop-native.yml)
accepts an optional `measure_visible` input. Enable it for longer Windows
and macOS measurements. The packaged player uses a paced local MP3 and
timed silent output. Each `VISIBLE` line reports the playback process,
GUI child and combined CPU and memory during idle, compact and expanded
playback. The default short smoke test remains available.

```sh
gh workflow run desktop-native.yml --ref codex/phase-9c -f measure_visible=true
```

The native jobs [require eight explicit test passes](../../tools/ci/check-live-controls.sh)
covering replay, bookmark expiry and limits, row cleanup, shortcuts,
minimum-size layout, export of heard audio and export failures. A skipped
or omitted test fails the check.

## Repeating the Linux comparison

Use the extracted 2.0 and 9B executables with the [Linux comparison
script](../../tools/desktop/compare.py). Each launch gets fresh settings,
the same loopback MP3 and timed silent audio. The harness checks that audio
advances in both views after the midpoint seek. Use an isolated compositor
and run one player at a time.

```sh
a="$PWD/build/9a/linux/squashfs-root/usr/bin/yakker-gio"
b="$PWD/build/9c/player9b"
export YAKKER_BENCH_LONG=1
for order in ab ba; do
    if [ "$order" = ab ]; then set -- "$a" "$b"; else set -- "$b" "$a"; fi
    tools/desktop/compositor.sh sway python3 -B tools/desktop/compare.py tools/ci/tone.mp3 "$@"
done
# For an accelerated run, substitute the available DRM render node.
YAKKER_SWAY_RENDER_NODE=/dev/dri/renderD128 tools/desktop/compositor.sh sway \
    python3 -B tools/desktop/compare.py tools/ci/tone.mp3 "$a" "$b" "$b" "$a"
```

The default headless Sway session used Pixman and the client EGL probe
reported llvmpipe. The accelerated Sway session used GLES2 with AMD Radeon
Graphics (radeonsi). CPU counts the player's threads, including in-process
driver work. It excludes the separate compositor process.

We also tried virtual KWin with the AMD GPU. One pair completed. A later
9B run timed out at shutdown and a retry timed out before starting playback.
Wayland tracing on fresh instances showed both 2.0 and 9B committing the
initial frame and then failing to advance to the playback phase. The
benchmark schedules transitions on redraws. This remains an unresolved
virtual KWin limitation. We excluded KWin from the paired averages.
