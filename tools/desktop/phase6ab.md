# Phase 6A/6B • macOS player and recording library

Use the [native build instructions](phase5i.md) to pick the Intel or
Apple Silicon ZIP. These development builds use ad hoc signatures and
have no Apple notarization.

## Using the Mac build

- Choose a station and press Play. Relaunching restores the station,
  volume, mute and theme and leaves playback stopped. Favorites, custom
  stations, rewind length and recording duration also persist.
- Open the expanded player to record now or schedule one-time and
  weekly shows. **Keep Yakker running and the Mac awake for schedules.**
  From [Phase 6C](phase6c.md), closing the window during playback or with
  recordings or schedules keeps Yakker in the menu bar.
  [Phase 6D](phase6d.md) releases the window process. Quit finalizes
  captured audio. Reopening during an unfinished scheduled
  broadcast can capture the remainder as a linked part. Time spent
  offline cannot be recovered.
- In the library, resume a show, change playback speed or jump to a
  bookmark. Playback can advance into a recovered part automatically.
  Select a range from rewind or a saved show to export an Opus clip.
- Use the Mac folder chooser in Settings to change the recording
  destination. File panels support clip export, locating missing clips
  and JSON backups. Use Finder reveal to locate saved audio.

The default library is `~/Library/Application Support/yakker-go/`.
It contains `desktop.json` for preferences, `recordings.json` for the
library index and schedules, and `audio/` for recordings and clips by
default. Back up audio separately from metadata. Each user has a
separate library. No background service is installed.

## Native checks

[Mac CI](../ci/desktop-macos.sh) builds, signs, extracts and verifies
each architecture separately. It runs the desktop suite under the Go
race detector and requires explicit passes for the Mac
settings, panel, recording, scheduling and playback tests. It opens
and cancels AppKit panels in a subprocess. The packaged app uses a
temporary home with Unicode paths, a local MP3 stream and silent output.
The test changes stations, expands the player, rewinds and invokes the
Quit menu while recording. It then reloads the preferences and decodes
audio from the interrupted recording. A second launch exercises ordinary
window close.

The desktop tests interrupt a weekly capture while a one-time recording
continues, restart the scheduler and check all four linked audio parts.
They also export live and saved clips, reopen the library and verify
playback, resume positions, bookmarks and source links.

Before release, check audible playback, device switching, sleep and wake,
Finder selection and actual file choices on personal Macs. The automated
checks use a synthetic stream and cannot establish speaker quality,
provider availability or behavior under macOS privacy prompts.
