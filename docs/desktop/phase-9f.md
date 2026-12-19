# Phase 9F · 2.1 beta review

**Proceed to an opt-in beta.** All four packages passed their native tests.
Flag the 2.0 downgrade limit for long clips in the release notes. Keep
expanded Windows CPU on the list for investigation before RC. No public
release or channel change was part of this review.

## Playback against 2.0.0

These are paired means from the final round. CPU is a percentage of one logical
core. Memory is resident MiB, using working set on Windows. Compare each row
within its own environment. Windows and macOS include both the playback
owner and GUI, which can count shared pages twice. Linux visible trials
use the single-process benchmark. None of these numbers include compositor
cost or GPU memory.

| Platform | Compact MiB 2.0 → 9F | Compact CPU 2.0 → 9F | Expanded MiB 2.0 → 9F | Expanded CPU 2.0 → 9F |
| --- | ---: | ---: | ---: | ---: |
| Linux AMD | 98.9 → 97.8 | 2.21 → 2.20% | 105.0 → 103.9 | 2.74 → 2.70% |
| Linux software | 162.9 → 167.7 | 2.64 → 2.72% | 180.9 → 186.8 | 4.76 → 4.83% |
| Windows x64 | 69.48 → 70.72 | 2.81 → 2.43% | 92.37 → 93.84 | 4.30 → 5.94% |
| Intel Mac | 72.97 → 71.17 | 4.18 → 3.92% | 79.58 → 78.06 | 4.89 → 4.19% |
| Apple Silicon | 110.87 → 109.19 | 3.74 → 2.85% | 116.63 → 115.47 | 3.81 → 3.61% |

[Linux measurements and reproduction steps](phase-9f-linux.md) include
software rendering and [all Linux trials](phase-9f-linux.csv).
The local 9F AppImage was 8,796,664 bytes, up 3.5% from 8,497,656 for
published 2.0. The extracted 9F executable was 19,222,504 bytes. These
are development builds with different Go toolchains.

### Native runner comparisons

[Individual Windows and Mac samples](phase-9f-native.csv) include the
two complete runs. Each job rebuilt pinned 2.0.0 (`5fb80ba`) on the same
runner as the candidate. Each launched 2.0, candidate, candidate, 2.0
against the same local stream. Each launch allowed four seconds to settle
in each view before sampling about 20 seconds idle and 30 seconds each
compact and expanded. Rendered frames are cumulative. The checks reject
short samples and stalled playback. Run **Standalone desktop** with
`measure_visible=true` to repeat. Use
`python3 tools/ci/compare-visible.py playback.txt` on each native playback log.

In the [first round](https://github.com/joega/yakker/actions/runs/50529922014)
at `38550a7`, expanded CPU moved from 6.08% to 7.29% on Windows, 5.27%
to 5.50% on Intel Mac and 4.63% to 3.96% on Apple Silicon. The Windows
owner accounted for 1.01 points of the 1.21-point difference.

Both Windows candidate trials exceeded both baseline trials in expanded
mode in each round. In the repeat the GUI accounted for about 1.36 of
the 1.64 points. Idle also varied from 0.33% to 2.20% across the two
candidate launches. Profile owner and GUI separately on a physical Windows
machine with longer samples and reverse the launch order before attributing
the change to a particular control. The Mac differences are small enough
or variable enough to avoid claiming sustained savings.

### Window closed

In [paired Linux recovery](phase-9f-linux.md#longer-paired-recovery-check)
both builds averaged 2.14% over about 650 seconds with no GUI process.
Median RSS moved from 26.40 to 27.12 MiB. Both recovered from 17 disconnects.

The final Windows tray check measured 23.34 → 23.45 MiB and 0.78 → 3.12%
CPU. Intel Mac measured 32.09 → 31.97 MiB and 2.94 → 2.33%. Apple Silicon
measured 43.80 → 43.97 MiB and 2.64 → 2.83%. These single snapshots cover
only two seconds on Windows and about five on each Mac. Treat CPU as a
diagnostic only. In the first round Windows measured 0.78 → 1.17%.

## Large libraries

The bookmark tab now formats only the visible rows. Search reuses storage
between frames. With 2,048 bookmarks the warm layout took **91% less time**
and allocated around 2.8 KB per frame instead of 1.2 MB.

| Gio layout | 2.0 µs/frame | 9F µs/frame | 2.0 bytes/frame | 9F bytes/frame |
| --- | ---: | ---: | ---: | ---: |
| 2,048 bookmarks | 1,091 | 97 | 1,207,685 | 2,802 |
| 1,024 clips | 154 | 123 | 28,723 | 3,566 |
| Compact | 70 | 80 | 1,448 | 2,033 |
| Expanded | 263 | 271 | 7,017 | 5,949 |

These are Linux medians of four 350 ms trials per case with one Go
scheduler thread, using the same benchmark harness on 2.0 and `38550a7`.
The [benchmarks](../../tools/desktop/live_performance_test.go) cover
Gio layout and input routing. Playback, IPC, GPU and compositor work are
excluded. The small extra cost of the live controls is visible here.

## Reliability and distribution

[Recovery, station and downgrade results](phase-9f-reliability.md) cover
the four recorder and clip fixes, 37 stations, disk wraparound, Omarchy,
GNOME and KDE. Two stations needed a retry. The final local root and
118-test desktop suites passed with Go's race detector.

An [intermediate run](https://github.com/joega/yakker/actions/runs/50531968104)
caught two new bookmark tests using the Windows runner's inherited temporary
directory permissions. We stopped that matrix and changed the fixtures to
create private data directories through the recorder. Production permissions
are unchanged. The [final run](https://github.com/joega/yakker/actions/runs/50532664901)
at `4e2ac75` includes the application at `9abffcd` plus that test repair.

The desktop suites passed 118 tests on Linux, 95 on Windows and 94 on
each Mac. Windows also passed player shell, scheduled tray and tray-only
tests. Both Macs recovered a stream in about one second and restored the
GUI while playback continued. Each platform passed the separate accelerated
1,800-second export with simultaneous 1,801-second recording. The distribution
job checked the four packages, checksums, channel promotion and tamper
rejection. [Linux checks](https://github.com/joega/yakker/actions/runs/50532666214)
and [native UI checks](https://github.com/joega/yakker/actions/runs/50532666073)
also passed.

Before distributing a beta, include the [downgrade instructions](phase-9f-reliability.md#before-downgrading)
alongside the downloads. Before RC, repeat on physical audio devices, cover
suspend and network handoffs, and complete an overnight run. The short
hosted checks do not measure battery life or sustained device behavior.
