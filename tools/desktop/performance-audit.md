# Yakker performance and size audit • 2026-12-16

**First reduce work per recording on the UI thread.** Then reduce repeated
library scans in the shared recorder. For distribution, the best measured
compromise is a **7.21 MiB AppImage** with normal Go inlining. RC1 retains
the original build flags and passed its [eight-hour endurance test](phase4f.json).

This review covers the three Go modules, the original Omarchy QML and
controller, the Gio companion, and Linux packaging. It combines source
inspection, linked-symbol analysis, CPU and allocation profiles, and test
packages. No measurements here establish what another reviewer had in mind.

## 1. Large libraries put work on the playback and input paths

One warm local run on Linux x86-64, Ryzen 9 5900HX, Go 1.27.4. Snapshot
fixtures used separate real files in one directory. Layout fixtures used
playable shows with one part each in a constant 658 × 671 viewport. The
status test encoded representative records with short names. Allocation
figures measure cumulative Go allocations per operation, not resident memory.

| Recordings | Recorder snapshot | Allocated | Gio recordings layout | Allocated | Legacy JSON per message |
|---:|---:|---:|---:|---:|---:|
| 0 | 0.025 ms | 10.7 kB | 0.005 ms | 0 B | 1,345 B |
| 100 | 0.73 ms | 183 kB | 0.18 ms | 148 kB | 33,642 B |
| 1,000 | 7.30 ms | 2.03 MB | 1.39 ms | 1.62 MB | 324,342 B |
| 4,096 | 30.65 ms | 8.92 MB | 5.20 ms | 6.92 MB | 1,324,350 B |

The last row uses the configured recording limit. At that size a single
snapshot exceeds a 16.7 ms frame budget even before IPC, layout or painting.
The tests are independent, so their totals do not describe every frame.
Small libraries are inexpensive.

1. **Prepare only visible rows.** In [workspace.go](workspace.go#L255),
   every layout groups, sorts, formats and allocates actions for the entire
   library. The Gio list virtualizes drawing after the expensive work.
   The allocation profile attributed 95% of allocated bytes directly to
   `panel.recordings`. Cache groups and sorted indices per immutable
   snapshot, rebuild the filtered index when the query or expanded group
   changes, and build captions and actions in the visible-row callback.
   Preserve live durations and the current confirmation target. Test with
   4,096 entries, linked parts, search, deletion and keyboard focus.
2. **Keep filesystem and IPC work off the UI lock.** [session.read](session.go#L266)
   refreshes and checkpoints on a three-second cadence. It runs from layout
   and the [desktop loop](media.go#L268) under the panel lock. A slow service
   can block input and media keys. Coalesce requests in a worker and publish
   completed snapshots through the UI queue. Discard stale responses after a
   mutation or ownership change. Preserve revision checks for all writes.
3. **Reduce the cost of a snapshot.** [Manager.Snapshot](../../internal/recording/manager.go#L271)
   holds the manager mutex while deriving show IDs, checking files, previewing
   schedules and sorting. In the combined CPU profile, `managedInfo` accounted
   for 46% cumulatively, including 25% for `os.OpenRoot`. Reuse one anchored
   root per folder per scan, preallocate result slices and cache stable show
   grouping. Keep symlink refusal, external deletion detection and current
   file checks before destructive operations. Time zone lookup was prominent
   in the empty case. Cache it only with an invalidation strategy.
4. **Avoid a second full scan for notifications.** [notices.go](notices.go#L75)
   requests its own snapshot and rereads preferences every three seconds,
   including when quiet. Use an owner-side lightweight status feed with a
   separate heartbeat for Quickshell. The marker must renew during steady
   recordings even when no metadata changes.
5. **Reduce legacy IPC.** [controller.publish](../../internal/radio/radio.go#L569)
   serializes all state, including the recording list, on position ticks.
   [RadioService.qml](../../RadioService.qml#L418) parses it and replaces the
   library. A 4,096-entry example costs 1.32 MB per message even before QML
   handling. Send a full snapshot on attach and on library changes, and
   negotiate small playback updates with older clients. Do not depend solely
   on the index revision for external file and capture changes.

## 2. Package size experiments

Release flags already strip symbols and DWARF. Comparisons used the same
AppDir contents and runtime with the executable replaced. Larger blocks
used Zstandard level 19 and 1 MiB blocks. Sizes include the Type 2 runtime.
The KWin column is one expanded 100-sample run per binary on concurrent
private displays, measured over the final 20 samples after a five-second
rewind. CPU is a percentage of one logical core.

| Configuration | Executable bytes | AppImage bytes | MiB | CPU |
|---|---:|---:|---:|---:|
| RC1 | 18,246,952 | 8,079,864 | 7.71 | 2.98% |
| Larger blocks only | 18,246,952 | 7,739,896 | 7.38 | same executable |
| Discard unused native sections | 17,835,784 | 7,924,216 | 7.56 | 3.03% |
| Native sections and larger blocks | 17,835,784 | 7,555,576 | 7.21 | same executable |
| Above with size-optimized C wrappers | 17,770,248 | 7,539,192 | 7.19 | 2.98% |
| Native sections, larger blocks, no Go inlining | 16,504,200 | 6,736,376 | 6.42 | 3.23% |

**Prefer normal Go inlining.** In three paired benchmark repetitions the
median 4,096-row layout rose from 5.73 to 8.42 ms without inlining. Rendering
a 20 ms block from recent PCM rose from 2.48 to 4.13 µs. The last change is
small in absolute terms. All variants recovered from the three forced stream
disconnects. RC1, the 7.21 MiB and 6.42 MiB packages passed extracted playback,
Quickshell, recorder and stale indicator checks. The 7.21 MiB build saves
524,288 bytes. Extra C size tuning saved only 16 KiB more.

For reproduction, append `-ffunction-sections -fdata-sections` to CGO_CFLAGS
and `-Wl,--gc-sections` to CGO_LDFLAGS for the desktop build. Add
`--mksquashfs-opt=-b --mksquashfs-opt=1M --mksquashfs-opt=-Xcompression-level --mksquashfs-opt=19`
to the Zstandard packaging invocation. The optional variants appended `-Os`
to the C flags or `-gcflags=all=-l` to go build. Static Opus archives stayed
unchanged. Test cold FUSE startup before adopting larger blocks. This host
denied FUSE mounts. Extraction timings varied and do not measure mounted
launches. The pinned packaging tool supports Zstandard only.

### What actually ships

- The desktop, standalone CLI, original controller and original TUI are
  separate build targets. Gio links neither Fyne nor the terminal UI.
  Removing those source trees would not shrink the Gio package. The legacy
  release does ship two Go executables. A shared entry point could remove
  duplicate runtime and application code there, with migration cost for
  service paths, process identity and updater verification.
- ELF inspection found 8.30 MB of executable code, 5.56 MB in Go's
  `.gopclntab` and 1.59 MB of Go type information. Runtime metadata survives
  stripping. The 32 MiB crypto reservation is zero-initialized BSS and adds
  no equivalent payload to the file. Never remove TLS validation to save space.
- A symbol-bearing comparison build attributed approximately 996 kB of
  text to go-text shaping and 717 kB to Gio. Station PNGs total 654,547 bytes
  before package compression. Changing text stacks risks font fallback and
  accessibility. The full set of original artwork and the build caches are
  outside the AppImage.
- Miniaudio included unused decoder code. Explicitly disabling additional
  subsystems after section collection saved only 8 KiB of executable size.
  Retaining device and codec coverage is the better trade.

## 3. Audio, editing and background work

- The full 30-minute [waveform](../go-player/engine/wave.go) scans up to
  90,000 peaks under the audio mutex. It measured 167 µs with no allocations.
  The live PCM render also allocated nothing. Only prioritize hierarchical
  peak caches if callback latency measurements show underruns.
- [Clip preparation](cuts.go#L44) can decode 120 seconds synchronously,
  allocating 21.97 MiB of PCM before scratch space. Move preparation and
  export to cancellable workers, retaining the immutable source boundary.
  [Saved waveform generation](plot.go#L27) already runs asynchronously but
  decodes the entire file on each reopen. Cache peaks by verified file
  identity, with bounded storage and invalidation after repair or replacement.
- The desktop loop calls `read` twice on an active MPRIS tick. Theme files
  are reparsed every second while visible. Address lists are collected every
  second by each environment watcher. These are lower-priority opportunities
  than whole-library work. Keep wake, device and network recovery tests.
- The 1 Hz playback refresh is already throttled. The 16 ms scroll timers
  in the original Panel.qml are one-shot timers. They do not establish a
  continuously running 60 Hz redraw loop.

## Reproduce

From the repository root, build the staged modules before testing. Supply
the local codec paths used by the normal build scripts.

```sh
tools/go-player/build.sh
tools/desktop/build.sh gio
go test ./internal/recording ./internal/radio -run '^$' -bench 'Benchmark(LibrarySnapshot|PlaybackStatus)' -benchmem
export CGO_CPPFLAGS="-I$PWD/build/go-player/native/include -I$PWD/build/go-player/native/include/opus"
export CGO_LDFLAGS="-L$PWD/build/go-player/native/lib"
export CGO_CFLAGS="-O2 -g -fno-math-errno"
(cd build/desktop && go test -trimpath -tags 'gio novulkan netgo osusergo' -run '^$' -bench 'Benchmark(RecordingRows|FullWaveform|RenderLive)' -benchmem . github.com/joega/yakker/tools/go-player/engine)
```

To isolate CPU and allocation costs, run a single package with
`-cpuprofile cpu.out -memprofile mem.out` and inspect both profiles with
pprof. The UI benchmark excludes GL, disk I/O and IPC. The snapshot benchmark
excludes initial fixture creation, service JSON transfer and rendering.
