# Yakker

Yakker is a native radio player for **Linux, Windows and macOS**. Pause a live
broadcast, rewind a play you missed, or record a weekly show and pick up where
you left off. Choose from [37 sports, news and talk stations](stations.json)
across the US, Canada, the UK and Ireland, or add your own stream URL.

[Download](#download) · [Try 2.1 Beta 1](#try-21-beta-1) · [Listening and recording](#listening-and-recording) · [Omarchy](#omarchy) · [Build and test](#build-and-test)

![Yakker 2.1 Beta 1 playing 98.5 The Sports Hub with two live bookmarks and replay controls](docs/desktop/beta-2.1-player.png)

**2.0.1 is stable.** The player and recording screenshots show the new live controls in [2.1 Beta 1](#try-21-beta-1).

**Already using Yakker on Omarchy?** [Upgrade from the bar](#omarchy) to keep
your current widget slot and the option to roll back.

## Download

[Yakker 2.0.1](https://github.com/joega/yakker/releases/tag/v2.0.1)
includes its own audio engine. You don't need to install mpv or FFmpeg.
[Read the release notes](docs/desktop/2.0.1.md).

| Platform | Stable 2.0.1 | 2.1 Beta 1 | Start listening |
| --- | --- | --- | --- |
| Linux x86-64 | [AppImage](https://github.com/joega/yakker/releases/download/v2.0.1/Yakker-2.0.1-linux-x86_64.AppImage) | [AppImage](https://github.com/joega/yakker/releases/download/v2.1.0-beta.1/Yakker-2.1.0-beta.1-linux-x86_64.AppImage) | Make the file executable and run it. |
| Windows x64 | [Windows ZIP](https://github.com/joega/yakker/releases/download/v2.0.1/Yakker-2.0.1-windows-x64.zip) | [Windows ZIP](https://github.com/joega/yakker/releases/download/v2.1.0-beta.1/Yakker-2.1.0-beta.1-windows-x64.zip) | Extract the ZIP and open `Yakker.exe`. |
| Mac with Apple Silicon | [Mac arm64 ZIP](https://github.com/joega/yakker/releases/download/v2.0.1/Yakker-2.0.1-macos-arm64.zip) | [Mac arm64 ZIP](https://github.com/joega/yakker/releases/download/v2.1.0-beta.1/Yakker-2.1.0-beta.1-macos-arm64.zip) | Extract the ZIP and open `Yakker.app`. |
| Intel Mac | [Mac Intel ZIP](https://github.com/joega/yakker/releases/download/v2.0.1/Yakker-2.0.1-macos-amd64.zip) | [Mac Intel ZIP](https://github.com/joega/yakker/releases/download/v2.1.0-beta.1/Yakker-2.1.0-beta.1-macos-amd64.zip) | Extract the ZIP and open `Yakker.app`. |

[Beta 1 release](https://github.com/joega/yakker/releases/tag/v2.1.0-beta.1) · [Beta 1 checksums](https://github.com/joega/yakker/releases/download/v2.1.0-beta.1/SHA256SUMS) · [Beta 1 upgrade instructions](#try-21-beta-1)

**Coming from standalone 2.0.0?** Install 2.0.1 once from the table above.
Finish recordings, quit Yakker completely and keep your old copy. In 2.0.1,
open **Settings → Updates → Check now**. New stable installs default to
**Stable** with manual checks. Existing choices carry over.

On Linux, **Install → Confirm install** replaces a writable official AppImage
and keeps a backup beside it. Quit and reopen the same launcher. If the login
recorder version differs, use **Settings → Storage → Update recorder** when idle.
On Windows and Mac, choose **Download** to verify the ZIP and show it in
Downloads. Quit Yakker before extracting and replacing the old copy.

Compare your stable download with [SHA256SUMS](https://github.com/joega/yakker/releases/download/v2.0.1/SHA256SUMS) before opening it. Use `sha256sum` on Linux, `shasum -a 256` on macOS or `Get-FileHash` in PowerShell followed by the downloaded filename.

Windows builds are unsigned. Mac builds are ad hoc signed and have no Apple
notarization. Your operating system may warn or block launch.

For stable on Linux, run these commands from your download folder.

```sh
chmod +x Yakker-2.0.1-linux-x86_64.AppImage
./Yakker-2.0.1-linux-x86_64.AppImage
```

See the [AppImage guide](https://github.com/joega/yakker/blob/v2.0.1/tools/desktop/README.md#linux-x86-64-appimage)
for launcher integration, running without FUSE and building from source.

## Try 2.1 Beta 1

**Missed the start of an interview?** In **New recording**, add the last 5, 10 or 15 minutes, all available rewind or everything since a bookmark. A 15-minute recording with five minutes of history saves up to 20 minutes. You can keep listening where you were.

| While listening | Shortcut |
| --- | --- |
| Replay 10, 30 or 60 seconds | **Ctrl+1**, **Ctrl+2**, **Ctrl+3** |
| Save the last 30 seconds you heard, or a full minute | **Ctrl+S**, **Ctrl+Shift+S** |
| Bookmark a moment, then jump back to it | **Ctrl+B**, **Ctrl+J** |
| Mark the start and end of a clip for editing | **I**, then **O** |

![Beta 1 recording from a live bookmark with a 60-minute duration selected](docs/desktop/beta-2.1-record.png)

Quick saves end at your listening position. Recordings include audio up to live and continue from there. Live bookmarks expire as the audio leaves rewind, when you change stations or when the player shuts down. The [Omarchy popup](tools/desktop/omarchy/README.md#live-controls) shares the same marks and replay controls.

**From standalone 2.0.1**, select **Settings → Updates → Preview → Check now**.
Choose **Install** on Linux or **Download** for the verified package.
[Managed Omarchy users can opt in from the bar](#omarchy).

![Yakker 2.0.1 offering Beta 1 on the Preview channel](docs/desktop/phase-9h-preview.png)

**Returning to stable?** Choosing Stable changes future offers. To switch
immediately, quit completely and reopen 2.0.1. It reads longer Beta 1 clips.
Only the original 2.0.0 needs [extra steps for long clips](docs/desktop/2.0.1.md#return-to-stable).

## Listening and recording

**Adding a custom station?** Use an HTTP or HTTPS stream URL. The desktop
engine plays MP3 and ADTS AAC, including compatible HLS streams. Encrypted
HLS, byte ranges and streams with initialization maps are unsupported.
A station’s web page usually differs from its audio stream URL.

**Choose a station.** Select a row in **Stations** on the left and press **Play**.
In compact view, click the station name or logo to open the picker.
If you're already listening, choosing another station switches immediately.
Drag the waveform to revisit a moment, skip 30 seconds at a time, or choose
**Go live** to catch up. The player below is 20 seconds behind the broadcast.

![Beta 1 compact player with two bookmarks and the playhead 20 seconds behind live](docs/desktop/beta-2.1-compact.png)

Choose **Compact** or **Full player**, or press **Ctrl+E** to switch views.
Yakker remembers your last view. In compact mode **…** reveals extra controls.
Mark favorite stations with the heart, or filter by sport, news, city or country.
In **Settings → Listening**, choose 5, 15 or 30 minutes of rewind, or Live Only.
The default 30-minute buffer uses a temporary file on disk. Changes apply
the next time you tune in. If paused audio expires, Yakker shows a notice
and resumes from the oldest audio still available.

- **Record now or later.** Start a recording from the player or open **Schedule**
  for a one-time or weekly show. Select weekdays, weekends, daily or individual
  days, then review the next capture and padding before saving. Open
  **Details** for the time remaining or your saved playback position.
- **Resume a show.** Play across recovered recording parts, change speed from
  0.75× to 2× and bookmark moments to revisit. Opening a saved show clears
  the live rewind buffer.
- **Save a highlight.** Choose **Clip** during playback. Drag the start and end
  handles on the waveform, preview the selection on a loop and save an Opus file.
  In **Clips**, use **Edit** to rename the library entry, **Show** to open
  its folder or **Remove** to forget it while keeping the exported file.

![Clip editor with a 30-second selection, zoomed waveform, fine adjustments and preview controls](docs/desktop/clip-editor.png)

### Recording with the window closed

Keep the computer awake and the recorder running when a show is due.
On Linux, a standalone window exits by default. A player started by the Omarchy widget keeps running. Choose **Keep if busy** or
**Always keep** in [background settings](https://github.com/joega/yakker/blob/v2.0.1/tools/desktop/phase5h.md) and restart
once, or set up the [separate recorder](https://github.com/joega/yakker/blob/v2.0.1/tools/desktop/README.md#recording-after-closing-the-window).
On Windows, use the [system tray](https://github.com/joega/yakker/blob/v2.0.1/tools/desktop/phase5f.md). On Mac, use
[Close to menu bar](https://github.com/joega/yakker/blob/v2.0.1/tools/desktop/phase6d.md) to keep the engine running.
Quitting the background player stops its local schedules.

## Omarchy

Yakker includes a [Quickshell widget](https://github.com/joega/yakker/blob/v2.0.1/tools/desktop/README.md#optional-omarchy-quickshell-companion)
with the familiar 1.11 popup, station artwork, library and schedules. The
widget and the full desktop window share one Go player. You can close the
window and keep listening from the bar.

**Upgrade from the bar on Linux x86-64**

1. Finish recordings, stop playback and close the full player. Open **Settings →
   Listening → App updates** in the original widget, or middle-click a managed
   Desktop icon.
2. If the original widget is older than **1.11.5**, select **Check now →
   Update and restart**. Reopen **App updates**. If the update is unavailable,
   use the [1.11.5 widget archive](docs/omarchy.md#compiled-download).
3. Select **Enable checks** if needed. Keep **Stable** for 2.0.1 or choose
   **Use Preview** for Beta 1. Select **Check Desktop**, then **Install Desktop**
   for a first install or **Update Desktop** for an existing copy. Confirm the version.
   Choose whether to copy listening settings. Close the panel to switch the bar icon.
4. Click the bar icon and then the monitor icon to open the full player.

**Roll back to the original widget.** Pause Desktop schedules, finish recordings,
stop playback and close the full player. Middle-click Yakker and confirm
**Roll back Desktop**. The original bar widget returns and both libraries stay
in place. Check schedules before resuming them to avoid duplicate recordings.

The [1.11.5 widget](https://github.com/joega/yakker/releases/tag/v1.11.5)
remains available on x86-64 and ARM64. Desktop is opt-in. **Disable checks**
keeps your installed player. [More about managed updates](docs/releases/1.11.5.md).

**Install directly from the AppImage.** Use this route only for an independent
Desktop widget. If you opted in through the 1.11 widget, use its update or rollback
controls first. Yakker blocks direct replacement of a managed copy to protect rollback.

Finish recordings and quit any older Desktop
build. From the download folder, run the following commands.

```sh
chmod +x Yakker-2.0.1-linux-x86_64.AppImage
./Yakker-2.0.1-linux-x86_64.AppImage --appimage-extract-and-run -omarchy-widget install
```

Add **Yakker Desktop** in Omarchy bar settings. Left-click for the player,
right-click to pick a station, middle-click to rewind 30 seconds, or scroll
to change the volume. The monitor button opens the full desktop window.

Installing directly leaves your stable widget and bar layout in place. The two versions
have separate settings and schedules. [Review the migration steps](https://github.com/joega/yakker/blob/v2.0.1/tools/desktop/omarchy/migration.md)
before importing a library. Imported schedules start paused, and both
versions can reference the same audio files. Schedule each show only once.

[Install or upgrade the 1.x widget](https://github.com/joega/yakker/blob/main/docs/omarchy.md#install-locally) ·
[Widget and terminal player guide](docs/omarchy.md) · [Troubleshooting](docs/omarchy.md#troubleshooting)

## Build and test

See the [recording migration guide](tools/desktop/omarchy/migration.md) before moving a library.

For the stable widget, [build from the 1.11.5 tag](docs/omarchy.md#from-source).
The root manifest on main belongs to the legacy code used to stage the Desktop widget.
The Desktop version is in [tools/desktop/VERSION](tools/desktop/VERSION).

See the [2.0 guide](https://github.com/joega/yakker/blob/v2.0.1/docs/desktop/2.0.1.md) and [Omarchy test results](https://github.com/joega/yakker/blob/v2.0.1/tools/desktop/omarchy/README.md).
Check out `v2.0.1` to build the release from source. The desktop app uses Go and Gio. See the [desktop build guide](https://github.com/joega/yakker/blob/v2.0.1/tools/desktop/README.md),
[audio engine and CLI](tools/go-player/README.md) and
[35-minute playback and recovery tests](https://github.com/joega/yakker/blob/v2.0.1/tools/desktop/phase6f.md).
To [report a problem](https://github.com/joega/yakker/issues), include the
build version, operating system, station and steps to reproduce it.
Some broadcasts are subject to regional restrictions or sports blackouts.

## Privacy and licensing

No account or analytics. Playback and recording connect to the selected
broadcaster and its stream providers. Preferences, custom stations, clips
and recordings stay on your computer. Standalone update checks contact GitHub
only when requested or enabled.

Yakker's code is [MIT licensed](LICENSE). Station logos and marks belong to
their owners and are excluded from the code license. See [artwork credits](assets/README.md).
Yakker is unaffiliated with the broadcasters.
