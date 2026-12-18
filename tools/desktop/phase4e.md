# Phase 4E performance and reliability • 2026-12-16

The x86-64 AppImage is **7.71 MiB**, up 88 KiB from Phase 4D. The
executable is 17.40 MiB. Playback, history and export remain in process.
The package passed its launcher, companion, checksum and glibc 2.34 checks.

## Matched tests

Each row compares Phase 4D with the packaged Phase 4E executable on the
same host. CPU is a percentage of one logical core. RSS is median resident
memory, including shared libraries. Values exclude the compositor, recorder,
audio server and shell.

| Player and state | RSS before → after (MiB) | CPU before → after |
|---|---:|---:|
| Compact, live, visible on Sway | 235 → 182 | 8.27% → 2.74% |
| Compact, live, hidden on Sway | 243 → 185 | 3.50% → 2.06% |
| Expanded, hidden on Sway after rewind | 278 → 225 | 4.48% → 2.63% |
| Expanded, restored on Sway after rewind | 279 → 237 | 20.03% → 5.43% |
| Expanded, minimized on Plasma after rewind | 231 → 182 | 3.94% → 2.58% |
| Expanded, restored on Plasma after rewind | 233 → 196 | 5.38% → 2.87% |

All sessions used a paced 128 kb/s MP3 fixture, timed null output and a
private bus. Each forced three EOFs and required exactly four connections.
Compact runs stayed live for 150 samples. Expanded runs used 120 samples
with pause, five-second rewind and resume while hidden. The first and last
30 samples were visible. The harness sampled once a second, excluded the
transitions and checked continued position changes. Sway verified visibility
in its window tree. KWin set and checked the player's minimized property
and acknowledged each change through the private MPRIS interface.

## Visible playback on three desktops

These separate 180-sample runs used the expanded player and the same
disconnect and rewind sequence. The table shows the final 20 samples.

| Session | RSS (MiB) | PSS (MiB) | CPU |
|---|---:|---:|---:|
| Hyprland with Omarchy theme | 209.0 | 112.7 | 2.72% |
| GNOME Shell | 203.0 | 107.8 | 2.77% |
| KDE Plasma | 200.6 | 105.1 | 2.72% |

The sessions ran concurrently. PSS apportions shared pages and varies with
the other processes present. The software-rendered Sway runs loaded large
graphics libraries, including LLVM. Compare within each setup. A single run
per configuration cannot establish small differences between desktops.

## Changes

- Rewind storage grows in reusable 80 KiB pages up to the same 30-minute
  limit. A full buffer still costs about 27.5 MiB. The encoder reuses its
  packet storage. Opus now builds for speed at the same bitrate and complexity.
- MP3 uses the frame decoder already linked by miniaudio. The build extracts
  declarations from the pinned header. Streaming tests cover short reads,
  mono, stereo, garbage, partial boundaries, cancellation and end of input.
- Live counters refresh once a second. Controls remain event-driven and the
  clip editor and saved player retain quarter-second updates. After five
  seconds without a frame the desktop loop asks Go to return unused memory
  once. No periodic collection is forced while hidden.
- The Quickshell companion watches expiring per-owner markers. The packaged
  test verified transport, capture, closing Gio, renewal past the original
  expiry, stopping capture, and expiry of a simulated abandoned marker.
  A transient systemd recorder passed snapshot, digest and cleanup checks.

## Reliability

All **37 live stations** passed ten-second rewind and independent decoding
of two-second Opus clips with nonzero peaks. No reconnects were needed in
these short live checks. Both accelerated fixture tests ingested twelve
30-minute windows, forced a disconnect, replayed and exported the oldest
retained audio and returned live.

| Six hours of input | Earlier CPU seconds | Final CPU seconds | Final peak RSS (MiB) |
|---|---:|---:|---:|
| MP3 | 360.1 | 108.2 | 71.6 |
| AAC | 112.7 | 102.4 | 44.5 |

The earlier runs already used paged history. Both the Opus build and MP3
decoder changed afterward. Accelerated CPU time measures ingestion, not
wall-clock listening. An intermediate build with paged
history ran for ten minutes. A later build with dr_mp3 ran for 320 seconds
before the memory reclamation change. Both recovered and resumed playback
while hidden and continued after restoration. See the [per-run data](phase4e.json).

The recorder suite recovered after process interruption, switched AAC to
MP3, finalized linked parts, handled missing audio, preserved schedule
ownership and restored bookmarks and play positions. Virtual PipeWire
speaker changes, Pulse restart, simulated suspend, isolated network address
changes and the stalled-stream watchdog passed. Desktop and engine race
tests and vet passed.

These results cover virtual sessions on one host. Physical audio, laptop
battery impact, a real suspend cycle and overnight listening remain open.
Memory can grow while history fills. Repeat a multi-hour real-time session
with a populated library before treating these figures as steady-state
budgets. See the [reproduction commands](README.md#phase-4e-performance-and-recovery).
