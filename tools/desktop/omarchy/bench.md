# Omarchy controller resource use

A 12-second playback sample on Linux x86-64 used **23.68 MiB** for the two 2.0 processes together, down from **56.26 MiB** for the 1.11 controller and mpv. Keeping the 2.0 engine ready cost an additional 12.27 MiB when idle. During playback, CPU rose by about 0.92 percentage points of one core.

| Mode | Processes | Median PSS | Highest sampled PSS | CPU, one core |
| --- | ---: | ---: | ---: | ---: |
| 1.11.0 idle | 1 | 6.40 MiB | 6.40 MiB | <0.1% |
| 2.0 idle | 2 | 18.67 MiB | 18.83 MiB | <0.1% |
| 1.11.0 playing | 2 | 56.26 MiB | 56.89 MiB | 1.33% |
| 2.0 playing | 2 | 23.68 MiB | 23.90 MiB | 2.25% |

## Reproduce

Run `python3 tools/desktop/omarchy/benchmark.py` from the repository root on Linux with the 1.11.0 amd64 release archive in `dist/`, a current `build/desktop/yakker-gio`, Python 3.12+, D-Bus and mpv. The script verifies the archive against its pinned SHA-256, creates separate temporary homes and session buses, then serves the same paced 128 kb/s MP3 fixture on loopback. It measures the controller and its descendants. The fixture server, D-Bus daemon, Quickshell renderer and desktop window are excluded.

The 2026-12-18 run used mpv 0.42.0 with `--ao=null` and the Phase 7 desktop build with `-quickshell -null` and its background owner. The 2.0 binary SHA-256 was `47ade2436593765c6391730a0768025c170bb32c8344379b518988b5273a977b`. Both reported 30 minutes of configured rewind. After three seconds of playback warmup, the playheads advanced 12.01 and 12.00 seconds respectively.

The script sums proportional set size (PSS) from Linux `smaps_rollup` once per second, then reports the median and highest sample. CPU uses the change in process user and system ticks divided by wall time. Neither idle run accumulated a tick at 100 Hz. This single short run measures the initial cost of listening. A full 30-minute buffer, physical audio output, hardware power usage and rendered popup costs need separate measurements.
