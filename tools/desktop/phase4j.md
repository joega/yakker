# Phase 4J • Linux stabilization, December 17–18, 2026

RC5 is the recommended Linux candidate for wider beta testing. RC4 could
stall on a readable but damaged rewind page. RC5 detects corruption before
decoding and resumes at live audio, rebuilding rewind in RAM. The Linux
x86-64 AppImage remains 7,551,480 bytes. No release was published.

## Overnight results

Three private Sway sessions ran concurrently on the same AMD Linux host.
RC4 ran from 8:04 PM to 4:04 AM Eastern. RC5 ran from 8:06 PM to 4:06 AM.
All three players passed the final progress checks, restored and exited
cleanly. See [measurements, executable hashes and per-seek results](phase4j.json).

| Eight real hours per player | RC4 RAM | RC4 disk | RC5 disk |
|---|---:|---:|---:|
| Forced EOFs recovered | 31/31 | 31/31 | 31/31 |
| Ten-second rewinds | 8/8 | 8/8 | 8/8 |
| Oldest audio and return to live | 8/8 | 8/8 | 8/8 |
| Mean CPU, percent of one logical core | 2.29 | 2.29 | 2.29 |
| Median RSS after fill, MiB | 225.5 | 198.6 | 204.4 |
| Median PSS after fill, MiB | 161.3 | 134.4 | 146.7 |
| Peak sampled RSS, MiB | 226.8 | 203.6 | 205.8 |
| Observed descriptors after fill | 17 | 18 | 18 |

The same-build comparison saved 26.9 MiB RSS with disk rewind. The RC5
hourly medians settled at 204.4 MiB for the final four hours. This exceeds
the 150 MiB expanded goal in this environment. These are expanded players
hidden on another workspace for most of the test. Short visible Hyprland
benchmarks use a different compositor and workload. RSS counts shared
libraries and excludes unmapped filesystem cache. Median calculations use
minute samples from 2,100 to 28,780 seconds to omit initial fill and restore.

The players used verified extracted AppImages, paced loopback MP3 and
timed silent output. Each connection ended after about 15 minutes. Every
30 minutes the test checked position, rendered progress and return to
live. Rendered time includes repeats after seeks. This was separate from
the live station checks and does not establish physical listening quality.

Both disk players held one unlinked Btrfs file capped at 28,917,760 bytes.
Minute observations verified the same inode and advancing modification
time, including after wrap. The RC4 observer exited cleanly after 479
samples. The independent RC5 observer returned status 143 after 480
samples, ending its observations 52 seconds before player completion.
The reason for the signal is unknown. Its samples have no missing minutes.
The RC5 player harness continued checking file size through the last frame
report and exited with status zero. Both packages also passed a separate
[three-session check](rewind-lifecycle.py) for descriptor cleanup, RAM
fallback when the cache was blocked and disk use after it became available.

## Other release checks

- [Live stations](../go-player/phase4j-stations.md) passed 37/37 on both
  engines with evening retries and 37/37 on RC5 without retries in the
  early morning. One RC4 WBZ-AM timeout remains unexplained. A Sportsnet
  source sample contained silence. A broadcast blackout is unconfirmed.
- [Engine stress and damage tests](../go-player/engine/disk-soak.md)
  compared 12 disk revolutions per build against RAM with 180 full
  two-minute snapshots per run. The packaged RC5 one-bit fault test
  verified live recovery and a fresh rewind in RAM.
- [RC4 integration](phase4j-integration.md) and [RC5 integration](phase4j-rc5-integration.md)
  cover Omarchy-themed Hyprland, GNOME, Plasma, media controls, Quickshell,
  background recording, launcher upgrades and rollback. The desktop,
  staged CLI, engine and recording packages passed race tests. Desktop,
  CLI and engine vet passed. Recorder ownership rollback used RC4 as the
  previous controller and a disposable bus.
- Mounted FUSE startup, audible playback, actual suspend, physical device
  hotplug and a broader Intel/NVIDIA and distribution matrix remain for
  field testing. Only RC4 sent silence to physical USB output.

Use the [candidate test instructions](README.md#linux-candidate-upgrades)
with separate cache directories for each build and backend. The [station
audit](../go-player/README.md#live-disk-rewind-check) uses real streams.
