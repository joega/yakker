# Phase 8F · Desktop player design

These are captures of the Linux development build playing WBZ-FM. The
published [Beta 3](beta-3.md) is the performance baseline. The test
AppImage still reports the Beta 3 version.

![Full player with Boston skyline, rewind position and active recording](phase-8f-player.png)

The full player keeps the station list, listening controls and library
visible together. Settings stays at the bottom of the sidebar. The waveform
shows how far playback sits behind live radio. Hover to preview a seek,
select Go live to catch up, or open Clip to drag either trim handle.
Saved audio has its own position, bookmarks and speed control.

![Compact player with the same station, volume and rewind position](phase-8f-compact.png)

The full view stays at 988 × 726. Compact changes from 464 × 330 to
510 × 268. Select the title to change stations. The ellipsis trades the
waveform for previous and next station, stop, theme and favorite controls.
Ctrl+E or the labeled button switches views.

## Omarchy

![The full player following Omarchy Tokyo Night](phase-8f-omarchy.png)

The native Gio renderer draws the skyline locally for each of the 19
catalog cities and retains just the current city and tint. Switching views
reuses that image. Changing the theme replaces it. There is no remote art
service, new renderer dependency or continuous animation for the skyline.

A private Sway test compared pixels over 12 view switches, applied dark and
light Omarchy palettes, checked that malformed colors left the last valid
theme intact and restored the original dark palette. A separate nested
Hyprland test installed the AppImage companion in a disposable profile and
verified that Quickshell recovered an active recording. Neither test needs
to change the signed-in user's theme or bar.

## Performance against Beta 3

Linux x86-64, private Sway, null audio output, fresh profile per process.
Numbers are medians of three runs per build. RSS includes shared pages.
CPU is a percentage of one logical core. These short samples include
ordinary startup and scheduling variation. Some fixture runs overlapped
other tests. Use the loopback MP3 to repeat the same audio and the live
station to exercise the real identity, logo and skyline. Live content
changes between runs.

| Workload | Beta 3 RSS (MiB) | 8F RSS (MiB) | Beta 3 CPU | 8F CPU |
| --- | ---: | ---: | ---: | ---: |
| Compact idle | 118.50 | 116.37 | 0.82% | 0.55% |
| Compact MP3 | 122.82 | 120.77 | 2.97% | 2.72% |
| Full MP3 after seek | 139.55 | 135.87 | 5.27% | 5.60% |
| Compact WBZ-FM | 127.06 | 126.36 | 2.96% | 2.80% |
| Full WBZ-FM | 141.39 | 141.34 | 5.10% | 5.76% |

Full-window memory with live artwork was effectively unchanged. Full-view
CPU increased in both sets, by 0.33 and 0.66 percentage points. Profile
full-window drawing on a physical desktop before drawing conclusions about
battery life. All 12 runs advanced audio through the view change. The
fixture median time to map was 122 ms for Beta 3 and 127 ms for 8F. One
8F run took 429 ms, so this sample cannot establish a startup trend.

The executable grew from 18,944,392 to 19,024,168 bytes. The x86-64
AppImage grew from 8,686,072 to 8,727,032 bytes (+40 KiB).

## Repeat the comparison

Run from the source root with the verified Beta 3 AppImage payload copied
to `build/desktop/yakker-beta3`. The live check uses the default station
and requires network access. It measures six seconds per view after
three seconds of settling. The fixture uses the built-in benchmark clock
and samples for roughly 3–4 seconds per view.

```sh
tools/desktop/appimage.sh
tools/desktop/compositor.sh sway python3 tools/desktop/compare.py \
  tools/ci/tone.mp3 gio beta3 beta3 gio gio beta3
old=build/desktop/yakker-beta3
new=build/desktop/yakker-gio
tools/desktop/compositor.sh sway python3 tools/desktop/compare-live.py \
  "$old" "$new" "$new" "$old" "$old" "$new"
tools/desktop/compositor.sh sway python3 tools/desktop/graphics-resize.py "$new"
tools/desktop/compositor.sh sway python3 tools/desktop/linux-background.py "$new"
YAKKER_COMPOSITOR=hyprland tools/desktop/omarchy/recovery.sh build/desktop/Yakker-x86_64.AppImage
```

The Linux Gio suite passed 85 tests under the race detector. The desktop
interaction run covered first launch, station selection, preferences,
background playback, clip export, rename and confirmed deletion. The audit
probes and platform checks passed. Windows and macOS coverage here is Go
compile and Gio dependency selection for amd64 and arm64. Native rendering,
input, audio devices and performance on those systems still need verification.
