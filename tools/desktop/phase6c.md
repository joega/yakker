# Phase 6C • Mac menu bar and background recording

For the current window lifecycle and memory checks, see [Phase 6D](phase6d.md).
The following describes the original single-process build.

The **Y** menu shows the current station and the number of active
recordings. Use it to hide or show Yakker, play or pause, change station,
stop playback, mute, or start and stop recording the selected station.
Stopping playback leaves recordings running. When playing saved audio,
the menu identifies the radio station the record button will capture.

## Closing the window

Closing during playback (including pause), an active recording, or with
an enabled schedule hides the app. An idle player normally exits on close.
Choose **Settings → Storage → Always close to menu bar** to keep it
running even when idle. You can also hide it with Command-H. Reopen the
window from the menu bar or Dock. Edits stay in the same window.

Choose **Quit Yakker** or press Command-Q to end the session. Quit
finalizes active audio and stops the scheduler. The Mac needs to be
awake with Yakker running for scheduled shows. This build installs no
login item or helper and does not wake a sleeping Mac.

## Media and alerts

While playing or paused, Yakker publishes the station or saved title to
Now Playing and handles play, pause, toggle, stop and station changes.
macOS decides which player owns the media keys. Yakker releases its
handlers when playback stops or the clip editor takes over.

In **Settings → Storage**, enable **Recording alerts** and allow the
macOS permission prompt. **Include starts** adds a banner when a capture
begins. Other alerts cover completed, partial, missed and failed recordings
and library errors. Check System Settings → Notifications and Focus if
alerts are suppressed. Existing installations stay opted out by default.

## Verification

The [native workflow](../../.github/workflows/desktop-native.yml) builds
and verifies each Mac architecture separately. See the [build guide](phase5i.md).
Tests exercise registered MediaPlayer handlers and construct native notification
requests without sending key presses, requesting permission or posting banners.

The [packaged benchmark](../ci/mac-background.py) serves a paced MP3 on
loopback and uses silent audio output. It closes the window, interrupts the
live stream after AppKit reports hiding, checks reconnection, starts and
stops a recording while hidden, validates the Opus file, restores the
window and exercises mute, pause, resume and Quit through AppKit.

Each MACMETRIC line reports median process RSS and CPU time as a percentage
of one logical core. Sampling uses BSD ps every half second after the first
second of each phase. The same process retains the Gio window and editors.
RSS includes shared pages and excludes separate system processes. Hosted
results are short smoke measurements. Compare phases on the same runner.

For a physical Mac check, use a real station, verify audible playback with
the window hidden, test the keyboard and headset controls, allow alerts,
schedule a short show and check its start and completion banners. Verify
Dock restore, sleep and wake, network changes and playback of the saved show.
