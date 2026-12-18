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
