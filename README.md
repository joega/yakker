# Yakker 2.0 · Desktop beta

Yakker is a native radio player for **Linux, Windows and macOS**. Pause a live
broadcast, rewind a play you missed, or record a weekly show and pick up where
you left off. Choose from [37 sports, news and talk stations](stations.json)
across the US, Canada, the UK and Ireland, or add your own stream URL.

[Get the beta](#get-the-beta) · [Listening and recording](#listening-and-recording) · [Omarchy](#omarchy) · [Build and test](#build-and-test)

![Yakker playing and recording 98.5 The Sports Hub, with station favorites, a live waveform and the recording library](docs/desktop/player.png)

**New in Beta 2** — Yakker opens in the full player and remembers your last
view. Search stations with **Ctrl+F**, record another station while listening,
and rename saved clips. On Omarchy, the [optional bar widget](#omarchy) shares
playback and rewind with the desktop window.

## Get the beta

[Yakker 2.0 Beta 2](https://github.com/joega/yakker/releases/tag/v2.0.0-beta.2)
includes its own audio engine. You don't need to install mpv or FFmpeg.
The [Omarchy widget 1.11.3](https://github.com/joega/yakker/releases/tag/v1.11.3)
remains the stable release.

| Platform | Download | Start listening |
| --- | --- | --- |
| Linux x86-64 | [AppImage](https://github.com/joega/yakker/releases/download/v2.0.0-beta.2/Yakker-2.0.0-beta.2-linux-x86_64.AppImage) | Make the file executable and run it. |
| Windows x64 | [Windows ZIP](https://github.com/joega/yakker/releases/download/v2.0.0-beta.2/Yakker-2.0.0-beta.2-windows-x64.zip) | Extract the ZIP and open `Yakker.exe`. |
| Mac with Apple Silicon | [Mac arm64 ZIP](https://github.com/joega/yakker/releases/download/v2.0.0-beta.2/Yakker-2.0.0-beta.2-macos-arm64.zip) | Extract the ZIP and open `Yakker.app`. |
| Intel Mac | [Mac Intel ZIP](https://github.com/joega/yakker/releases/download/v2.0.0-beta.2/Yakker-2.0.0-beta.2-macos-amd64.zip) | Extract the ZIP and open `Yakker.app`. |

Compare your download with [SHA256SUMS](https://github.com/joega/yakker/releases/download/v2.0.0-beta.2/SHA256SUMS) before opening it. Use `sha256sum` on Linux, `shasum -a 256` on macOS or `Get-FileHash` in PowerShell followed by the downloaded filename.

Windows builds are unsigned. Mac builds are ad hoc signed and have no Apple
notarization. Your operating system may warn or block launch.

On Linux, run these commands from your download folder.

```sh
chmod +x Yakker-2.0.0-beta.2-linux-x86_64.AppImage
./Yakker-2.0.0-beta.2-linux-x86_64.AppImage
```

See the [AppImage guide](https://github.com/joega/yakker/blob/v2.0.0-beta.2/tools/desktop/README.md#linux-x86-64-appimage)
for launcher integration, running without FUSE and building from source.

## Listening and recording

**Adding a custom station?** Use an HTTP or HTTPS stream URL. The desktop
engine plays MP3 and ADTS AAC, including compatible HLS streams. Encrypted
HLS, byte ranges and streams with initialization maps are unsupported.
A station’s web page usually differs from its audio stream URL.

**Choose a station.** Select a row in **Stations** on the left and press **Play**.
In compact view, click the station name or logo to open the picker.
If you're already listening, choosing another station switches immediately.
Drag the waveform to revisit a moment, skip 30 seconds at a time, or choose
**Go live** to catch up. The player below is 14 seconds behind the broadcast.

![Compact player with a 29-second buffer and the playhead 14 seconds behind live](docs/desktop/compact.png)

Use **Ctrl+E** to switch between the full player and compact view.
Mark favorite stations with the heart, or filter by sport, news, city or country.
In **Settings → Listening**, choose 5, 15 or 30 minutes of rewind, or Live Only.
The default 30-minute buffer uses a temporary file on disk.

- **Record now or later.** Start a recording from the player or open **Schedule**
  for a one-time or weekly show. Add time before and after a broadcast so you
  don't miss the opening or overtime.
- **Resume a show.** Play across recovered recording parts, change speed from
  0.75× to 2× and bookmark moments to revisit. Opening a saved show clears
  the live rewind buffer.
- **Save a highlight.** Choose **Clip** during playback. Set the start and end
  on the waveform, preview the selection on a loop and save an Opus file.
  In **Clips**, use **Edit** to rename the library entry, **Show** to open
  its folder or **Remove** to forget it while keeping the exported file.

![Clip editor with a 30-second selection, zoomed waveform, fine adjustments and preview controls](docs/desktop/clip-editor.png)

### Recording with the window closed

Keep the computer awake and the recorder running when a show is due.
On Linux, a standalone window exits by default. A player started by the Omarchy widget keeps running. Choose **Keep if busy** or
**Always keep** in [background settings](https://github.com/joega/yakker/blob/v2.0.0-beta.2/tools/desktop/phase5h.md) and restart
once, or set up the [separate recorder](https://github.com/joega/yakker/blob/v2.0.0-beta.2/tools/desktop/README.md#recording-after-closing-the-window).
On Windows, use the [system tray](https://github.com/joega/yakker/blob/v2.0.0-beta.2/tools/desktop/phase5f.md). On Mac, use
[Close to menu bar](https://github.com/joega/yakker/blob/v2.0.0-beta.2/tools/desktop/phase6d.md) to keep the engine running.
Quitting the background player stops its local schedules.

## Omarchy

Beta 2 includes a [Quickshell widget](https://github.com/joega/yakker/blob/v2.0.0-beta.2/tools/desktop/README.md#optional-omarchy-quickshell-companion)
with the familiar 1.11 popup, station artwork, library and schedules. The
widget and the full desktop window share one Go player. You can close the
window and keep listening from the bar.

**Already using Beta 2 in the original bar slot?** Middle-click Yakker, then
choose **Check now → Update and restart** to get 1.11.3. Your beta selection
carries forward. The widget checks for new betas daily while opted in and
notifies you once per new release. Review the offer and confirm installation
before the AppImage downloads. **Disable beta** stops beta checks.

**Already using the stable widget?** Open **Settings → Listening → App updates**.
Choose **Check now** and **Update and restart** to get 1.11.3. Return to
**App updates** and choose **Enable beta → Check beta → Install Desktop beta**.
Confirm and optionally copy your listening settings. Close the panel to switch
the same icon to Desktop. **Middle-click Yakker** to reopen stable settings
and roll back. Existing separate installs keep their manual placement.
See [migration and rollback](docs/releases/1.11.3.md). The beta stays off by default.

**Install directly from the AppImage.** Use this route only for an independent
Desktop widget. If you opted in through the 1.11 widget, use its update or rollback
controls first. Replacing a managed copy directly can break rollback.

Finish recordings and quit any older Desktop
build. From the download folder, run the following commands.

```sh
chmod +x Yakker-2.0.0-beta.2-linux-x86_64.AppImage
./Yakker-2.0.0-beta.2-linux-x86_64.AppImage --appimage-extract-and-run -omarchy-widget install
```

Add **Yakker Desktop** in Omarchy bar settings. Left-click for the player,
right-click to pick a station, middle-click to rewind 30 seconds, or scroll
to change the volume. The monitor button opens the full desktop window.

Installing Beta 2 leaves your stable widget and bar layout in place. The two versions
have separate settings and schedules. [Review the migration steps](https://github.com/joega/yakker/blob/v2.0.0-beta.2/tools/desktop/omarchy/migration.md)
before importing a library. Imported schedules start paused, and both
versions can reference the same audio files. Schedule each show only once.

[Install or upgrade the 1.x widget](https://github.com/joega/yakker/blob/main/docs/omarchy.md#install-locally) ·
[Widget and terminal player guide](docs/omarchy.md) · [Troubleshooting](docs/omarchy.md#troubleshooting)

## Build and test

Read the [Phase 8A feature comparison and known issues](docs/desktop/phase-8a.md) before moving a recording library.

For the stable widget, [build from the 1.11.3 tag](docs/omarchy.md#from-source).
The root manifest on main belongs to the legacy code used to stage the Desktop widget.
The Desktop version is in [tools/desktop/VERSION](tools/desktop/VERSION).

See the [Beta 2 test guide](https://github.com/joega/yakker/blob/v2.0.0-beta.2/docs/desktop/beta-2.md) and [Omarchy test results](https://github.com/joega/yakker/blob/v2.0.0-beta.2/tools/desktop/omarchy/README.md).
Check out `v2.0.0-beta.2` to build the release from source. The desktop app uses Go and Gio. See the [desktop build guide](https://github.com/joega/yakker/blob/v2.0.0-beta.2/tools/desktop/README.md),
[audio engine and CLI](tools/go-player/README.md) and
[35-minute playback and recovery tests](https://github.com/joega/yakker/blob/v2.0.0-beta.2/tools/desktop/phase6f.md).
To [report a problem](https://github.com/joega/yakker/issues), include the
build version, operating system, station and steps to reproduce it.
Some broadcasts are subject to regional restrictions or sports blackouts.

## Privacy and licensing

No account or analytics. Playback and recording connect to the selected
broadcaster and its stream providers. Preferences, custom stations, clips
and recordings stay on your computer.

Yakker's code is [MIT licensed](LICENSE). Station logos and marks belong to
their owners and are excluded from the code license. See [artwork credits](assets/README.md).
Yakker is unaffiliated with the broadcasters.
