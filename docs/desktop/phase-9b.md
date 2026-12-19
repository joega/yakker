# Phase 9B · Replay, quick save and live bookmarks

Development build for 2.1. The published 2.0 packages predate these controls.

![Compact player with two bookmarks and the replay controls](phase-9b-compact.png)

With a station playing, use the row under the waveform or focus the
[Omarchy Listen popup](../../tools/desktop/omarchy/README.md#phase-9b-live-controls).
Shortcuts apply inside the player or popup. No desktop-wide keybindings are required.

| Shortcut | What happens |
| --- | --- |
| Ctrl+1 | Replay 10 seconds |
| Ctrl+2 | Replay 30 seconds |
| Ctrl+3 | Replay 60 seconds |
| Ctrl+S | Save up to the last 30 seconds to Clips |
| Ctrl+B | Bookmark the current position |
| Ctrl+J | Play from the most recently added live bookmark |

All six actions use your listening position. For example, if you replay
a goal and pause at the end of the call, **Save 30s** captures the audio
up to that pause. It leaves the playhead in place. Replay and bookmark
jumps resume playback, including from pause. Replay stops at the oldest
available audio if less than the requested interval remains.

Quick save needs at least half a second of history. It writes a timestamped
Opus file in your configured recording folder and reports the saved length.
Only one quick save can run at a time. For a different length or boundaries,
open **Clip**. Live controls require rewind history. In Live Only mode,
pausing starts temporary history and **Go live** discards it.

![Full player with Jump and Remove actions for two live bookmarks](phase-9b-bookmarks.png)

Select the amber count to open **Bookmarks**. From there, use **Jump** or
**Remove**. In the popup, use the arrows to choose a mark and select its
time to play it. The playback process shares the latest 32 marks between
the window and the popup. They survive closing the window or restarting
Quickshell while that process keeps playing. Marks expire as their audio
leaves rewind history. Switching stations or quitting the player clears
them. Use a clip for audio you want to keep. Saved recording bookmarks
continue to persist separately.

## Verification

- In isolated Sway, WBZ-FM played live, saved a 30-second clip and supported
  adding two marks, replaying, switching to compact, jumping and removing a
  mark. Holding Ctrl+B or Ctrl+S produced one action each in a separate
  keyboard test. Station search retained keyboard focus.
- Desktop race suite on Linux passed 108 tests. A subsequent targeted race
  run also verified cleanup of expired bookmark controls. Engine race tests
  passed 38 tests. The opt-in six-hour disk soak and station audit were
  skipped. The [37-station baseline](phase-9a-stations.md) is from Phase 9A.
- Nine Windows tests passed under Wine, including GUI transport, tray, live
  controls, replay, bookmark expiry and quick save. Native Windows and
  macOS checks remain outstanding.
- Both staging tests passed. The final AppImage installed in a private
  Hyprland session. After a forced Quickshell restart and GUI close, the
  widget found the same recording and bookmark, jumped, saved a playable
  5.03-second clip, removed the mark, replayed and stopped the recording.
  The completion notification included the Yakker artwork.

## Linux playback comparison

Two short runs per executable in isolated Sway, ordered 2.0, 9B, 9B, 2.0.
The [comparison script](../../tools/desktop/compare.py) used a timed local
128 kb/s MP3, silent output and fresh profiles. Values average the two
per-run RSS medians and CPU percentages of one core.

| Playback | 2.0 RSS | 9B RSS | 2.0 CPU | 9B CPU |
| --- | ---: | ---: | ---: | ---: |
| Compact | 124.4 MiB | 121.8 MiB | 2.84% | 2.96% |
| Expanded | 140.6 MiB | 136.5 MiB | 4.27% | 4.93% |

The first 2.0 sample used about 10 MiB more expanded memory than its
repeat. Memory differences fall inside that spread. Expanded CPU was
higher in both 9B runs. Recheck it over longer intervals before release.
These samples cover ordinary playback without saving or adding marks.
The AppImage grew from 8,497,656 to 8,776,184 bytes since 2.0, including
the intervening Phase 9A changes.
