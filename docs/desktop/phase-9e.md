# Phase 9E · Recording from rewind

These controls are in the 2.1 development build. The published 2.0 downloads are unchanged.

## Save what you heard or keep recording

Suppose you pause three minutes behind live after hearing a goal. **Save 30s**
captures the call up to your pause. **Record now → 5 min** includes the last
five minutes through live, including the three minutes you have yet to hear.
If you select a 15-minute recording, you get up to 20 minutes in total.
Neither action moves playback.

![Record now with a live bookmark selected](phase-9e-record.png)

- Choose **Now**, **5 min**, **10 min**, **15 min**, **All** or a live
  bookmark. The form shows how much rewind is available for this station.
  A different station can start a regular recording.
- **Ctrl+B** adds a live bookmark. **Ctrl+J** resumes at the latest one.
  Under **Bookmarks**, use **Rename**, **Save clip** or **Record from here**.
  Marks inside the included history are copied at recording start and saved
  with offsets relative to the recording when it finishes. Renaming or
  removing a live mark later leaves the copy alone.
- The newest 32 live marks last until their audio rolls out, you change
  stations or the playback owner exits. A countdown shows time left in
  rewind. An expired start is rejected. **Live only** requires a pause
  to start temporary rewind. **Go live** discards that temporary history.
- The [Omarchy popup](../../tools/desktop/omarchy/README.md#live-controls)
  shares the same playback owner. Closing its window or restarting
  Quickshell leaves the owner's recording and live marks in place.

![Quick save choices in the compact player](phase-9e-save.png)

| Action | Range |
| --- | --- |
| Ctrl+S | Last 30 seconds by default. Set 1–1800 seconds in Settings → Listening. |
| Ctrl+Shift+S | Last 60 seconds |
| Arrow beside Save | 15, 30, 60, all heard or a one-off duration |
| Save clip from a bookmark | From the mark through the playhead |
| I then O | Select a live range and open the editor to preview or adjust it. Escape clears a pending start. |

Quick saves use at least half a second and at most the available audio
before the playhead. The manual editor still works with up to two minutes.
Longer exports stream directly to an Opus file in the recording folder.

## Compatibility

Update the Linux background recorder in **Settings → Storage** when idle
before using these features. A service that lacks the streaming protocol
cannot accept a rewind recording. No station URL or destination file is
chosen by the popup.

**Before downgrading to 2.0**, remove entries longer than two minutes or
larger than 8 MiB from Clips in the development build. Remove keeps the
audio files. The 2.0 reader rejects a clip and bookmark index containing
those entries. Recording metadata is stored separately. Keep a 2.0
metadata backup before trying long exports.

## Capture and recovery

The playback owner registers for future frames at the same boundary used
to freeze rewind. It copies compressed packets in batches, spilling larger
ranges to a private temporary file. The encoder drains the prefix and then
the unmuted live stream. Stop seals incoming audio and drains pending frames.
The Linux login recorder receives framed stereo audio on an authenticated
local socket after accepting the job.

A retune closes the original source. The recorder finalizes that part and
uses the existing retry policy for the **original** station. This can leave
a gap while reconnecting. A slow encoder has a bounded 90-second live queue.
Overflow fails the part explicitly and allows recovery. The same-stream
handoff itself requires no second network request.

## Verification

The Linux desktop race suite passed 116 tests. A separate retune test
confirmed a playable four-second prefix and a playable linked part from the
original station. The engine and recording race suites passed. Tests used
generated audio and a local MP3 server.

The packaged AppImage on private Sway and nested Hyprland retained the
same recording through a workspace switch, window close and Quickshell
restart. Both runs saved a 13.3-second recording with the named mark at
zero, a roughly 10.6-second clip from the mark and a 2.04-second quick save.

The optional **fullrewind** Go test tag enables **TestRetroFullBuffer** in
the staged Gio desktop module. An accelerated Linux run accepted 30 minutes
of history in 16.6 ms. Concurrent export and recording produced a playable
1,800-second clip (27,320,071 bytes) and 1,801-second recording (5,826,061
bytes) in 15.7 seconds after acceptance. The fixture was a generated tone.
The fixture exercised processing speed. It did not run in real time.

### Native builds

[GitHub Actions run 50527881038](https://github.com/joega/yakker/actions/runs/50527881038)
tested the application at `0c3ea7e`. All four build jobs and the distribution
job passed. The downloaded desktop logs contained all 12 required live-control
passes per target, including a decoded prefix and tail, reopening the saved
bookmarks, a 123-second clip, selection limits and stale station rejection.

| Hosted runner | Top-level desktop test passes |
| --- | ---: |
| Linux x86-64 | 116 |
| Windows x64 | 93 |
| macOS Intel | 92 |
| macOS Apple Silicon | 92 |

The separate Windows shell run also passed player, scheduled tray and
tray-only tests. The clip reopening helper runs inside the live player
test. The optional Windows endurance run was off. Distribution assembled
all four packages with checksums and exercised the channel and tamper
checks. It did not publish a release.

Later commits add tests and documentation only. The additional retune,
full-buffer and packaged shell restart checks ran locally on Linux.
Hosted tests do not establish physical sound-device or keyboard behavior
on Windows or Mac hardware.
