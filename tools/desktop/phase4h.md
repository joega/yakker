# Phase 4H • Graphics memory on Linux

RC3 reached the 100–150 MiB target in compact and expanded playback during
short hardware-accelerated runs. Full rewind in the expanded player and
expanded software rendering still exceeded it. See the [paired measurements,
image hashes and executable hashes](phase4h.json).

## What uses the memory

On this Ryzen 9 5900HX host, the only active graphics device used amdgpu.
With both EGL vendors installed, RC2's idle KWin process had about 38 MiB
of NVIDIA libraries resident, 32 MiB of LLVM and 18 MiB of other graphics
libraries. An RC2 trial with only Mesa selected still used amdgpu and
reduced expanded RSS from 180.1 to 140.2 MiB. Much of that difference is
file-backed shared code. A smaller process RSS does not imply the same
amount of free system RAM. PSS apportions shared pages among their users.
Neither metric measures all GPU memory.

RC3 selects the installed Mesa EGL manifest during Gio startup only on a
recognized Wayland configuration with one supported PCI display device,
an amdgpu or i915 driver and a visible render node. The two standard
Mesa and NVIDIA manifests must be present. Unknown, custom, hybrid and
NVIDIA configurations retain system discovery, as do explicit driver
overrides. Set `YAKKER_SYSTEM_EGL=1` for a per-launch opt-out. No system
configuration changes are needed. Intel and NVIDIA hardware were not
available for this test. Systems that never loaded an unused driver should
expect a smaller difference.

A second change releases unused Go pages and, on glibc, native heap pages
after the initial window settles, after a resize burst, on suspension of
frame callbacks and once when the rewind ring fills. This runs outside
the UI lock. Rendering, audio quality, history length, fonts, artwork and
window sizes are unchanged. Lowering GOGC to 40 in a separate trial gave
no consistent additional benefit, so the normal collector settings remain.

## Matched measurements

Median RSS in MiB for RC2 → RC3 on the same machine using separate private
compositors and data directories. The benchmark plays local MP3 into a
timed silent device and expands after a seek. Each column samples 3–4
seconds in a 20-second run. Only the player process is included.

| Desktop | Idle | Compact playback | Expanded playback |
|---|---:|---:|---:|
| Hyprland with Omarchy theme | 148.1 → 103.0 | 149.1 → 107.1 | 181.8 → 130.8 |
| GNOME Shell | 148.8 → 102.2 | 150.6 → 105.7 | 179.8 → 128.5 |
| KDE Plasma | 148.0 → 101.3 | 149.9 → 105.2 | 178.8 → 128.5 |
| KWin | 149.5 → 102.1 | 151.0 → 105.9 | 180.4 → 129.4 |
| Sway with software rendering | 176.2 → 131.7 | 179.4 → 136.1 | 225.0 → 174.2 |

For a full history, the KWin test injected over 30 minutes of MP3 as fast
as the engine could ingest it. It then switched to a paced stream, sought
to live, rewound ten seconds and verified continued playback. The ten-second
measurement after rewind showed 205.6 → 141.8 MiB compact and 245.6 → 173.4
MiB expanded. CPU was 2.57% → 2.47% of one core compact and 2.46% → 2.67%
expanded. This accelerated stress case does not predict a real-time peak.
Small CPU variations in these short, concurrent tests are inconclusive.

In paired 150-sample Plasma runs, playback recovered from three stream
disconnects and continued through minimize and restore. Minimized RSS fell
from 185.7 to 142.4 MiB and CPU went from 2.58% to 2.50% of one core.
After restoring the expanded player, RSS was 202.6 → 158.7 MiB. The
rewind buffer continued filling throughout the test, so the change between
states includes additional audio history.

## Compatibility

- A private Sway test cycled between player sizes 12 times in each build.
  The compact and expanded idle window pixel hashes matched across builds.
  Both median resize times were 129 ms including 120 ms of simulated key
  delays. The test detects gross stalls, not individual frame latency.
- The desktop and engine passed race tests and vet. The extracted package
  passed hidden MPRIS, recorder and Quickshell tests. Upgrade and rollback
  between RC2 and RC3 preserved preferences. The glibc requirement is 2.34.
  Both AppImages are 7,547,384 bytes. The RC3 executable is 17,872,872 bytes,
  up 24,800 bytes from RC2.
- A separate KWin test verified amdgpu graphics activity and 495,900
  rendered frames of silence through a physical USB audio output. Audible
  quality, physical hotplug, mounted FUSE startup and another eight-hour
  run were outside these measurements.

## Reproduction

Use an extracted executable for each build and the same 128 kb/s two-second
MP3 fixture. Run these from the repository root. Substitute the executable
path in `exe` for the other build. Set `YAKKER_QA_PREFIX` if the compositor
dependencies are staged locally. The resize test uses wtype and grim inside
a private Sway desktop.

```sh
exe=build/desktop/yakker-gio
tone=build/go-player/tone.mp3
for desktop in kwin gnome plasma hyprland sway; do
    tools/desktop/compositor.sh "$desktop" python3 tools/desktop/graphics.py "$exe" "$tone"
done
tools/desktop/compositor.sh kwin python3 tools/desktop/graphics-history.py "$exe" "$tone"
tools/desktop/compositor.sh kwin python3 tools/desktop/graphics-history.py "$exe" "$tone" -expanded
tools/desktop/compositor.sh sway python3 tools/desktop/graphics-resize.py "$exe"
YAKKER_HIDE=1 tools/desktop/compositor.sh plasma python3 tools/desktop/stability.py "$exe" "$tone" 150
```
