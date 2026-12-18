# Phase 4D Linux test results • 2026-12-16

The x86-64 AppImage measured **7.62 MiB** and the stripped executable
**17.23 MiB**. All three Wayland sessions passed playback, rewind and
recovery. The biggest remaining question is memory during long sessions.

## Player cost

Two short runs per desktop used the same binary and paced local MP3.
Each value averages two process measurements. Idle, compact playback and
expanded playback after rewind used 3.5, 4 and 3 second sampling windows
at 5 Hz. The first Gio layout began 18–56 ms after launch with warm caches.
This timing excludes presentation to the screen.

| Session | Idle RSS (MiB) | Compact RSS (MiB) | Compact CPU | Expanded RSS (MiB) | Expanded CPU |
|---|---:|---:|---:|---:|---:|
| Hyprland 0.57.2 with Omarchy theme | 147 | 170 | 4.94% | 205 | 5.26% |
| GNOME Shell 51.1 | 144 | 169 | 4.33% | 202 | 5.10% |
| KDE Plasma 6.8.3 | 145 | 183 | 4.44% | 215 | 5.26% |

For a longer check, each expanded player handled three forced disconnects,
then paused, rewound five seconds and resumed via MPRIS. Each made exactly
four HTTP connections. Position advanced at every one-second sample after
resume. The table covers the final 20 samples out of 120 per desktop.

| Session | RSS (MiB) | PSS (MiB) | CPU | Peak sampled RSS (MiB) |
|---|---:|---:|---:|---:|
| Hyprland | 236.4 | 144.4 | 5.48% | 236.6 |
| GNOME Shell | 234.3 | 143.7 | 5.27% | 235.0 |
| KDE Plasma | 234.6 | 143.9 | 5.17% | 235.2 |

CPU is a percentage of one logical core calculated from process ticks.
RSS includes shared pages in full. PSS apportions them among processes.
Memory columns use medians except for the peak. The three longer sessions
ran concurrently, which affects PSS. The measurements exclude the compositor,
shell, separate recorder and audio server. Desktop tests used timed null
output. Small differences between desktops may be run-to-run variation.

In separate matched two-minute tests, limiting embedded logos to 256 px
reduced late RSS from 294 to 235 MiB on Hyprland, 284 to 233 on Mutter
and 277 to 235 on KWin. The before and after runs used standalone compositors
with the same stream. The first updated runs printed complete measurements
before a test script edit disrupted shell cleanup. The full desktop results
above use clean reruns with the final harness.

## Reliability coverage

- All 37 real stations passed short checks with the shared Go engine.
  Each rewound six seconds and exported a two-second Opus clip that decoded
  independently with a nonzero peak. None needed a reconnect during this
  sample. Each station was tested once, separately from the desktop matrix.
- Accelerated MP3 and AAC runs each fed an hour of audio into a 30-minute
  rewind buffer, recovered from EOF, exported audio from the oldest end
  and returned live. Engine-only peak RSS was 72.8 and 71.4 MiB respectively.
- Private PipeWire and WirePlumber tests exercised default output changes,
  device removal, process suspension and resumption, Pulse server restart
  and non-silent clips on both sides of recovery.
- The extracted-and-run AppImage passed hidden-workspace media controls
  under Sway. Quickshell loaded the companion with Omarchy shell components,
  observed station and recording state, paused, adjusted volume, requested
  rewind and resumed. A separate recorder kept writing after the window
  closed and finalized the Opus file. A transient systemd user unit passed
  socket, snapshot, executable digest and shutdown checks.
- Desktop and engine race tests passed. The package checksum, embedded
  companion files and launcher installation were checked.

## Scope and next checks

These were isolated virtual Wayland sessions on one Omarchy host. Hyprland
ran nested with Tokyo Night. GNOME Shell and Plasma ran with temporary
homes and no system bus. The login desktop and bar were left unchanged.
The companion's launcher and next-station clicks still need a manual pass.
Test real logins, desktop-specific file pickers, FUSE mounting, physical
audio devices, suspend and network roaming before distribution. Run an
overnight expanded and minimized player with a full buffer and populated
library to check memory growth, battery use and long-term recovery.

See the [reproduction commands](README.md#phase-4d-linux-checks) and
[measurements by run and station](phase4d.json).
