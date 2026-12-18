# Phase 5E • Windows tray resource use

For the smallest session, extract the unsigned ZIP and launch
`Yakker.exe -background` from a command prompt or add the argument to a
Windows shortcut. Use the tray menu to play the selected station, switch
stations, record or quit. Scheduled recordings can start without opening the
window. Choose Show or launch Yakker again to open the player. A failed tray
registration falls back to showing the window.

The [Windows controls and storage guide](phase5d.md) still applies. Keep
Windows awake, signed in and Yakker running for scheduled recordings.
Nothing registers at login. Quit stops the scheduler.

## What changed

- Direct tray startup defers creation of the Gio window, theme and graphics
  device until Show. The tray window can receive the library restore request.
  Playback, recorder ownership and media keys stay with the same process.
- After the first Show, hiding suspends periodic redraws and keeps the
  renderer available for restore. An experiment destroying and rebuilding
  the window reached 279 MiB on the next hide under Wine. Reusing it
  avoided that growth. This leaves a significant memory cost once the
  window has been opened.
- The hidden player skips periodic full library scans. The existing notice
  feed supplies station IDs for the tray menu. Playback checkpoints, sleep
  timer checks, recording alerts and capture continue.

## Measurements

| State | 5D RSS MiB | 5E RSS MiB | 5D CPU % | 5E CPU % |
| --- | ---: | ---: | ---: | ---: |
| Direct tray launch, idle | 247.80 | 49.59 | 4.51 | 0.29 |
| Direct tray launch, playback | 250.89 | 52.87 | 7.87 | 4.59 |
| Direct tray launch, scheduled capture | 250.88 | 52.96 | 5.35 | 0.83 |
| Playback after hiding the window | 251.80 | 253.16 | 8.18 | 6.18 |
| Manual capture after closing the window | 253.46 | 254.58 | 4.23 | 1.97 |
| Visible idle | 247.95 | 249.36 | 3.37 | 3.65 |
| Visible compact playback | 250.60 | 251.99 | 8.71 | 8.42 |

Direct tray startup saved about 198 MiB. After showing the window, memory
was within 1.5 MiB of the previous release. The ZIP grew by 592 bytes to
6,825,770 bytes and the executable grew by 3,072 bytes to 15,862,784 bytes.

The full Wine suite passed 146 top-level tests. Six skipped cases covered a
child-process helper, three separate packaged scenarios, the long rewind
soak and a live station check. The overlapping kit passed 26 checks including
the three packaged scenarios. Six hide/restore cycles kept the same stream
connection. Direct playback advanced 251,520 frames before hidden quit.
Manual and scheduled recordings reopened as playable. Linux Gio and recorder
race tests, vet, platform checks and archive checksum checks passed.

These are short Linux measurements of the Windows x64 player under Wine
11.23, Xvfb and software graphics. The numbers include Wine libraries mapped
into the player. They exclude the test driver and other processes. No
physical Windows machine or configured Windows VM was available. The Windows
working set and CPU cost on a hardware GPU remain unverified.

Both packaged builds ran the same test driver with a local 128 kb/s MP3
and silent audio output. RSS is the median of Linux process samples taken
every 150 ms during the middle 3.7 seconds of each four-second interval.
CPU uses changes in user plus system time relative to one logical core.
Treat small differences as noise. Wine underreports CPU through the Windows
API. The hardware test kit logs native process counters for Windows.

## Repeat the checks

Extract the matching test kit to a writable local directory on Windows.
Run `windows-qa.cmd` on an interactive desktop. It replaces
`windows-results.txt` in that folder. Check the lines containing
`working_set_mib`, `private_mib` and `cpu_one_core`. Use the same kit with
the previous release's executable in a separate copy for comparison.
Use `windows-qa.cmd audio` at low volume to include the audio device check.

On Linux, follow the [build prerequisites](phase5b.md), keep a copy of the
5D player ZIP and use an isolated Wine prefix with no other test players
running in the working directory.

```sh
tools/desktop/windows.sh test
tools/desktop/windows.sh package
tools/desktop/windows-qa.sh
export WINEPREFIX="$PWD/build/windows/qa-5e"
export WINEDLLOVERRIDES="mscoree,mshtml="
for phase in 5d 5e; do
  dir="build/windows/compare-$phase"
  unzip -oq build/windows/*phase${phase}-windows-x64.zip Yakker.exe -d "$dir"
  xvfb-run -a python3 -Bu tools/desktop/windows-tray-performance.py "$dir/Yakker.exe"
done
```
