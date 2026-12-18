# Yakker 2.0 · Desktop beta

Yakker is a native radio player for **Linux, Windows and macOS**. Pause a live
broadcast, rewind a play you missed, or record a weekly show and pick up where
you left off. Choose from [37 sports, news and talk stations](stations.json)
across the US, Canada, the UK and Ireland, or add your own stream URL.

[Get the beta](#get-the-beta) · [Listening and recording](#listening-and-recording) · [Omarchy](#omarchy) · [Build and test](#build-and-test)

![Yakker playing and recording 98.5 The Sports Hub, with station favorites, a live waveform and the recording library](docs/desktop/player.png)

**Testing the Beta 2 branch?** It opens in the full player and remembers your last view.
See [Beta 2 changes and test notes](docs/desktop/beta-2.md) and the
[optional 1.11 import guide](docs/desktop/migration.md). The public downloads below are Beta 1.

## Get the beta

[Yakker 2.0 Beta 1](https://github.com/joega/yakker/releases/tag/v2.0.0-beta.1)
includes its own audio engine. You don't need to install mpv or FFmpeg.
The [Omarchy widget 1.11.0](https://github.com/joega/yakker/releases/tag/v1.11.0)
remains the stable release.

| Platform | Download | Start listening |
| --- | --- | --- |
| Linux x86-64 | [AppImage](https://github.com/joega/yakker/releases/download/v2.0.0-beta.1/Yakker-2.0.0-beta.1-linux-x86_64.AppImage) | Make the file executable and run it. |
| Windows x64 | [Windows ZIP](https://github.com/joega/yakker/releases/download/v2.0.0-beta.1/Yakker-2.0.0-beta.1-windows-x64.zip) | Extract the ZIP and open `Yakker.exe`. |
| Mac with Apple Silicon | [Mac arm64 ZIP](https://github.com/joega/yakker/releases/download/v2.0.0-beta.1/Yakker-2.0.0-beta.1-macos-arm64.zip) | Extract the ZIP and open `Yakker.app`. |
| Intel Mac | [Mac Intel ZIP](https://github.com/joega/yakker/releases/download/v2.0.0-beta.1/Yakker-2.0.0-beta.1-macos-amd64.zip) | Extract the ZIP and open `Yakker.app`. |

Compare your download with [SHA256SUMS](https://github.com/joega/yakker/releases/download/v2.0.0-beta.1/SHA256SUMS) before opening it. Use `sha256sum` on Linux, `shasum -a 256` on macOS or `Get-FileHash` in PowerShell followed by the downloaded filename.

Windows builds are unsigned. Mac builds are ad hoc signed and have no Apple
notarization. Your operating system may warn or block launch.

On Linux, run these commands from your download folder.

```sh
chmod +x Yakker-2.0.0-beta.1-linux-x86_64.AppImage
./Yakker-2.0.0-beta.1-linux-x86_64.AppImage
```

See the [AppImage guide](tools/desktop/README.md#linux-x86-64-appimage)
for launcher integration, running without FUSE and building from source.

## Listening and recording

**Choose a station.** In Beta 1, click the four corners at the top right or
press **Ctrl+E**. Select a row in **Stations** on the left and press **Play**.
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

![Clip editor with a 30-second selection, zoomed waveform, fine adjustments and preview controls](docs/desktop/clip-editor.png)

### Recording with the window closed

Keep the computer awake and the recorder running when a show is due.
On Linux, closing the player exits by default. Choose **Keep if busy** or
**Always keep** in [background settings](tools/desktop/phase5h.md) and restart
once, or set up the [separate recorder](tools/desktop/README.md#recording-after-closing-the-window).
On Windows, use the [system tray](tools/desktop/phase5f.md). On Mac, use
[Close to menu bar](tools/desktop/phase6d.md) to keep the engine running.
Quitting the background player stops its local schedules.

## Omarchy

Yakker 2.0 follows your Omarchy colors as you change themes. The optional
[Quickshell companion](tools/desktop/README.md#optional-omarchy-quickshell-companion)
puts playback controls and recording status in the Quattro bar, even with
the window closed. **Phase 7 development builds** include the familiar
1.11 popup, station picker, clips, library and schedules. The public Beta 1
download still has the smaller companion.

**Already using the original widget?** You can keep it installed alongside
the beta. The two players have separate settings, libraries and schedules.
Schedule each show in only one player to avoid duplicate recordings.
See [switching from 1.11](tools/desktop/omarchy/migration.md) and the
[proposed in-app upgrade](tools/desktop/omarchy/bridge/README.md). The upgrade
has only been rehearsed locally.

[Install or upgrade the 1.x widget](https://github.com/joega/yakker/blob/main/docs/omarchy.md#install-locally) ·
[Widget and terminal player guide](docs/omarchy.md) · [Troubleshooting](docs/omarchy.md#troubleshooting)

## Build and test

The desktop app uses Go and Gio. See the [desktop build guide](tools/desktop/README.md),
[audio engine and CLI](tools/go-player/README.md) and
[35-minute playback and recovery tests](tools/desktop/phase6f.md).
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
