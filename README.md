# Yakker

Listen live, rewind a missed play, or schedule a show and pick up where you
left off. Yakker is a native radio player for **Linux, Windows and macOS**,
with a dedicated **Omarchy / Quattro bar widget**.

Browse 37 sports, news and talk stations across the US, Canada, UK and
Ireland, or add your own streams. Save a highlight as an Opus clip, bookmark
a moment in a recording, and change playback speed when catching up.

## Choose your player

| Player | Where it runs | Get started |
| --- | --- | --- |
| **Omarchy widget · stable 1.11.0** | Omarchy / Quattro on Linux amd64 and arm64 | [Download the stable release](https://github.com/joega/yakker/releases/latest) · [Install or upgrade](#install-locally) |
| **Yakker 2.0 · desktop beta** | Linux x86-64, Windows x64, Intel and Apple Silicon Macs | [Get a desktop build](#yakker-20-desktop-beta) |
| **Terminal player** | Linux with mpv | [Run the TUI or command-line player](#terminal-player) |

**Already using Yakker on Omarchy?** Keep your current installation. The
desktop beta has its own settings, library and schedules. You can run both
side by side. Schedule each show in just one player to avoid duplicate recordings.

## Yakker 2.0 desktop beta

Switch between a compact player and an expanded station browser, recording
library and clip editor. The standalone Go engine handles decoding, up to
30 minutes of disk-backed rewind and recording recovery. You don't need to
install mpv or FFmpeg for this player.

- **Linux** — [Build the AppImage](https://github.com/joega/yakker/tree/main/tools/desktop#linux-x86-64-appimage)
  for Omarchy, GNOME or KDE. Choose how playback behaves when you close the
  window. Omarchy users can add the [optional Quickshell companion](https://github.com/joega/yakker/tree/main/tools/desktop#optional-omarchy-quickshell-companion).
- **Windows** — Download `Yakker-windows-x64`, extract the player ZIP and run
  `Yakker.exe`. The [system tray](https://github.com/joega/yakker/blob/main/tools/desktop/phase5f.md)
  keeps playback and recordings running with the window closed.
- **macOS** — Choose `Yakker-macos-apple-silicon` or `Yakker-macos-intel`.
  Extract `Yakker.app` and use the [menu bar](https://github.com/joega/yakker/blob/main/tools/desktop/phase6c.md)
  for playback, recording and window controls. Recording alerts are opt-in.

**Windows and Mac downloads** are test artifacts. Sign in to GitHub, open a
successful **main** run under [Standalone desktop](https://github.com/joega/yakker/actions/workflows/desktop-native.yml)
and scroll to **Artifacts**. Extract the downloaded archive and
[verify the ZIP checksum](https://github.com/joega/yakker/blob/main/tools/desktop/phase5i.md)
before opening it. Artifacts expire after seven days. Windows builds are
unsigned and Mac builds are ad hoc signed without notarization.

[Desktop build guide](https://github.com/joega/yakker/tree/main/tools/desktop) ·
[Standalone engine and CLI](https://github.com/joega/yakker/tree/main/tools/go-player)

## Omarchy widget

The stable widget lives in the Quattro bar and follows your Omarchy theme.
The screenshots, installation steps and reference below cover the widget
and its Linux terminal tools.

[Install](#install-locally) · [Updates](#app-updates) · [Listen](#listen) · [Recordings](#scheduled-recordings) · [Stations](#stations) · [Terminal player](#terminal-player) · [Troubleshooting](#troubleshooting)

<table>
  <thead>
    <tr>
      <th>Live radio</th>
      <th>Pause and rewind</th>
      <th>Recording library</th>
    </tr>
  </thead>
  <tbody>
    <tr>
      <td valign="top" align="center"><a href="docs/yakker-popup.png?v=1.8.0"><img src="docs/yakker-popup.png?v=1.8.0" alt="Focus player with full station title, on-demand favorites, prominent Play/Pause, and compact volume controls" width="240"></a></td>
      <td valign="top" align="center"><a href="docs/yakker-dvr.png?v=1.8.0"><img src="docs/yakker-dvr.png?v=1.8.0" alt="Paused radio with 15 minutes of history, a seek timeline, and Go live" width="240"></a></td>
      <td valign="top" align="center"><a href="docs/yakker-recordings.png?v=1.8.0"><img src="docs/yakker-recordings.png?v=1.8.0" alt="Grouped recovered shows with part counts, Resume actions, and persistent playback controls" width="240"></a></td>
    </tr>
  </tbody>
</table>

<table>
  <thead>
    <tr>
      <th>Station picker</th>
      <th>Upcoming recordings</th>
      <th>Listening settings</th>
    </tr>
  </thead>
  <tbody>
    <tr>
      <td valign="top" align="center"><a href="docs/yakker-stations.png?v=1.8.0"><img src="docs/yakker-stations.png?v=1.8.0" alt="Sports and News category filters with search and Favorites in the station picker" width="240"></a></td>
      <td valign="top" align="center"><a href="docs/yakker-schedules.png?v=1.8.0"><img src="docs/yakker-schedules.png?v=1.8.0" alt="Upcoming shows with padded capture windows and paused schedules grouped below" width="240"></a></td>
      <td valign="top" align="center"><a href="docs/yakker-settings.png?v=1.8.0"><img src="docs/yakker-settings.png?v=1.8.0" alt="Tabbed settings with Listening, Storage, Alerts, and Stations sections" width="240"></a></td>
    </tr>
  </tbody>
</table>

_Select an image to enlarge it. Screenshots use illustrative data and a mix of
Sports and News stations; Yakker follows your active Omarchy theme._

### Widget highlights in 1.11.0

Create Opus clips from the live rewind buffer or a saved recording. Start with
the last 30 seconds, refine the cut on a zoomed waveform, and preview each edge.
Find saved clips in **Library → Clips**, jump to their source recordings, or
use **Locate file…** to reconnect a moved clip after verifying its audio.
Named bookmarks save places you want to revisit in a recording. See the
[v1.11.0 release notes](docs/releases/1.11.0.md).

<details>
<summary>Earlier widget releases</summary>

### Also in 1.10.0

**Settings → Storage → Recording metadata** now offers automatic backups,
private exports, and a restore preview. Restore keeps newer indexed recordings,
preserves the current index, and pauses restored schedules for review. Native UI,
recording recovery, and upgrade recovery now have broader automated coverage.
See the [v1.10.0 release notes](docs/releases/1.10.0.md).

### Also in 1.9.4

Escape works from Library and Schedules header controls after returning from
Settings, while preserving the saved view and scroll position. The isolated
acceptance suite now kills a real updater after file replacement and verifies
recovery on relaunch, backup preservation and retained user data. See the
[v1.9.4 release notes](docs/releases/1.9.4.md).

### Also in 1.9.3

Repeated requests to show app updates now keep Settings open, select Listening,
and focus the update controls. `make acceptance` exercises a real older updater
and current controllers through an isolated upgrade, startup retention and failed
startup rollback. See the [v1.9.3 release notes](docs/releases/1.9.3.md) and
[acceptance guide](tools/upgrade-acceptance.md).

### Also in 1.9.2

Backup retention now runs when the newly installed version starts, including
upgrades performed by the older 1.9.0 updater. Cleanup waits for the matching
controller to be ready and the update worker to finish. See the
[v1.9.2 release notes](docs/releases/1.9.2.md).

### Also in 1.9.1

App updates now show recording holds before downloading, including captures
starting within three minutes with pre-roll. **Settings → Storage → Plugin
backups** shows backup count, storage use and space available for cleanup.
Successful installs and updates keep the two newest verified backups; unfinished
recovery and locally changed backups are preserved. See the
[v1.9.1 release notes](docs/releases/1.9.1.md).

### Also in 1.9

**Settings → Listening → App updates** adds daily checks and verified updates
with a compact control row. Downloads start only when you choose **Update and
restart**; active listening and recordings are protected, and failed startup
restores the previous plugin. Install this release manually once to enable
future in-app updates. See the [v1.9.0 release notes](docs/releases/1.9.0.md).

### Also in 1.8.1

Omarchy 4.6 compatibility checks uncovered a schedule-editor focus race. Save
now keeps focus and stays visible above the playback controls after a resize.
See the [v1.8.1 release notes](docs/releases/1.8.1.md) for validation details.

### Also in 1.8

Recovered recording parts now share one expandable library entry, with Resume
opening the right part. The station picker adds **All / Sports / News** and
13 curated news/public-radio stations; Favorites stays inside the picker.
See the [v1.8.0 release notes](docs/releases/1.8.0.md) for the full changes and
upgrade details.

</details>

## Install locally

### Requirements

- **Desktop widget:** Omarchy / Quattro with its native `qs.Ui` controls, plus mpv.
  Tested with Omarchy 4.6.0, Quickshell 0.3.2, Qt 6.12.1, and mpv 0.42.
- **Recording:** FFmpeg with `libopus`, and ffprobe; tested with FFmpeg 9.1.
- **Source builds:** Go 1.26+ and Make. Compiled downloads need neither.
- **Terminal playback:** Linux, mpv, and working audio; Omarchy and Qt are optional.

### Compiled download

Get the matching Linux amd64 or arm64 archive and its checksum from
[Releases](https://github.com/joega/yakker/releases/latest). For example:

```sh
sha256sum -c yakker-1.11.0-linux-amd64.tar.gz.sha256
tar -xzf yakker-1.11.0-linux-amd64.tar.gz
cd yakker
./yakker install
```

Keep the extracted folder together: the executables use its catalogue and assets.
ARM64 is cross-built; playback on physical ARM64 hardware remains unverified.

### From source

```sh
git clone https://github.com/joega/yakker.git
cd yakker
make build
./yakker install
```

The installer validates and copies the widget to
`~/.config/omarchy/plugins/io.github.joega.yakker`, then enables it beside the
center island. Existing widgets keep their position and preferences. Keep your
checkout or extracted folder at a stable path and reinstall from that same path;
the installer refuses a different source or directly edited installed files.
Previous plugin files are retained in `~/.config/omarchy/plugin-backups/`, with
the retention policy described below.

### Upgrading

Finish active recordings, stop listening, and **back up the recording index**
while idle: `~/.local/share/yakker/recordings.json`, or
`$XDG_DATA_HOME/yakker/recordings.json` when configured. Rebuild source checkouts
with `make build` and rerun `./yakker install`. The installer reports when a
shell restart is required. When prompted, run:

```sh
omarchy restart shell
```

Backup cleanup resumes after the restarted shell loads the installed build.

Schedules, recordings, custom stations, and preferences survive upgrades. Once
v1.8 saves new playback bookmarks, **v1.7.0 cannot read that index**; padding fields
are also incompatible with v1.6.0. Keep the index backup with the previous plugin
for rollback. Plugin backups contain code, not recording metadata.
Restoring an older index hides recordings added since that backup.

## App updates

Open **Settings → Listening → App updates** to see the installed version, check
for a release, or choose **Update and restart**. The bar tooltip also announces
an available update. Stop listening before updating because updates restart the
Omarchy shell. Shell-owned recordings hold updates while a capture is active or
due within three minutes, including pre-roll. The helper checks before
downloading and reserves an idle window before replacing files. The update
controls show the reason while a hold applies.

With [background recording](#background-recording) running, compatible widget
updates and rollbacks leave the recorder and its captures running. The updater
checks both versions against the installed service's recording protocol before
activation. To restore an incompatible version, finish any active recordings
and disable background recording first.

After a compatible update, Yakker refreshes the background recorder in an idle
window. Active captures, pending recovery, and captures due within three minutes
keep the refresh pending. **Settings → Storage → Background recording** shows
its progress. Clip Library and bookmark changes become available when it finishes.

Daily checks are on by default while the widget runs. Turn **Daily checks**
off in the same section to check only when asked. Checks read the official GitHub
release API and the repository's `packaging/release-lock.json`; downloads start
only when you choose to update. Automatic checks stay quiet offline and retain
the last useful notice. All monitors share one saved daily deadline.

The separate update helper verifies the repository pin, archive size and SHA-256,
source revision, platform, and the complete runtime inventory before replacing
anything. Updates use an atomic directory exchange, retain the previous plugin,
and roll back if the new controller cannot start. Reopening the widget recovers
an interrupted transaction. Locally edited or unmanaged plugin files are
preserved and must be resolved before retrying. The source checkout or original
extracted download stays unchanged; automatic updates affect the installed widget.

Version 1.9.0 needs one manual installation to enable future in-app updates.
Older releases, including 1.8.1, cannot acquire it automatically. A release published
before its repository pin is ready is not offered for installation. Existing
recordings, schedules, custom stations, preferences and bar placement are kept.

For terminal access, run these from the installed plugin directory:

```sh
./yakker update --check
./yakker update --apply
```

Update status, daily-check preferences, the worker lock and recovery journal are
stored in `$XDG_STATE_HOME/yakker/updates`, or `~/.local/state/yakker/updates`.
Fresh download staging is removed after success or failure. Removing the plugin
retains update state, backups, recordings and recording metadata.

### Backup storage

**Settings → Storage → Plugin backups** shows the number of backups, their logical
file size, and how much old backup storage can be reclaimed. **Refresh** reads the
current state; **Remove old backups** previews the action and requires a second
**Confirm cleanup** click. Terminal equivalents, from the installed directory,
are `./yakker update --backups` and `./yakker update --prune-backups`.

After a successful install or update, Yakker keeps the two newest verified plugin
backups in `~/.config/omarchy/plugin-backups`. A backup needed by unfinished
update recovery is kept even when older. Edited, incomplete, unrecognized or
unmanaged contents are preserved; cleanup only removes files whose hashes still
match the installation inventory. Unreadable recovery state postpones cleanup.
Startup also checks retention once the installed controller is ready and the
update worker has finished, so upgrades performed by older updaters receive the
same cleanup. This local check runs even with daily update checks disabled.
Failed or unfinished updates do not trigger startup retention. These backups
contain plugin code and assets, not audio or the recording index; recording
storage is unaffected.

### Recording metadata backups and restore

**Settings → Storage → Recording metadata** protects schedules, library entries,
storage settings and listening positions separately from plugin backups. Audio
files are not included. Automatic snapshots run at startup and after schedule,
settings or recording lifecycle changes. During other metadata writes, snapshots
are spaced at least 30 minutes apart. **Back up now** saves the current index;
**Export…** creates a private, checksummed JSON file at a new filename. Exports
contain local paths and station stream URLs, so keep them private.

Choose **Restore…** to preview a saved snapshot or import a Yakker metadata
export. Stop listening and finish recordings first, including pending recording
recovery. The preview shows schedule and library counts, available/missing audio,
and newer library entries that will be kept. **Confirm restore** preserves the
original index before replacement. It never moves, deletes or recreates audio.
Restored schedules remain **paused for review**, and old capture retries are
cleared so restoring a backup cannot silently record a show again. Review each
schedule's next capture before enabling it. Known recent capture occurrences
are retained, including those newer than the backup, to avoid repeating a
completed capture when schedules are re-enabled.

Recovery controls remain available when the index is corrupt. If the current
index is readable, restore keeps newer recordings, clips, and bookmarks. A
corrupt index cannot identify newer audio absent from the backup. Those files stay on disk but are
not automatically discovered or added to Library. A stale preview, changed audio
availability or metadata changes require another preview before confirmation.

Snapshots live in `$XDG_DATA_HOME/yakker/metadata-backups`, normally
`~/.local/share/yakker/metadata-backups`. Retention keeps eight verified snapshots
and three preserved pre-restore/format-change originals; changed or unrecognized
files are preserved. The current snapshot is protected even if the clock moves
backward. Files use private permissions and strict size/schema checks. An
original larger than 16 MiB or one that cannot be preserved safely requires
manual repair before restore. Clips and named bookmarks are stored in a separate
Library index. Rolling back to v1.10.0 keeps the recording index readable and
preserves the annotations for the next upgrade. Backups and exports include
both indexes. The restore preview identifies raw indexes without a backup checksum.

## Listen

Click the bar icon, choose a station, and press **Play**. Your last station and
volume are remembered, but playback does not start automatically at login.
Closing the popup leaves audio playing.

| Control | Action |
| --- | --- |
| **Play / Pause** | Start, pause, or resume listening. Paused live radio keeps buffering your place. |
| **Stop** | Disconnect the stream and clear replay history. Playing again starts live. |
| **Rewind / Forward** | Skip 30 seconds when replay is available. |
| **Record** | Open Record now. Background captures continue when listening stops. |
| **Sleep** | Stop listening after a preset or custom timer of 1–240 minutes. |

**Paused · buffering** means the stream remains connected; **Listening stopped**
means it is disconnected. The bar uses compact state icons, with full status and
active recording details in its tooltip. A separate **REC** count marks captures.

![Bar states: live, paused buffering, stopped with a recording, offline, and saved recording paused](docs/yakker-bar-states.png?v=1.8.0)

### Choose a station

Open **Change station**, or right-click the bar icon. Search by station, city,
or country; use **All / Sports / News** with the independent **Favorites** filter.
Save favorites with a heart in the player or picker. Custom stations appear in
All and Favorites.

Choosing a station while playing reconnects to it. While stopped, it only changes
the selection. Long titles scroll without wrapping; reduced-motion mode uses an
ellipsis and a tooltip.

### Keyboard controls

Tab / Shift+Tab moves between controls, Space / Enter activates, and Escape
closes. In the picker, Up / Down browses, Enter selects, and F toggles a favorite.

| Key | Player action |
| --- | --- |
| P | Pause / resume |
| [ / ] | Rewind / forward 30 seconds |
| G | Go live |
| Left / Right | Adjust volume; on tabs, switch sections; on timelines, seek |
| M | Toggle mute |
| R | Retry a stopped stream |

Focused sliders also support Home / End and Page Up / Down. Settings → Listening
includes the shortcut reference.

## Pause and rewind

Choose **Settings → Listening → Replay buffer**:

- **Live only** (default): no replay history is exposed until you pause.
- **5, 15, or 30 minutes:** keep a rolling window for pause and rewind.

Pausing in Live only starts a temporary **15-minute** RAM buffer without
reconnecting. Resume keeps your place; **Go live** returns to the latest audio.
Audio continues arriving while paused, without creating recording files.

Stop, station changes, buffer changes, or a player shutdown clear history.
Reconnecting after a network failure also clears the previous connection's audio.
The selected preset stays saved; temporary pause buffering does not change it.
Live only prepares a bounded packet cache even before you pause. Cache limits
are 32 / 64 / 128 MiB for 5 / 15 / 30 minutes; high-bitrate streams may retain
less time. If your paused position expires, it moves to the oldest available
audio and stays paused.

### Save a clip

Choose **Clip** while playing a saved recording or after rewind audio has
buffered. Press **C** in the player or choose **Clip last 30 sec** to select
the available audio leading up to the playhead, up to 30 seconds.

Press **I** or **O** in Clip to set **Start** or **End** at the playhead.
Focus either marker to see its zoomed waveform. Click or drag on the waveform
to fine-tune that marker, or focus it and use the arrow keys for 0.05-second
steps. **Preview start** and **Preview end** play briefly around the cut.
**Preview loop** plays the whole selection. **Save clip…** writes an Opus
audio file to a local folder you choose.
Clips can be half a second to two minutes long. Exporting leaves the source
recording in place and requires FFmpeg with libopus and FFprobe.

For live audio, both markers need to stay inside the rewind buffer. Move an
expired marker to the current playhead, or reopen **Clip** after a reconnect.

Saved clips appear in **Library → Clips** with their title, station, date, and
duration. Search by clip title, station, or source recording. The title comes
from the export filename. **Reveal in folder** opens the file manager and
selects the clip when the file manager supports selection. **Play original here**
opens the source recording at the clip's start. Clips from live rewind can be
played from Library as well. **Remove from Library** keeps the exported audio
file in the folder you chose.

If you move or rename a clip, choose **Locate file…** beside it in Library.
Select the original Opus export or an exact copy. Yakker checks the file
against the fingerprint saved with the clip and keeps its link to the source
recording. Older clips get a fingerprint when Yakker starts with their
original files in place.

### Bookmark a recording

While a saved recording is open, choose **Bookmark…** to capture the current
playhead, then name the bookmark and save it. Open that recording's details
in **Library → Recordings** to jump to or remove the bookmark. For a recording
with multiple parts, bookmarks are listed under the part you marked.

## Scheduled recordings

Choose **Record** for an immediate capture, or **Schedules → New schedule** for
a one-time or weekly show. Select the station, times, and timezone, then review
the next capture window. An end time before the start means the following day.

**Start early** and **End late** add up to 10 minutes on either side. New schedules
suggest 30 seconds early and one minute late. Edits affect future captures;
an active capture keeps its original settings and has its own **Stop capture**.

Before saving an enabled schedule, **Next recording** warns when the padded
capture windows could use more slots than are available. It checks the next
two weeks for weekly schedules and the selected date for one-time recordings.
The preview estimates audio size for the next capture and compares it with
current space under the Library cap and above the recording disk’s reserve.
Encoded sizes and free space can change before capture.

<a href="docs/yakker-schedule.png"><img src="docs/yakker-schedule.png" alt="Schedule editor showing a recording conflict, estimated audio size, and available storage" width="300"></a>

**Schedules** shows whether local checks are clear and explains any blocker,
such as unavailable recording tools, a storage limit, or a pending update.
Readiness reflects current conditions. Station availability and overlapping
captures may change before the next recording starts.

If the latest attempt for a schedule was missed, **Schedules** shows the
capture date and reason. **Library** keeps that reason with the missed recording.
Common causes link to the relevant storage controls or diagnostics. When the
background service is unreachable, use **Retry background service**.

Turn on **Settings → Storage → Prevent sleep while recording** to request sleep
protection during scheduled and manual captures. It is off by default. Yakker
shows whether protection is active or unavailable and releases it after the
last capture ends. Keep the computer awake until a capture starts. Sleep
protection uses systemd-logind and can be bypassed by system policy or a forced
suspend.

### Background recording

Enable **Settings → Storage → Background recording** to keep scheduled and
manual captures running when you close Yakker, restart the Omarchy shell, or
remove the widget. Yakker reconnects to the same recordings when it opens again.
The service starts with your systemd user session and uses your existing
schedules, storage settings, and sleep protection preference. Keep the
computer awake until a scheduled capture starts.

If the recorder crashes, systemd restarts it. Yakker keeps any playable audio
and continues with a linked recording part when there is time left in the
original capture window.

Switch recording modes after active captures and any imminent recording
windows finish. To switch sooner, use **Stop capture** to retain the current
audio and pause any upcoming schedules. If the service is unreachable, use
**Retry background service** in Storage. Yakker waits for the selected recorder
to reconnect before running schedules.

Use `yakker background status` or `yakker background disable` to manage the
service from a terminal. The service keeps a copy of the controller so you can
check its status or disable it after removing the widget.

```sh
"${XDG_DATA_HOME:-$HOME/.local/share}/yakker/background/yakker-controller" --background status
"${XDG_DATA_HOME:-$HOME/.local/share}/yakker/background/yakker-controller" --background disable
```

Disable background recording before downgrading to a Yakker version without
service support. Disabling and then enabling it while idle installs the
controller from the current widget version.

### Library and recovered shows

Open **Library** to search, play, resume, or delete recordings. **Listen** provides
the full seek bar, playback speed controls (0.75×–2×), and **Return to live**.
Playback position is saved between sessions; deletion requires confirmation.

Recovered parts from one scheduled occurrence share a show row. Expand **Parts**
for individual captures, recovery notes, and interruption markers. **Resume**
opens the last-played unfinished part, or selects the next part after completion.
When a part finishes, Yakker continues to the next available part of that show
at the same playback speed. Each part has its own timeline. **Parts** still
shows unavailable audio and marks capture interruptions.

<table>
  <thead>
    <tr>
      <th>Recovered show parts</th>
      <th>Saved-show playback</th>
    </tr>
  </thead>
  <tbody>
    <tr>
      <td valign="top" align="center"><a href="docs/yakker-recording-parts.png"><img src="docs/yakker-recording-parts.png" alt="Recovered show with an explanation of continuous playback, interruption markers, and Resume for part two" width="300"></a></td>
      <td valign="top" align="center"><a href="docs/yakker-recording-player.png?v=1.8.0"><img src="docs/yakker-recording-player.png?v=1.8.0" alt="Saved recording with resume, playback speed, sleep timer, and seek controls" width="300"></a></td>
    </tr>
  </tbody>
</table>

### Recording limits and storage

- **Up to three captures at once**, including while listening to another station.
- **Up to 12 hours per show**, saved as mono Opus at 24 kbit/s VBR—about 11 MB/hour.
- **The computer must be awake.** In shell recording mode, restarting the shell
  or disabling the last widget interrupts captures. If the original window is
  still open when Yakker returns, it can save the remainder as a linked part.
  With background recording enabled, captures continue through shell restarts.
- **Stream failures can retry twice** within the remaining capture window.
  Broadcaster buffering affects duration and timing; exact program boundaries
  are not guaranteed, even with padding.
- **Storage defaults:** `~/Music/Yakker`, a 5 GiB library cap, and a 1 GiB free-space
  reserve. Existing recordings are preserved when full; delete files to make room.

Change the folder or cap under **Settings → Storage** and choose **Save storage**.
Folder changes apply to future recordings; existing files stay at their saved
locations. Schedules, recording settings, and the index live separately at
`~/.local/share/yakker/recordings.json` (under `$XDG_DATA_HOME` when set).
Deleting a schedule does not delete saved recordings.

## Stations

The bundled catalogue has **24 sports stations and 13 news/public-radio stations**.
Public radio also carries interviews, culture, and other scheduled programming.
Availability and regional restrictions depend on the broadcaster.

| Market | Sports | News and public radio |
| --- | --- | --- |
| Atlanta, US | 92.9 The Game | — |
| Boston, US | 98.5 The Sports Hub; WEEI 93.7 | WBZ NewsRadio 1030; WBUR 90.9 |
| Chicago, US | 104.3 The Score | WBBM Newsradio |
| Cleveland, US | 92.3 The Fan | — |
| Columbus, US | 97.1 The Fan | — |
| Dallas–Fort Worth, US | 105.3 The Fan | — |
| Denver, US | 104.3 The Fan | CPR News |
| Detroit, US | 97.1 The Ticket | WWJ Newsradio 950 |
| Los Angeles, US | AM 570 LA Sports | KNX News 1070; LAist 89.3 |
| Minneapolis, US | KFAN 100.3 | MPR News |
| New York, US | ESPN New York 880; WFAN 101.9 / 660 | 1010 WINS / 92.3 FM; WNYC 93.9 |
| Philadelphia, US | SportsRadio 94WIP | KYW Newsradio |
| Pittsburgh, US | 93.7 The Fan | — |
| San Diego, US | 97.3 The Fan | KPBS 89.5 |
| Seattle, US | Seattle Sports 710 | KUOW 94.9 |
| Montreal, Canada | TSN 690 | — |
| Toronto, Canada | Sportsnet 590 The FAN; TSN 1050 | — |
| London, UK | BBC Radio 5 Live; talkSPORT; talkSPORT 2 | — |
| Dublin, Ireland | Off The Ball | — |

For station IDs, use `./yakker listen --list-stations` or see
[stations.json](stations.json).

## Settings and stations

| Tab | Settings |
| --- | --- |
| **Listening** | Replay buffer and keyboard shortcuts. |
| **Storage** | Recording folder and library cap; Save / Reset applies to this tab. |
| **Alerts** | Recording alerts, enabled by default; start notifications are off by default. Changes apply immediately. |
| **Stations** | Add, edit, or delete custom stations using a direct HTTP(S) audio URL. |

City, country, and website are optional for custom stations. They are saved in
`~/.config/yakker/stations.json` (under `$XDG_CONFIG_HOME` when set), outside the
plugin. Widget preferences and position live in `~/.config/omarchy/shell.json`.
Custom stations are also available in the default terminal catalogue.

### Media keys and metadata

Media keys are optional: install a trusted [mpv-mpris](https://github.com/hoyon/mpv-mpris)
plugin and set the widget entry's `mprisPlugin` in `shell.json` to its absolute
path, such as `/etc/mpv/scripts/mpris.so`. Nothing is installed automatically.
MPRIS is available while the player runs; after Stop, restart listening in Yakker.
Program titles appear only when supplied by the stream.

## Terminal player

Both terminal modes run independently of the widget and do not run its scheduler:

```sh
./yakker tui                              # Choose a station interactively
./yakker tui --station wbur --buffer 15
./yakker listen --station weei-fm --volume 60
./yakker listen --list-stations
```

The terminal player remembers its own last station, separately from the widget.
Use Up / Down to browse, Enter to tune, Space to play/stop, P to pause/resume,
[ / ] to skip, G for live, and Q to quit. Press **?** for the complete key list.

### Command-line playback with mpv

With `listen`, type commands such as `pause`, `play`, `back 30`, `live`,
`volume 40`, `status`, or `quit`, then press Enter. Ctrl+C or EOF also exits.
Both modes accept `--url` for a direct stream and `--stations` for an alternate
catalogue. See `./yakker tui --help` or `./yakker listen --help` for all options.

## Troubleshooting

Open **Settings → Storage → Diagnostics** and choose **Check app health** for
controller, playback, recording tools, storage, and update recovery checks.
Each problem includes a suggested next step. **Refresh** takes a new snapshot.
Background recording diagnostics distinguish a stopped or failed service from
an incompatible recorder version. **Retry background service** is available
for restartable failures.
**Preview report** shows the text you can save with **Save report…**. The report
uses fixed status descriptions and leaves out private paths, station names,
stream URLs and raw logs, including the systemd journal. The latest issue
reflects the current Yakker session.

- **No sound:** check Yakker's volume/mute and your system output. Playback status
  does not guarantee sound is reaching the speakers.
- **Cannot connect:** check network access or try another station. Automatic
  retries are bounded; use **Retry** afterward. Broadcaster outages and regional
  restrictions can apply.
- **Missing widget:** run `omarchy plugin list --json`, then
  `omarchy plugin enable io.github.joega.yakker`. After a controller upgrade,
  stop listening and run `omarchy restart shell`.
- **Recordings unavailable:** check FFmpeg/libopus, ffprobe, and the destination's
  free space. If the index is malformed, preserve it before repairing it; ordinary
  listening remains available.
- **Need status or logs:** run `omarchy-shell io.github.joega.yakker status` or
  `qs log -n -p "$OMARCHY_PATH/shell" --tail 100`.

## Disable and remove

```sh
omarchy plugin disable io.github.joega.yakker
omarchy plugin remove io.github.joega.yakker --yes
```

Disabling the last widget stops listening and interrupts shell-owned captures.
An enabled [background recording service](#background-recording) keeps running
after widget removal. Removal deletes the installed plugin and preserves audio
files, schedules, custom stations, and the source checkout.

## Build checks

From a source checkout:

```sh
make check
YAKKER_TEST_REAL_MPV=1 make check
make release TARGET_ARCH=amd64     # Or arm64; archives and checksums go to dist/
```

Checks cover formatting, vet, module verification, race tests, and optional local
mpv integration. For deeper work, see the
[timing audit](https://github.com/joega/yakker/blob/main/tools/recording-audit/README.md),
[quality comparison](https://github.com/joega/yakker/blob/main/tools/recording-quality/README.md),
[scheduled capture audit](https://github.com/joega/yakker/blob/main/tools/scheduled-recordings-audit.md),
[recovery audit](https://github.com/joega/yakker/blob/main/tools/recording-recovery-audit.md),
and [native UI / screenshot guide](docs/screenshots.md).

CI also runs the full and compact native UI suites plus corrupt-index recovery
on a pinned Omarchy 4.6.0 / Qt 6.12.1 / Quickshell runtime, with isolated HOME/XDG,
local audio and silent playback. Upgrade acceptance exercises compatible
updates and rollbacks while a separate recorder captures a local stream.
Recording recovery and background recording also run against isolated data
and local streams. CI retains logs,
screenshots, and reports for failed runs. See [the native CI guide](tools/native-ui-ci.md).

## Privacy and licensing

No analytics or accounts. Playback and due recording schedules connect to the
chosen broadcaster and its stream providers. Artwork and station configuration
are bundled locally; preferences, custom stations, and recordings stay on your
machine.

Code is [MIT licensed](LICENSE). Broadcaster artwork and marks belong to their
owners and are excluded from the code license; see [attribution](assets/README.md).
Compiled archives include dependency notices. Yakker is unaffiliated with the
broadcasters.

Built something with Yakker? Credit is appreciated, and we'd love a link in an
issue; attribution is optional under the MIT license.
