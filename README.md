# Yakker 2.0 · Desktop beta

Yakker is a native radio player for **Linux, Windows and macOS**. Pause a live
broadcast, rewind a play you missed, or record a weekly show and pick up where
you left off. Choose from [37 sports, news and talk stations](stations.json)
across the US, Canada, the UK and Ireland, or add your own stream URL.

[Get the beta](#get-the-beta) · [Listening and recording](#listening-and-recording) · [Omarchy](#omarchy) · [Build and test](#build-and-test)

![Yakker playing and recording 98.5 The Sports Hub, with station favorites, a live waveform and the recording library](docs/desktop/player.png)

## Get the beta

The desktop player includes its own audio engine. You don't need to install
mpv or FFmpeg. The [stable 1.x release](https://github.com/joega/yakker/releases/latest)
is the original Omarchy widget.

| Platform | How to start |
| --- | --- |
| Linux x86-64 | [Build the AppImage](tools/desktop/README.md#linux-x86-64-appimage) for Omarchy, GNOME or KDE. Run it directly or [add it to your launcher](tools/desktop/README.md#linux-x86-64-appimage). |
| Windows x64 | Download `Yakker-windows-x64`, extract the player ZIP and run `Yakker.exe`. |
| Mac with Apple Silicon | Download `Yakker-macos-apple-silicon`, extract the app ZIP and open `Yakker.app`. |
| Intel Mac | Download `Yakker-macos-intel`, extract the app ZIP and open `Yakker.app`. |

**Windows and Mac downloads** are available for seven days per build.
Sign in to GitHub, open the [tested beta build](https://github.com/joega/yakker/actions/runs/50364893057)
or a newer successful [Standalone desktop run](https://github.com/joega/yakker/actions/workflows/desktop-native.yml),
and scroll to **Artifacts**. Extract the outer archive and
[verify the inner ZIP](tools/desktop/phase5i.md) before opening it.
Windows builds are unsigned. Mac builds are ad hoc signed and have no Apple notarization.
If the artifacts have expired, follow the [native build instructions](tools/desktop/phase5i.md).

## Listening and recording

**Keep the compact player beside your work.** Select a station and press Play.
Drag the waveform to revisit a moment, skip 30 seconds at a time, or choose
**Go live** to catch up. The player below is 14 seconds behind the broadcast.

![Compact player with a 29-second buffer and the playhead 14 seconds behind live](docs/desktop/compact.png)

Use the expand button or **Ctrl+E** to open the station browser and library.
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
the window closed.

**Already using the original widget?** You can keep it installed alongside
the beta. The two players have separate settings, libraries and schedules.
Schedule each show in only one player to avoid duplicate recordings.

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
