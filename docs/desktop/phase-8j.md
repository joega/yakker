# Phase 8J · Desktop notifications and player polish

Development preview after RC1. The 1.11.4 widget and published RC1 packages are unchanged.

## Recording alerts

![Three recording alerts with the Yakker waveform](phase-8j-notifications.png)

Omarchy's notification component at 150% scale, using sample events in an isolated session.
The desktop recorder now shows the station and, when available, the saved audio duration.
A manual stop reads **Recording saved**. A recovered part has its own start and save
messages so its duration can't be mistaken for the whole show. Partial captures and
failures keep their reason. Quiet mode and the option to announce starts still apply.

- Linux sends the waveform pixels with each alert, even when running an AppImage
  without a launcher installed. The tray uses the same artwork.
- Windows requests the waveform from the executable's tray icon and respects quiet hours.
- macOS uses the application bundle icon. The package includes standard and Retina sizes.

## Player and settings

Unavailable seek controls dim, and long compact player titles leave room for the
station picker. In Settings, **Updates** has a visible button. The page highlights
the action appropriate to the current state. Installation still requires user action.

![Settings with a simulated update available](phase-8j-updates.png)

The RC2 offer above is simulated test data.

## Verification

- The Linux race suite passed 99 Gio tests. In private Sway sessions we checked
  navigation, recording, clip editing, and closing and reopening during playback.
- We checked Omarchy alerts at 100%, 150% and 200%. The recovery test restarts
  Quickshell while the player window is closed and a recording is running.
  It checks for a decoded image, station and duration after saving.
- GNOME Shell 51.1 and Plasma 6.8.3 accepted the test messages over D-Bus.
  Windows tray tests also ran under Wine. Only the Omarchy banners received a
  visual review. Check final banner layout and notification permissions on
  interactive Windows and macOS desktops before stable.
- [Native builds and distribution](https://github.com/joega/yakker/actions/runs/50510918630)
  passed on Linux, Windows, Intel Mac and Apple Silicon at `8c0b77d`.
  The Windows runner exercised the real tray shell. Both Mac archives included
  the declared icon and all ten sizes and scales. The downloaded AppImage
  passed the Quickshell recovery check under isolated Hyprland.
- [Linux checks](https://github.com/joega/yakker/actions/runs/50510920334) and
  [native UI checks](https://github.com/joega/yakker/actions/runs/50510920345)
  passed on the same revision.

### Download size

GitHub-built test packages compared with the published RC1 assets. All four
checksums matched the assembled test distribution. These builds retain the
RC1 version string for testing.

| Package | RC1 bytes | Phase 8J bytes | Change |
| --- | ---: | ---: | ---: |
| Linux AppImage | 8,489,464 | 8,497,656 | +8,192 |
| Windows x64 ZIP | 6,990,442 | 6,996,402 | +5,960 |
| macOS Intel ZIP | 7,034,625 | 7,100,083 | +65,458 |
| macOS Apple Silicon ZIP | 6,424,821 | 6,487,960 | +63,139 |
