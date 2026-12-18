# Mac background playback

Yakker ships as one app. The menu bar runs the audio engine, rewind
buffer, recording library, scheduler, media keys and recording alerts.
A second copy of the executable renders the Gio window. The processes
use inherited pipes. Only the menu bar process opens the library for writing.

## Closing and reopening

- **Close to menu bar** in the Y menu releases the window process. Use
  **Show Yakker** to create a new window attached to the running player.
  The stream and rewind history stay with the menu bar.
- Closing the window normally keeps Yakker running if playback is active
  or paused, a recording is running, or a schedule is enabled. Choose
  **Settings → Storage → Always close to menu bar** to stay open when idle.
- **Command-H** hides the existing window and keeps its memory and edits.
  Closing a window with a clip or schedule editor open asks before discarding
  edits. Save other unfinished forms before closing.
- **Quit Yakker** in the menu bar or **Command-Q** in the window ends the
  session and finalizes recordings. Keep the Mac awake and Yakker running
  for schedules. There is no login service.
- If the window crashes, select **Show Yakker**. If the menu bar owner
  dies, the control pipe closes and the orphaned window exits.

See [recording alerts and Now Playing](phase6c.md#media-and-alerts) and
[Mac storage and playback](phase6ab.md).

## Measuring the change

Run the [native Mac workflow](phase5i.md) on each architecture. The
[benchmark](../ci/mac-background.py) uses a local MP3 stream, timed silent
output and an isolated library. It checks process identities, counts the
stream requests, interrupts the connection after window exit, records in
the background, restores the window and kills only that verified test GUI.
It then checks a third window, advancing playback, a single retained Opus
file, menu controls and Quit with no GUI attached.

MACMETRIC uses BSD ps to sum resident memory and CPU time across the
owner and its child. Each row is a short sample after the first second of
a phase. CPU is a percentage of one logical core. Visible RSS can count
shared pages twice. MACFOOTPRINT samples the owner's Mach physical footprint
at the end of a phase. That is a different measure from resident memory.

The [Phase 5F Windows comparison](phase5f.md) used Wine on Linux. Native
Windows runners also log working set and private bytes. Compare each
platform with its own baseline. Hardware audio, a full rewind buffer,
sleep and long-running battery use need separate measurements.

## Results on hosted macOS 15 runners

The [single-process baseline](https://github.com/joega/yakker/actions/runs/50345613381)
and [split build](https://github.com/joega/yakker/actions/runs/50354665052)
used the same local radio fixture. These are separate runner sessions.
The visible and background playback samples have no recording in progress.
The background recording sample also includes live playback.

| Mac | State | Previous RSS (MiB) | Split RSS (MiB) | Split CPU (one core) |
| --- | --- | ---: | ---: | ---: |
| Apple Silicon | Visible | 133.62 | 171.66 | 4.15% |
| Apple Silicon | Background playback | 134.40 | 43.48 | 2.45% |
| Apple Silicon | Background recording | 135.16 | 44.34 | 3.12% |
| Intel | Visible | 105.05 | 130.72 | 6.54% |
| Intel | Background playback | 105.29 | 31.91 | 3.39% |
| Intel | Background recording | 106.12 | 33.02 | 8.49% |

Closing the window reduced background playback RSS by 68% on Apple Silicon
and 70% on Intel compared with the previous app. Visible summed RSS grew
by 38.04 and 25.67 MiB respectively. The Mac kernel charged the background
owner 16.50 MiB on Apple Silicon and 12.24 MiB on Intel during playback.
The same workflow measured 23.13 MiB working set and 51.17 MiB private
memory on native Windows during tray playback. These counters differ in
how they account for shared and committed memory.

Both Macs reconnected after 1.01 seconds. The test reopened the window
from the menu after a forced GUI crash in 0.61 seconds on Apple Silicon
and 0.51 seconds on Intel. Each run produced one manually stopped Opus
recording spanning the crash (31.25 and 31.14 seconds, respectively).
The library labels an early manual stop as partial. Each run used three
connections in total, covering initial playback, reconnect and recording.
