# Yakker desktop feature parity

For the current [1.11.3 versus Desktop Beta 2 review](desktop/phase-8a.md), see Phase 8A. The comparison below is the historical Beta 1 baseline.

**Scope** — [1.11.0 Omarchy widget](https://github.com/joega/yakker/tree/v1.11.0) compared with the [2.0.0-beta.1 Linux AppImage](https://github.com/joega/yakker/releases/tag/v2.0.0-beta.1). The checkout at c09df2b differs from the beta tag only in documentation. This is a user workflow audit. A working engine alone doesn't establish desktop parity.

## Where are the stations?

Click the **four corners** at the top right or press **Ctrl+E**. Pick a row under **Stations** on the left. If the player says **Ready**, press **Play**. During live playback, selecting a station retunes immediately. While editing a schedule, that same list chooses the station for the rule.

In compact mode the two outer skip buttons step through stations. The circular **30** buttons move through audio. To start in full view from a terminal, run the downloaded file with `-expanded`.

[Compact screenshot](desktop/compact.png) · [Full player screenshot](desktop/player.png)

**First change I'd make** — Open in full view on first launch. Label the switch **Compact player** in full view and **Full player** in compact view. Remember the last explicit choice. Give the compact station name a visible dropdown indicator and open the station list with search focused when clicked. Keep Ctrl+E. Switching views should preserve playback, rewind, recording and any draft edits.

## Reading the comparison

**Present** means there is a corresponding user action. **Changed** means the workflow or default differs. **Partial** identifies a specific lost capability. **Missing** means I found no equivalent in this AppImage. **Separate** covers components with their own lifecycle. These are review findings, not a runtime pass count.

### Getting to a station

| Task | 1.11.0 | Linux Beta 1 |
|---|---|---|
| Find the station list | Change station control and right-click on the bar | **Changed** · Launches compact. Only the four-corner button or Ctrl+E exposes the full workspace from that view. The station artwork and name are passive. |
| Pick a station | Select while stopped, retune while playing | **Present** · Same behavior. A stopped selection stays Ready. |
| Browse the catalog | 24 sports and 13 news/public stations | **Present** · Same 37 entries. Compact previous/next follows the whole catalog, even with a filter applied. |
| Search | Multiple words across station details and location | **Partial** · Case-insensitive substring of name, subtitle and country field. Separate terms in arbitrary order needn't match. Custom stations only have a name to search. |
| Filter | All, Sports, News plus Favorites | **Present** · Use category buttons and the heart above the list together. |
| Favorite a station | Heart in player and picker, favorites first on reopening | **Partial** · Row hearts and saved favorites remain. No compact heart or favorites-first ordering. |
| Browse by keyboard | Up/Down, Enter to choose, F to favorite | **Missing** · No dedicated equivalent picker bindings found. |
| Remember the last station and volume | Restored on next launch | **Missing on Linux** · Clean relaunch reset both in the test below. Favorites and buffer settings have separate persistence. |
| Add, edit or delete custom streams | Direct URL, name, optional city, country and website, shared with terminal catalog | **Partial** · Settings → Stations supports name and stream URL. No optional metadata fields or shared widget catalog. |
| Read long titles | Scrolling title with reduced-motion fallback and tooltip | **Partial** · Single-line labels can truncate. No equivalent scrolling and tooltip treatment found. |

### Listening and desktop controls

| Task | 1.11.0 | Linux Beta 1 |
|---|---|---|
| Play, pause, stop, mute and change volume | Player controls and keyboard | **Present** · Central Play, separate Stop square during playback, speaker and slider. P, M and left/right remain. |
| Handle stream trouble | Status, reconnect and retry | **Present** · Automatic recovery and R to retry a stopped stream. Broadcaster availability is a separate issue. |
| Select replay length | Live only by default, 5/15/30 minutes optional | **Changed** · Default 30 minutes, disk-backed. Settings → Listening applies changes on next tune. Live only retains temporary 15-minute pause support. |
| Navigate replay | Pause, seek, ±30 seconds, Go live | **Present** · Drag the waveform, use the 30 buttons or [ and ], press G for live. Changing station discards the old rewind window. |
| Fall asleep listening | Player timer with presets or custom 1–240 minutes, stops listening | **Partial** · Settings → Listening offers 15/30/45/60 minutes or Off. Countdown can be canceled. Expiry pauses playback and leaves recording alone. |
| Learn keyboard controls | Shortcut reference, focus navigation and slider shortcuts | **Partial** · Settings → Listening shows some shortcuts. Full widget focus, slider and picker behavior needs keyboard-only testing. |
| Close the interface | Dismiss popup while audio continues | **Changed** · Exit by default. Settings → Listening offers Keep if busy or Always keep. Restart after enabling background mode. A login recorder is independent. |
| Use Omarchy's bar | Full widget, picker, detailed status and capture count | **Partial** · Optional Quickshell companion with launch/play, rewind, volume and recording indication even with the GUI closed. Right-click advances a station instead of opening the picker. |
| Use media keys and tray | Optional mpv-mpris plugin | **Changed** · Built-in MPRIS and optional desktop tray. Tray visibility depends on the desktop host. |
| Match desktop colors | Shell styling | **Changed** · Automatic Omarchy palette plus dark and light choices. |

### Recording and schedules

| Task | 1.11.0 | Linux Beta 1 |
|---|---|---|
| Record immediately | Record now opens a station and duration chooser | **Partial** · Record 1h starts immediately on the selected station. Settings → Listening sets 1–720 minutes globally. No per-capture chooser. |
| Listen to A while recording B | Choose B in Record now without touching A | **Partial** · Concurrent playback and recording work. For manual capture, selecting B first disrupts A's rewind. A schedule can target B independently. |
| Run simultaneous captures | Up to three, stop separately | **Present** · Configurable slots up to three. Stop active captures from Recordings. |
| Create rules | One-time or weekly, multiple days, time zone, overnight end | **Present** · Schedule → + Schedule. Choose a station from the sidebar without retuning. |
| Pad and review | Up to ten minutes each side, next window, overlap and space warnings | **Present** · Early/late seconds, estimated size, conflicts and space review in editor. |
| Maintain rules | Edit, pause, resume, delete | **Present** · Edit, Pause/Enable and Delete on each rule. |
| Explain missed recordings | Readiness, last missed date and cause, corrective links and retry | **Partial** · Readiness and rule times in Schedule, reasons on recording rows. No comparable per-rule missed history or guided fixes. Recorder retry lives in Storage. |
| Keep recording after exit | Optional systemd user recorder with reconnect and recovery | **Present** · Settings → Storage → Run at login. Separately installed recorder needs its own update. The machine must be awake at start. |
| Prevent sleep and notify | Optional sleep protection, recording alerts, optional starts | **Present** · Storage controls for sleep protection and alerts. Desktop services and policy affect delivery. |
| Manage storage | Folder, cap, free-space protection, usage | **Present** · Storage offers folder, cap, reserve and concurrency. Native file chooser depends on portal availability. |

### Recordings, bookmarks and clips

| Task | 1.11.0 | Linux Beta 1 |
|---|---|---|
| Find and manage a show | Search, listen, resume, delete with confirmation | **Present** · Recordings has search, resume/restart, show file and confirmed deletion. |
| Inspect an interruption | Planned and actual capture details, notes, missing audio and marked gaps | **Partial** · Parts, status, duration and reason remain. Compact rows lack the old detailed capture history and gap presentation. |
| Continue a recovered show | Group parts, advance to next playable part at current speed | **Present** · Grouped shows and continuous playback. Missing broadcast audio cannot be reconstructed. |
| Seek, change speed and return live | Timeline and speed selector from 0.75× to 2× | **Changed** · Waveform seek and speed cycling in 0.25× steps. Opening saved audio releases live rewind. |
| Mark and revisit moments | Named bookmarks under each recording part | **Changed** · Save a name or timestamp, then jump or remove in Bookmarks. |
| Start a clip | Live rewind or saved audio, last 30 seconds | **Present** · Clip or Ctrl+Shift+C opens an editor with up to 30 seconds selected and up to two minutes available. |
| Refine and export | I/O, zoom, 50 ms steps, preview edges or loop, Opus export | **Present** · Equivalent editing tools and local Opus export without an external FFmpeg installation. |
| Manage clips | Search, play, reveal, return to original, locate moved file, unlist without deleting | **Present** · Clips includes source links when available and fingerprint checks for relocated files. |

### Installation, data and recovery

| Task | 1.11.0 | Linux Beta 1 |
|---|---|---|
| Run the player | Omarchy shell, widget, controller and external media tools | **Changed** · Standalone AppImage with built-in playback and export. Linux still supplies display, audio and desktop services. |
| Carry existing data forward | Upgrades use the installed widget's settings and library | **Separate** · No automatic migration of favorites, stations, schedules or library. Keep the old installation and audio. Check for duplicate schedules before enabling a second recorder. |
| Protect library metadata | Snapshots, export, review and confirmed restore, audio excluded | **Present** · Settings → Backups includes backup, export, review and confirm. Cross-version import and corrupt-index recovery were not tested. Back up audio separately. |
| Troubleshoot from the UI | Refresh and save a privacy-conscious diagnostic report | **Missing** · Developer diagnostic flags do not provide the same in-app support workflow. |
| Update and roll back | In-app checks, verified widget updates, rollback and plugin backup cleanup | **Separate** · Replace the AppImage manually. No equivalent in-app updater or rollback. Plugin backup cleanup only applies to the widget. |
| Use terminal playback | Separate TUI and listen commands | **Separate** · The desktop AppImage doesn't replace the existing terminal tools. |

## Recommended order and acceptance checks

1. **First launch and station choice.** With a fresh profile, find and play WEEI by searching Boston without instructions. Switch views, pick another station from compact, favorite it and restart. Verify view, station and volume return without autoplay. Check small screens, scaled displays and tiled windows.
2. **Recording without losing live audio.** While ten minutes behind station A, start a 45-minute capture of B without retuning A. Confirm the target, end time and stop action. Restore a custom sleep timer and make pause versus stop explicit.
3. **Recovery users can understand.** Simulate a missed schedule, disconnected recorder and interrupted show. Show the next run, cause, corrective action and playable parts with gaps. Verify keyboard-only navigation and descriptive controls throughout.
4. **Transition from stable.** Test an opt-in migration on copies of real 1.11 data, including missing audio and duplicate schedules. Provide support diagnostics and documented rollback before recommending replacement of the widget.

## Evidence and limits

I ran the extracted public Linux Beta 1 AppImage in an isolated Sway session with null audio. I checked compact next/previous, the four-corner control, Ctrl+E both ways, selecting WEEI while stopped, searching Boston and selecting from filtered results. After a normal window close and restart with the same profile, **92.9 The Game at 47%** returned to **98.5 The Sports Hub at 75%**.

Other rows compare tagged source and documentation. This pass did not retest live streams, sound, actual captures, failure recovery, every keyboard path, GNOME, KDE, Windows or macOS. Linux listening preferences are platform-specific.

- [Stable user guide](omarchy.md) · [Stable picker](https://github.com/joega/yakker/blob/v1.11.0/StationPicker.qml) · [Stable recordings](https://github.com/joega/yakker/blob/v1.11.0/RecordingsView.qml)
- [Desktop guide](../tools/desktop/README.md) · [Player](../tools/desktop/gio.go) · [Sidebar and library](../tools/desktop/workspace.go) · [Session](../tools/desktop/session.go)
- [Settings](../tools/desktop/settings.go) · [Linux preferences](../tools/desktop/settings_other.go) · [Schedule editor](../tools/desktop/schedule.go) · [Background behavior](../tools/desktop/phase5h.md)
