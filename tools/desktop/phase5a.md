# Phase 5A • Platform separation

Linux RC5 (`47b6552`) remains the release baseline. The comparison build
`2.0.0-rc.5+phase5a` is for development. [Measurements, station IDs and
checksums](phase5a.json) accompany this report.

## Where changes belong

- Keep live playback, buffering, recovery, scheduling, recorder messages,
  media state and Gio layout in shared Go code. Translate native events and
  commands at the host boundary.
- Linux retains Omarchy palette reload, Quickshell recording leases, MPRIS,
  notifications, portal dialogs, the launcher, sleep inhibition and systemd
  recorder management. Linux authenticates local recorder connections and
  checks private storage. A library access failure remains an error.
- The audio adapter selects PulseAudio or ALSA on Linux, Core Audio on macOS
  and WASAPI with DirectSound and WinMM fallbacks on Windows. Unix unlinks
  temporary rewind files immediately. Windows requests exclusive creation
  and deletion on close.
- The macOS storage path uses Application Support. Windows needs private
  directory and ownership checks, locking and safe handling of reparse
  points before enabling the library. On hosts without secure local storage,
  Gio keeps preferences in memory and exposes live playback, volume and
  rewind. Saving clips, recordings and schedules requires the library.
  Unsupported desktop controls stay hidden.

## Linux comparison

| One AMD Linux host | RC5 | Phase 5A |
| --- | ---: | ---: |
| AppImage bytes | 7,551,480 | 7,559,672 |
| Gio executable bytes | 17,885,160 | 17,897,576 |
| Compact RSS with full history | 116.63 MiB | 116.25 MiB |
| CPU, percent of one core | 2.68% | 2.58% |
| Oldest accessible audio | 1,799.93 s | 1,799.93 s |
| Disk ring bytes | 28,917,760 | 28,917,760 |
| Median resize including input delay | 129.0 ms | 128.5 ms |

The paired compact test used accelerated MP3 input, Btrfs and an isolated
Omarchy-themed Hyprland session. Sway captures matched pixel for pixel
in both views across 12 toggles per build. The resize measurement includes
120 ms of input delay. Treat the small CPU, RSS and timing differences as
run variation. Both images passed checksum verification. The development
package still imports glibc symbols through 2.34.

## Regression checks

- All 37 live stations decoded, replayed from cold disk history, exported
  non-silent Opus clips verified with independent libopus decoding and
  returned to live. No reconnects were logged during these short samples.
- Hyprland, GNOME and KDE each recovered from three forced stream endings
  over 120 samples. Plasma also passed hide and restore. The playback-only
  Linux build rendered audio and sought successfully under KWin.
- Injected disk corruption returned playback to within 0.1 s of live and
  allowed a subsequent five-second rewind in RAM. Three stop/start cycles
  released the cache across disk, inaccessible cache and disk again.
- The packaged recorder passed transient service, executable digest, socket
  cleanup, hidden-window MPRIS and Quickshell status checks. Recording
  status appeared and cleared with Gio closed. The lease expired as expected.
  Launcher install, upgrade from RC5, preference preservation, rollback,
  reinstall and removal passed in isolated directories.
- Root tests and vet passed, along with targeted race tests for the engine,
  recording, update state, CLI and desktop, including the portable build.
  The Linux library error test also verified that an occupied path survived.

These tests used silent output. Physical device changes, audible output and
suspend remain field checks. The [overnight data](phase4j.md) applies to RC5.

## Repeat the portability checks

From the repository root on Linux with the [Gio prerequisites](README.md)
and staged player dependencies, run

```sh
tools/desktop/check-platforms.sh
build/desktop/yakker-gio-portable
```

The portable build exercises the shared UI without Linux desktop services
or persistent recording storage. The script also compiles Go storage and
update packages and checks recorder tests, signals, rewind files and Gio
dependency selection for Windows and macOS on amd64 and arm64. It rejects
Linux D-Bus and theme parser dependencies in those GUI graphs.

Native linking and execution still require each platform's SDK, cgo codec
builds and hardware tests. Native media controls, dialogs, notifications,
background services and packaging remain work for the individual ports.
