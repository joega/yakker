# Visible window memory

Phase 6E keeps the Phase 6D window sizes, graphics backend, separate
background owner where enabled, waveform and 30-minute rewind. The
[reference](https://github.com/joega/yakker/commit/117f5971d017c329bedc176389d14e2138c927a5)
and candidate (`de52b11`) used the same MP3 fixture and timed silent output.

## What changed

- Windows now start with Go Regular and Go Bold. This changes letterforms
  and text widths. It also avoids scanning and parsing installed fonts on
  the common path. The first character missing from either face enables
  Gio system fallback for the rest of that window's lifetime. This can
  add latency and memory on first use. Coverage depends on installed fonts.
  The distribution includes the Bigelow & Holmes notice.
- At up to 2× scale, 42 dp list rows cache artwork up to 96 pixels on the
  longest edge. The player retains the full staged image for the current
  station. Higher density lists keep the original resolution. Across all
  37 stations the thumbnail pixels alone take about 0.98 MiB, down from
  4.77 MiB. This excludes the player, encoded assets and GPU textures.
- The Linux executable grew from 18,304,264 to 18,665,896 bytes. The
  AppImage is 7,793,144 bytes. Its extraction, launcher install and removal,
  desktop metadata and Omarchy companion checks passed.

## Linux

The [graphics test](graphics.py) runs each desktop in a private session.
We ran 6D, 6E, 6E, 6D in order on each, with the five sessions in parallel.
Each entry averages two per-run medians in MiB of player RSS. The last
column is the average percentage of one logical CPU during expanded playback.
All 20 launches advanced through playback, expansion and rewind.

| Desktop | Compact 6D → 6E | Expanded 6D → 6E | Expanded CPU 6D → 6E |
|---|---:|---:|---:|
| Hyprland with Omarchy theme | 107.13 → 99.28 | 113.10 → 104.63 | 2.64 → 2.81 |
| GNOME Shell | 106.34 → 98.95 | 110.38 → 102.05 | 2.64 → 2.64 |
| KDE Plasma | 107.17 → 98.92 | 110.61 → 102.41 | 2.48 → 2.48 |
| KWin | 107.28 → 99.12 | 111.22 → 102.55 | 2.63 → 2.81 |
| Sway, software rendering | 137.33 → 129.18 | 156.45 → 145.18 | 5.59 → 4.61 |

Compact CPU ranged from 2.10–2.46% on 6D and 1.98–2.47% on 6E.
A KWin run mapped about 32 MiB of LLVM and 18 MiB of graphics libraries
in both builds. RSS includes shared code. The short sampling intervals
and concurrent sessions limit the precision of CPU comparisons.

A separate private Sway check toggled Favorites twice and matched the
initial list pixels on return. Typing Boston filtered to four stations.
Adding Japanese text rendered both characters and returned zero matches.
The extra system font cost is real, so the table describes the built-in
station list and ordinary playback.

The [resize test](graphics-resize.py) on Sway cycled 12 times per build.
Each size returned the same idle pixel hash within its build. The median
was 129 ms in both, including 120 ms of key delays. The first mapped
window appeared at 588 ms on 6D and 454 ms on 6E in this pair.

### With 30 minutes of rewind

Four concurrent KWin sessions each ran the [accelerated history test](graphics-history.py)
twice with the same per-session cache, first empty and then warm.
The test filled the ring, waited for real-time playback, sought live,
rewound ten seconds and measured for ten seconds. It then verified
playback at the oldest available point and a return to live. All eight
runs kept a 28,917,760-byte disk ring and reached at least 1,799.9 seconds
back. This is an accelerated fill test, not an endurance measurement.

| Cache and window | RSS MiB 6D → 6E | CPU % 6D → 6E |
|---|---:|---:|
| Cold compact | 113.44 → 105.04 | 2.58 → 2.58 |
| Cold expanded | 118.89 → 109.57 | 2.48 → 2.68 |
| Warm compact | 111.69 → 100.75 | 2.48 → 2.38 |
| Warm expanded | 118.74 → 106.33 | 2.58 → 2.48 |

A separate cold pair for each size gave 115.76 → 105.38 MiB compact
and 124.63 → 110.72 MiB expanded. See [reproduction steps](phase4i.md#reproduction).
The Phase 6E binary still exceeded 100 MiB compact with a full ring.
