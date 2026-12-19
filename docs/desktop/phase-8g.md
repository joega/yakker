# Phase 8G · Settings, scheduling and recording

These screenshots show the native Gio development build on Linux. It still
reports the Beta 3 version. [Beta 3](beta-3.md) remains the published beta.

## Settings

![Listening preferences and shortcuts](phase-8g-settings.png)

Open Settings below the station list. Listening groups replay, sleep timer,
default recording length, shortcuts and the close policy. The recording length
field retains a draft across tabs. **Apply** changes the default only after a
successful save. Storage shows current library usage and available controls
for the platform. Stations and Backups display saved entries.

## Record now

![A 30-minute recording with an estimated finish and recorder availability](phase-8g-record.png)

Choose a station independently of playback, then select 15, 30 or 60 minutes
or enter a custom value from 1 to 720. The dialog shows the estimated finish
and how many recording slots are occupied. A preset overrides the default for
this capture only.

![Active capture with elapsed time and a remaining-time indicator](phase-8g-details.png)

Details separates the planned show, padded recording window and actual
capture. The countdown measures wall time until the padded end. A reconnect
can make recorded audio shorter. After recording, the progress bar shows
the saved listening position. Recovered parts have individual navigation
and show a gap only when both timestamps establish one.

## Schedule

![Reviewing a weekday capture with padding and an estimated file size](phase-8g-review.png)

Select **Weekly** for weekday, weekend and daily presets, or choose individual
days. Review the next capture and disk estimate before saving. Changing the
days after review requires a new review. A paused schedule can also be saved.

![Editing the saved schedule using Omarchy Tokyo Night](phase-8g-omarchy.png)

## CPU investigation

Gio caches only the last size and tint on each widget.Icon. The favorites
filter, station rows and player reuse the same IconVG sources at different
sizes and colors. Profiling that sequence showed repeated rasterization.
The player now keys the raster cache by source, pixel size and tint, clearing
it at 128 entries to bound retention across monitor and palette changes.

Three focused runs on a Ryzen 9 5900HX gave a median of 20,357 ns and
21,536 bytes in 20 allocations per iteration before the change. After warmup
the new median was 1,494 ns and zero allocations. This measures a sequence of
ten icons. It does not measure an entire frame.

### Linux playback

Private Sway, null audio, one player at a time, fresh data per run. The
columns show CPU as a percentage of one logical core and resident memory
in MiB. Each cell is the median of three runs. The live test used WBZ-FM
and Boston artwork. The MP3 test used the same paced loopback fixture with
a seek during expansion. Other QA jobs ran during some short trials.

| Workload | Beta 3 CPU / MiB | Phase 8F CPU / MiB | Phase 8G CPU / MiB |
| --- | ---: | ---: | ---: |
| WBZ-FM compact | 2.80% / 126.28 | 2.64% / 127.93 | 2.96% / 126.16 |
| WBZ-FM full | 4.94% / 140.04 | 5.11% / 142.47 | 5.10% / 140.25 |
| MP3 compact | 2.72% / 121.39 | 2.72% / 122.35 | 2.72% / 119.46 |
| MP3 full | 5.26% / 138.38 | 5.60% / 136.89 | 4.94% / 134.72 |

The live comparison used the build before the final recording countdown
change. The MP3 comparison used the final player. Neither workload opens
recording details. The Phase 8G AppImage is 8,739,320 bytes, up 12 KiB
from [Phase 8F](phase-8f.md) and 52 KiB from Beta 3.

### Longer playback samples

One further run per build, sampled for 20 seconds idle and 30 seconds per
playback view, with no other playback tests running. Each process rendered
over 3.45 million frames. These are single observations. Phase 8F ran first
on a fresh compositor, so its startup and RSS include a possible cold-cache
effect.

| Workload | Beta 3 CPU / MiB | Phase 8F CPU / MiB | Phase 8G CPU / MiB |
| --- | ---: | ---: | ---: |
| Idle | 0.69% / 118.62 | 0.59% / 128.03 | 0.64% / 117.09 |
| MP3 compact | 2.93% / 124.88 | 2.77% / 133.18 | 2.77% / 123.12 |
| MP3 full | 5.43% / 144.41 | 5.53% / 152.39 | 5.13% / 141.37 |

The icon fix removes measurable work. The smaller full-view CPU increase
seen in live radio did not reproduce on the controlled MP3 after the fix.
The short live samples still differ by 0.16 percentage points between Beta 3
and 8G. This evidence cannot attribute the entire earlier change to icons
or predict battery life on a physical laptop. Frame timing, waveform density
and playback behavior are unchanged.

### Repeat on Linux

Preserve the published Beta 3 executable as `build/desktop/yakker-beta3` and
the Phase 8F executable from commit `5fe2f35` as `build/desktop/yakker-phase8f`
before building Phase 8G. Run these commands from the repository root.

```sh
tools/desktop/appimage.sh
a=build/desktop/yakker-beta3
b=build/desktop/yakker-phase8f
c=build/desktop/yakker-gio
tools/desktop/compositor.sh sway python3 tools/desktop/compare-live.py \
  "$a" "$b" "$c" "$b" "$c" "$a" "$c" "$a" "$b"
tools/desktop/compositor.sh sway python3 tools/desktop/compare.py \
  tools/ci/tone.mp3 gio phase8f beta3 phase8f beta3 gio beta3 gio phase8f
YAKKER_BENCH_LONG=1 tools/desktop/compositor.sh sway python3 tools/desktop/compare.py \
  tools/ci/tone.mp3 phase8f gio beta3
tools/desktop/compositor.sh sway python3 tools/desktop/linux-background.py "$c"
tools/desktop/compositor.sh sway python3 tools/desktop/graphics-resize.py "$c"
```

## Test coverage

- The Linux Gio suite passed 90 tests with the race detector, a private bus
  and local audio. Hidden scheduled capture reopened 94.22 seconds of audio.
  The Sway interaction suite changed a setting, switched tabs, started and
  stopped a real loopback recording and saved a paused weekday schedule only
  after review. The packaged Quickshell companion recovered recording status
  under nested Hyprland. Twelve view changes and live palette swaps passed.
- [Linux CI](https://github.com/joega/yakker/actions/runs/50501929132) passed
  both Go versions including upgrade, rollback and recording recovery checks
  on Go 1.27. The [Omarchy suite](https://github.com/joega/yakker/actions/runs/50501929108)
  passed full and compact Quickshell checks.
- [Native CI](https://github.com/joega/yakker/actions/runs/50501926684) tested
  the application at `e08ba04`. Subsequent changes cover Linux QA, benchmarking
  and documentation. The five new dialog, timing and icon tests are required
  by the Windows and macOS jobs. Dialog layout tests exercise the minimum
  supported content area at 150% scale.
- Windows x64 passed 73 desktop tests plus three separate shell checks.
  The scheduled tray test reopened a 6.49-second recording. The Windows
  test kit also passed 34 checks locally under Wine. The optional Windows
  endurance run was outside this workflow.
- Apple Silicon passed 72 desktop tests. In the automated background test,
  window recovery took 0.51 seconds and hidden playback used 43.55 MiB RSS.
- Intel Mac passed 72 desktop tests. The same background check measured
  0.60 seconds for window recovery and 31.91 MiB RSS during hidden playback.
  Both Mac runners reconnected in one second. The test deliberately
  interrupts the stream and restarts the GUI.

The macOS and Windows results are automated runs on GitHub-hosted systems.
Only Linux received visual inspection here. The short background samples
and OS-specific memory counters are unsuitable for ranking platforms.
No physical sound-device, sleep or overnight run was performed in Phase 8G.
