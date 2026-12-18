# Phase 5H • Visible Linux memory

The expanded station browser now draws its Favorites filter with the
same vector heart used for favorite stations. The button has a spoken
label of “Favorites” and keeps its existing size and independent toggle.

In a Go heap profile on the test host, expanding the player loaded
roughly 19 MiB of OpenType table buffers and CFF index data. The trigger
was the single Unicode star in the filter. Replacing only that character
with ASCII text in a diagnostic build lowered expanded playback RSS on
KWin from 129.38 to 110.74 MiB. The final icon treatment measured 110.99
MiB. System fonts and fallback for station names, metadata and user text
remain enabled. Savings depend on installed fonts and may disappear when
other text requires the same fallback font.

## Paired runs

Median process RSS in MiB from [graphics.py](graphics.py), comparing the
[Phase 5G](phase5g.md) Linux executable against the same sources with
only the filter change. These figures isolate the change from the new
tray and background settings. Each run played the same loopback MP3
through timed silent output in a private Wayland session. Four desktop
pairs ran concurrently. The KWin pair ran separately.

| Desktop | Compact 5G | Compact with icon | Expanded 5G | Expanded with icon | Expanded saving |
| --- | ---: | ---: | ---: | ---: | ---: |
| Hyprland with Omarchy theme | 106.73 | 107.83 | 131.83 | 112.92 | 18.91 |
| GNOME Shell | 105.92 | 106.07 | 128.67 | 110.54 | 18.13 |
| KDE Plasma | 106.30 | 106.21 | 129.60 | 110.71 | 18.89 |
| KWin | 106.21 | 106.30 | 129.38 | 110.99 | 18.39 |
| Sway with software rendering | 136.29 | 136.18 | 174.43 | 155.89 | 18.54 |

Four more sequential KWin runs, in baseline, icon, icon, baseline order,
measured 129.51, 110.80, 111.36 and 129.54 MiB expanded. CPU in those
three-second windows was 2.63%, 2.64%, 2.97% and 2.96% of one logical
core. The measurements support a memory saving with no clear CPU change.
The compact player starts without the browser, so initial compact memory
was essentially unchanged.

## Split owner and UI checks

- Two private Sway runs of [endurance.py](endurance.py) with
  `--seconds 75 --history disk --drop 25 --split` measured 193.0 → 174.6
  MiB summed RSS at 10.5 seconds with the window visible and 185.6 →
  167.7 MiB after reopening. Summed RSS double counts shared pages.
  Both builds reconnected twice, rewound and returned to live.
- [graphics-resize.py](graphics-resize.py) cycled between sizes twelve
  times per build. Both median resize times were 129 ms including 120 ms
  of simulated key delays. Compact image hashes matched. After the final
  collapse the player used 159.98 → 141.59 MiB.
- In a separate private Sway session, clicking Favorites changed the
  station list. A second click restored its original pixel hash.
- Gio race tests passed with a private D-Bus session.

For reproduction, use the private compositor commands in the
[graphics test notes](phase4h.md) with the same two-second 128 kb/s
MP3 fixture. The Linux x86-64 baseline was 18,234,536 bytes and the
isolated icon build was 18,246,824 bytes.
