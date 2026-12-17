# Phase 4G • Linux RC2 performance

RC2 keeps the 30-minute rewind default, 128 kb/s stereo Opus history, native
audio output, Go inlining, station artwork and existing file formats. It
targets repeated library work, clip memory, Live Only mode and download size.
These are local Linux x86-64 candidates. No release was published.

## Package

| File | RC1 bytes | RC2 bytes | Change |
|---|---:|---:|---:|
| Executable | 18,246,952 | 17,848,072 | −2.19% |
| AppImage | 8,079,864 | 7,547,384 | −6.59% |

The Linux build puts native functions and data into separate sections for
linker garbage collection. PNG encoding uses stronger lossless compression.
SquashFS uses 1 MiB blocks and Zstandard level 19. The highest glibc symbol
remains 2.34. The [earlier size experiments](performance-audit.md) explain
why the smaller build with disabled inlining was rejected.

## Repeatable CPU and allocation measurements

Medians of three runs per configuration, Go 1.27.4 on a Ryzen 9 5900HX.
RC1 used the source at `bd4982a`. Both used the same native archives.
Benchmarks run one package at a time. Time is per operation. Allocations are
cumulative bytes allocated by Go, distinct from resident memory.

| Operation | RC1 | RC2 |
|---|---:|---:|
| 100 recordings, snapshot | 0.711 ms | 0.175 ms |
| 1,000 recordings, snapshot | 7.533 ms | 1.499 ms |
| 4,096 recordings, snapshot | 31.697 ms | 6.977 ms |
| 4,096 recordings, snapshot allocations | 8,923,054 B | 2,417,372 B |
| 100 recordings, warm layout | 171 µs | 46.7 µs |
| 1,000 recordings, warm layout | 1,520 µs | 46.8 µs |
| 4,096 recordings, warm layout | 5,733 µs | 46.9 µs |
| 4,096 recordings, warm layout allocations | 6,919,706 B | 3,883 B |
| 30-minute waveform, 150 bins | 169.7 µs | 42.0 µs |
| Recent 20 ms PCM render, gain 75 | 2.436 µs | 2.440 µs |

- Snapshot tests use one real file per recording. The cache compares the
  fields affecting group membership and sort order. Each scan still checks
  current file availability, size and symlink safety. One anchored folder is
  open at a time. Periodic snapshots run off the Gio thread with at most one
  outstanding poll. New ownership or explicit refresh invalidates old results.
  Explicit commands can still wait for I/O, including a forced checkpoint
  that must follow a pending save.
- Warm layout measures the same 658 × 671 viewport after building the index.
  A replacement snapshot, a new query or a parts toggle still requires work.
  It excludes GPU, IPC and disk time. Controls, durations and confirmations
  are calculated for visible rows. The notification loop can renew the
  Quickshell marker without requesting a second filesystem scan.
- The original Omarchy client opts into incremental updates. With 4,096
  representative rows, the full message is 1,324,350 bytes. A steady playback
  update measured 993 bytes and 5.4 µs. This compares the message types,
  not identical metadata. Attach, reconfiguration and changed snapshots
  still send the library. Older clients retain the full protocol.
- Freezing 120 seconds of live audio now allocates 2,289,761 bytes versus
  23,040,000 bytes for RC1's PCM alone. The benchmark measures freezing,
  excluding subsequent waveform analysis. A cut keeps compressed packets,
  pre-roll and the live PCM tail. Analysis and export decode in chunks on
  workers. Preview still decodes the selected span, so looping the maximum
  selection can temporarily allocate the full PCM size. The saved waveform
  cache retains eight plots and checks file identity, size and modification
  time on reopen.

## Desktop comparison

Paired private sessions with the expanded player, timed silent output and
a paced local MP3. Each pair recovered from three intentional EOFs, paused,
rewound five seconds and resumed. The visible figures use the last 20
samples of 100 on Hyprland, Mutter and KWin and 120 on GNOME Shell and
Plasma. Plasma also exercised actual minimization and restoration through
the private compositor. CPU is a percentage of one logical core.

| Session | RC1 RSS → RC2 RSS (MiB) | RC1 CPU → RC2 CPU |
|---|---:|---:|
| Hyprland with Omarchy theme | 208.66 → 206.32 | 2.66% → 2.61% |
| GNOME Shell | 198.01 → 198.82 | 2.66% → 2.66% |
| Mutter | 206.04 → 205.00 | 2.66% → 2.61% |
| KWin | 201.64 → 203.69 | 2.72% → 2.72% |
| Plasma minimized | 181.45 → 181.33 | 2.33% → 2.36% |
| Plasma restored | 195.86 → 194.85 | 2.82% → 2.66% |

Short desktop runs show no consistent reduction in baseline RSS. A separate
RC1 Sway memory sample had about 49 MiB of resident LLVM mappings and 30 MiB
of NVIDIA compiler mappings. Shared libraries and the software renderer
strongly affect these measurements. Driver mappings alone do not identify
the active GPU.

## Release checks

- All 37 public streams passed a ten-second rewind and independent decoding
  of a non-silent two-second Opus export. No reconnects occurred in that
  short audit. This used the rebuilt standalone CLI and shared engine.
- Each accelerated six-hour input wrapped the buffer 12 times, recovered
  from a disconnect, exported and replayed the oldest retained audio and
  returned live. MP3 used 102.3 CPU seconds and 71.7 MiB peak RSS. AAC used
  95.9 CPU seconds and 44.8 MiB peak RSS.
- Recovery checks covered AAC to MP3 changes, crash recovery, weekly
  schedules, linked parts, a missing part, bookmarks, resume, source-time
  export, device switches, Pulse restart, simulated sleep, isolated network
  switching and a stalled stream.
- Root, CLI, engine and desktop tests and vet passed, including race tests
  on the CLI, engine and desktop. The RC1 to RC2 launcher upgrade, rollback,
  reinstall and removal passed. Recorder replacement and rollback used the
  real RC1 binary with simulated systemctl. A separate transient user service
  passed digest, snapshot and socket cleanup checks. The extracted package
  passed MPRIS and Quickshell checks including lease renewal with Gio closed.
- A separate KWin test on amdgpu routed 496,680 silent frames to a C-Media
  USB output at 48 kHz. Mounted FUSE startup, listening quality, physical
  hotplug and actual suspend remain unverified.

## Reproduce

After building both checkouts as described in the [desktop instructions](README.md),
run from RC2 with the other checkout in `RC1`. The baseline switch selects
the original C flags. Each checkout needs its staged desktop sources.

```sh
YAKKER_BASELINE_FLAGS=1 tools/desktop/benchmarks.sh "$RC1"
tools/desktop/benchmarks.sh
for root in "$RC1" "$PWD"; do
    exe="$root/build/desktop/yakker-gio"
    tools/desktop/compositor.sh sway python3 tools/desktop/endurance.py \
        "$exe" build/go-player/tone.mp3 > "$root/build/desktop/endurance.jsonl" &
done
wait
```

Check both JSON logs for a final passed record. For the separate temporary
rewind check append `--live-only --seconds 1200 --drop 300` to each Python
command and use separate logs. The [Phase 4E commands](README.md#phase-4e-performance-and-recovery)
cover the station, codec and recovery workloads.
