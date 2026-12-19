# Phase 8C · Desktop usability and parity

This is development work for Beta 3. The public Desktop download is still Beta 2. The original Omarchy widget remains on 1.11.3.

See the [player guide](../../tools/desktop/README.md#changes-since-the-published-beta-2) for controls, the [Phase 8A audit](phase-8a.md) for the starting point and [Phase 8B](phase-8b.md) for the seven correctness fixes.

## Listening

Both the desktop window and Quickshell can interrupt reconnect backoff. Retry keeps the existing player, rewind and timer. Messages distinguish HTTP failures, unsupported audio and unsupported HLS without echoing private URLs. A loopback test serves unsupported data followed by AAC and checks recovery before the automatic retry.

Both clients apply replay changes on the next tune. A paused cursor displaced by the rolling window now triggers an expiry notice until resume, seek or Go live. Tests cover disk and memory history. A clean-profile screen check caught the active duration displaying zero. The first tune now receives the displayed 30-minute default even before a preferences file exists.

The waveform has keyboard focus, a visible focus boundary and position descriptions. Truncated titles show more text on focus or hover. The header keeps transport controls available while editing schedules, inspecting recordings or using Settings. The clip editor retains its own playback controls.

## Recordings and installation

- The desktop recording-status filter matches any recovered part while keeping the entire show available. A partial recording and its continuation keep their original part numbers.
- Settings and the widget compare the running Linux login recorder with the player. A mismatch offers a manual update at idle. An active capture or scheduler hold defers the action. An explicit choice matters because the player could be an older build after rollback.
- Both clients warn that deleting a shared audio file affects the other library. Import instructions cover duplicate schedules. Standalone users can open the official releases page from Settings.
- The direct AppImage installer checks for a managed 1.11 rollback receipt under the shared install lock. Active, pending or unreadable receipts prevent replacement. Managed users should update or roll back from the original widget.

## Verification

The original seven audit probes pass unchanged. The root checks, player and engine race tests, Linux Gio race suite, staged widget tests and portable platform checks exercise separate modules. The Linux AppImage was checked for extraction, upgrade and rollback at a stable path, widget installation, protected receipt handling, and launcher removal.

| Linux environment | Exercise |
|---|---|
| Omarchy on nested Hyprland and on Sway | Start a recording, open the window, switch workspaces, kill Quickshell, close the window and reconnect the widget. The same recording grew and was playable after stopping. |
| GNOME and KDE Plasma | Play a paced local MP3 for 75 seconds through three deliberate disconnects. Both sessions made exactly four connections, then continued advancing. |
| Private D-Bus | Verify tray, portal and login recorder replacement. The scheduled hidden player refuses to quit mid-capture. |
| Quickshell fixture | Change replay while paused, preserve the cursor, show an unsupported stream error, retry with R and clear the warning on recovery. |

These are isolated sessions using test audio and silent output. Loading the 37-station catalog does not establish public stream availability. Physical speaker routing, laptop suspend, screen readers and release-channel delivery remain field checks. No release version, update pin or stable channel changed.
