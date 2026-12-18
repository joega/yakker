# Yakker 2.0 Beta 2 test guide

[Download Beta 2](https://github.com/joega/yakker/releases/tag/v2.0.0-beta.2)
or try the [Omarchy widget](../../tools/desktop/README.md#optional-omarchy-quickshell-companion).
The [Beta 1 audit](../desktop-parity.md) records the original gaps against the stable 1.11.0 widget.

## Try the player

- **Start in full view.** Click **Compact player** to shrink the player. Click **Full player** or press Ctrl+E to switch back. The next launch uses your last choice, station, volume, mute and theme. A cold launch leaves playback stopped. Rewind audio is temporary.
- **Find a station.** Click the compact station name or logo, or press Ctrl+F. Try searching for `Boston United States`. Press Down to enter the results, use the arrows to browse, F to favorite and Enter to select. Favorites appear first. If stopped, press Play. Changing stations during live playback clears the current rewind history.
- **Record B while listening to A.** Choose **Record…**, select B on the left, enter a title and duration, then start. A keeps playing at the same position. Check **Recordings → Details** for timing, file actions and gaps between parts. **Schedule** shows readiness, next capture and missed attempts.
- **Edit a saved clip.** Choose **Clips → Edit**, change the library title and save. The exported filename stays the same. **Find moved file** verifies the original audio at a new location. **Show** opens the file manager. **Remove** asks for confirmation and keeps the original export. A separate Beta 1 login recorder needs **Settings → Storage → Update recorder** when idle.
- **Move from the widget.** [Review the import guide](migration.md) before importing stations or a recording index. Back up audio separately. Imported schedules start paused, and both libraries can reference the same audio files.

![Beta 2 Clips list with Play, Edit, Show and Remove on a renamed clip from the local test stream](beta-2-clips.png)

## Release checks

[Native release builds](https://github.com/joega/yakker/actions/runs/50405135646) cover Windows x64 and both Mac architectures. The 8.25 MiB Linux AppImage includes the [full Omarchy widget](../../tools/desktop/omarchy/README.md). On the affected laptop, try switching workspaces while audio plays and returning to the same stream. Close the window, reopen it from the bar and check that rewind remains available.

## Earlier Beta 2 candidate checks

[Standalone desktop tests](https://github.com/joega/yakker/actions/runs/50397323673) build Windows x64 and macOS for Apple Silicon and Intel on GitHub-hosted machines. [Linux checks](https://github.com/joega/yakker/actions/runs/50396962899) cover the legacy player, upgrade paths and recording recovery. The [native widget checks](https://github.com/joega/yakker/actions/runs/50396962917) exercise the existing Omarchy UI. The Windows package is unsigned and the Mac apps are ad hoc signed without notarization.

All three native jobs passed. The desktop suites reported 47 passing tests on each Mac architecture and 48 on Windows. The separate Windows shell run passed player, scheduled tray and tray-only tests. Native ZIPs passed checksum, archive integrity and executable architecture checks after download. These were hosted tests, without overnight endurance or physical device testing.

## Earlier Linux candidate verification

The 7.47 MiB x86-64 AppImage was extracted and compared with the built player. The launcher install and removal checks used temporary storage. The player used a local, paced MP3 fixture and timed silent output. These checks do not verify physical speakers.

| Check | Observed result |
|---|---|
| Fresh launch and restart | Full view, keyboard selection of WEEI, volume change, compact restart and clickable station header passed. |
| Background playback | Exit, Keep if busy and Always keep saved correctly. Paused playback survived closing and reopening. |
| Clips | Export from rewind, rename and confirmed removal preserved the audio byte for byte. A private file manager received the correct escaped location from Show. |
| Recording | A separate station recorded while the live playhead remained paused behind live. The library, recovered parts, clips and schedule tests passed. |
| Omarchy companion | Playback and volume controls, recording after the GUI closed, capture completion and stale recording indicators passed. In a separate Hyprland test, two forced GUI exits and relaunches used one stream connection throughout. |
| Resize | Twelve switches between views returned identical idle renders for each size. |
| Recovery | The player recovered from three forced stream disconnects under nested Hyprland, KWin, Mutter, GNOME Shell and KDE Plasma. Hyprland also accepted keyboard pause and resume after the workspace returned. |

### Hidden workspace warning

The reported laptop kept playing audio while Hyprland marked the window unresponsive. Returning to the workspace cleared the warning. Beta 2 negotiates xdg-shell v6 where available, skips rendering when the compositor reports a suspended surface and resumes on the next active configuration. The desktop loop continues handling media controls.

In isolated nested Hyprland, both Beta 1 and Beta 2 answered all compositor pings across three switches with normal Mesa settings and three with forced vertical sync. A separate 95-second Hyprland run answered all 66 pings, including those while hidden. The laptop warning did not reproduce. This is a tested precaution. Confirmation on the affected GPU and compositor is still needed. If it recurs, note the GPU, Hyprland version, time away, player view and whether sound and media keys still work. A local report is available in **Settings → Support**.

### Repeat the checks

Run from the repository root with the [desktop build dependencies and private compositor harness](../../tools/desktop/README.md#phase-4d-linux-checks). The UI checks need Sway, swaymsg, wtype and the two-second MP3 fixture staged by the player build. Hyprland uses a private KWin parent.

```sh
tools/desktop/appimage.sh
test -f build/go-player/tone.mp3 || cp tools/ci/tone.mp3 build/go-player/tone.mp3
exe=build/desktop/yakker-gio
tools/desktop/compositor.sh sway python3 tools/desktop/linux-background.py "$exe"
tools/desktop/compositor.sh sway python3 tools/desktop/graphics-resize.py "$exe"
YAKKER_HIDE=1 tools/desktop/compositor.sh hyprland python3 tools/desktop/stability.py "$exe" tools/ci/tone.mp3 95
YAKKER_TEST_COMPANION=1 APPIMAGE_EXTRACT_AND_RUN=1 tools/desktop/smoke.sh build/desktop/Yakker-x86_64.AppImage
```
