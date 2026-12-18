# Phase 4J • Linux RC4 desktop integration

On December 17, 2026, the frozen x86-64 RC4 package passed recovery and
full-buffer checks on three private Wayland desktops. The AppImage and
extracted player SHA-256 digests matched the [RC4 baseline](phase4i.json).
See [measurements and hashes](phase4j-integration.json).

## Recovery and rewind

| Desktop | Forced EOF recoveries | Expanded RSS after recovery | Compact RSS with full rewind | Oldest playback behind live |
|---|---:|---:|---:|---:|
| Hyprland with Omarchy Tokyo Night | 3/3 | 160.13 MiB | 114.64 MiB | 1,799.89 s |
| GNOME Shell | 3/3 | 153.05 MiB | 112.66 MiB | 1,799.99 s |
| KDE Plasma | 3/3 | 153.45 MiB | 112.29 MiB | 1,799.96 s |

The expanded test used 120 one-second samples of a paced local MP3.
Each player accepted MPRIS pause, five-second rewind and resume. Position
advanced at every subsequent check. Plasma also passed KWin-confirmed
minimize and restore, with 139.20 MiB median minimized RSS. Expanded RSS
in the table covers the final 20 samples.

A separate compact run on each desktop filled the ring at accelerated
speed, switched to paced input and measured median RSS for ten seconds
after rewinding ten seconds. Each reached the oldest retained audio,
rendered more than four seconds there and returned live. All three used
one unlinked 28,917,760-byte file in a temporary tmpfs cache.

An additional expanded Hyprland run placed the cache on Btrfs. It reached
1,799.92 seconds behind live and passed the same playback and return checks.
Median RSS was 150.11 MiB and CPU was 2.97% of one logical core. The file
size matched the tmpfs runs and the rewind directory was empty after exit.

These concurrent, short runs used timed silent output on one AMD host.
RSS includes shared mappings and excludes file cache outside the player.
The 100/150 MiB compact/expanded goals remain unmet in this sample.

## Package, recording and hardware

- Both RC3 and RC4 package checksums passed. Launcher replacement, rollback,
  reinstall and repeated removal preserved the isolated library preferences.
- The extracted-and-run package passed hidden-workspace MPRIS controls on
  private Sway. Quickshell loaded the repository widget, verified identical
  to the packaged files. It observed playback and recording, paused, changed
  volume, requested rewind and resumed. With Gio closed, the recorder kept
  writing past the initial lease and finalized an Opus file. The widget
  cleared and correctly expired a simulated abandoned lease.
- A transient systemd user recorder reported an available library and the
  expected executable digest. Its socket disappeared after shutdown.
  No login service was enabled.
- On private KWin the packaged player rendered 496,320 frames of digital
  silence to a physical C-Media USB stereo output at 48 kHz. The process
  reported amdgpu graphics activity.

These checks used extracted application files. They do not establish FUSE
mount support, audible quality, hotplug or real suspend/resume behavior.

## Reproduction

Extract RC4 under the checkout and point `exe` at its absolute AppRun path.
Use the [desktop test prerequisites](README.md#phase-4d-linux-checks).
Run the recovery and full-buffer commands in separate private sessions.

```sh
tone=build/go-player/tone.mp3
for desktop in hyprland gnome plasma; do
    hide=0
    if [ "$desktop" = plasma ]; then hide=1; fi
    YAKKER_HIDE="$hide" tools/desktop/compositor.sh "$desktop" \
        python3 tools/desktop/stability.py "$exe" "$tone" 120 || exit 1
    YAKKER_VERIFY_DISK=1 tools/desktop/compositor.sh "$desktop" \
        python3 tools/desktop/graphics-history.py "$exe" "$tone" || exit 1
done
cache=$(mktemp -d "$PWD/build/desktop/cache.XXXXXXXX")
tools/desktop/compositor.sh hyprland env YAKKER_VERIFY_DISK=1 XDG_CACHE_HOME="$cache" \
    python3 tools/desktop/graphics-history.py "$exe" "$tone" -expanded
```

For the transient service smoke check, run the existing script from a
scratch directory with `build/desktop/yakker-gio` symlinked to that same
extracted executable. The script resolves this path before launching.
