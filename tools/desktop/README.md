# Yakker 2.0 · Desktop

[Phase 9H opt-in updates and rollback](../../docs/desktop/phase-9h.md) · [Windows CPU investigation](../../docs/desktop/phase-9h-windows.md)

[Phase 9F performance, recovery and 2.1 beta review](../../docs/desktop/phase-9f.md)

[Phase 9E recording from rewind, clips and live bookmarks](../../docs/desktop/phase-9e.md)

[Phase 9D KWin suspension and recovery](../../docs/desktop/phase-9d.md)

[Phase 9C expanded CPU and native testing](../../docs/desktop/phase-9c.md)

[Phase 9A stable performance, live stations and 2.1 rollout](../../docs/desktop/phase-9a.md)

[Phase 8J notification previews and player polish after RC1](../../docs/desktop/phase-8j.md)

[Startup, CPU and endurance checks](phase6f.md) · [Visible window memory](phase6e.md) · [Mac background playback](phase6d.md)

[Phase 8G settings, scheduling, recording and performance](../../docs/desktop/phase-8g.md)

[Phase 8F development screenshots and Beta 3 benchmarks](../../docs/desktop/phase-8f.md)

## Desktop update checks

**Manual** is the default. Choose **Check now** or enable **Daily** for a
check on the next visible frame when 24 hours have passed since the last
attempt. The tray and background recorder do not wake up to check. Preview
builds initially follow **Preview** (betas, RCs and stable). Final builds
default to **Stable**. Explicit choices persist. Switching to Stable while on
a beta waits for a newer stable version.

The player requests a small channel file from GitHub. It sends no library,
station list or user identifier. The full player shows **Update available**.
A dot beside **Full player** indicates an update in compact mode. Dismiss
hides that version. Choose **Releases** to download a build yourself.
Finish recordings, quit all background processes and keep the previous
package before replacing it. To revert, close the app and restore that copy.
Check login recorder paths, schedules and playback after either change.

The Omarchy controller leaves managed checks and rollback to the original
widget. A directly installed companion must be replaced manually. See the
[channel and release guide](../../packaging/README.md#desktop-release-process).

## Get Yakker 2.0

[Yakker 2.0](../../docs/desktop/2.0.0.md) opens in full view on first launch.
Subsequent launches remember your last view.

[Download Yakker for your platform](../../README.md#download) or [open the GitHub release](https://github.com/joega/yakker/releases/tag/v2.0.0).

The standalone Gio player uses Yakker’s Go engine without external mpv,
FFmpeg or a WebView. The [original Omarchy widget](../../docs/omarchy.md) keeps
its existing installer, updater and library. On Linux the widget uses
`$XDG_DATA_HOME/yakker` and the standalone player uses `$XDG_DATA_HOME/yakker-go`.
The default data root is `~/.local/share`. Schedules and favorites do not
transfer automatically. Scheduling the same show in both will record it twice.

| Platform | Getting started |
| --- | --- |
| Linux x86-64 | Run the downloaded AppImage or [build it locally](#linux-x86-64-appimage). Choose [background behavior](phase5h.md). The [Omarchy companion](#optional-omarchy-quickshell-companion) is optional. |
| Windows x64 | Extract the Windows ZIP and run `Yakker.exe`. See [tray controls](phase5f.md) and [library settings](phase5c.md). |
| macOS Intel or Apple Silicon | Extract the matching ZIP and open `Yakker.app`. See [recordings](phase6ab.md) and [closing and reopening the window](phase6d.md). |

The Windows build is unsigned. Mac builds are ad hoc signed without
notarization. The [native build guide](phase5i.md) also covers temporary
GitHub Actions artifacts for testing development versions.

## New in Beta 4

The redesigned player adds local skyline artwork, seek previews, draggable
clip handles and a compact station picker. Recording details show remaining
time and resume progress. Weekly schedules include weekday, weekend and daily
presets. [See the settings and scheduling screenshots](../../docs/desktop/beta-4.md).

## Also available since Beta 3

See the [regression fixes](../../docs/desktop/phase-8b.md)
and [Phase 8C checks](../../docs/desktop/phase-8c.md) for release readiness.

- Choose **Retry now** or press **R** during a reconnect. This retries the same stream immediately and keeps rewind and the sleep timer. For unsupported formats, choose a different URL or station.
- Change replay under **Settings → Listening**. The running stream keeps its current history until the next tune. If you pause longer than the retained window, the playhead moves to the earliest available audio. Resume, seek or go live to dismiss the notice.
- Tab to the timeline. Left and Right move 30 seconds, Home seeks to the beginning of retained audio and End goes to its end. Outside the timeline the arrows still adjust volume. Focus or hover over truncated station and program names for more text.
- During playback, the Settings, Schedule and recording detail views keep controls for pause, skipping and mute in the header. The clip editor keeps its dedicated preview controls.
- On the **Recordings** tab, cycle **All statuses** to find live, saved, partial, failed, missing or missed recordings. A match keeps all parts of a recovered show together.
- Beta 4 has **Settings → Releases**. In 2.0 choose **Settings → Updates** at the top to check GitHub or open Releases. Standalone installs update manually. If the Linux login recorder differs from the player, **Settings → Storage** in either client offers **Update recorder** when safe. It installs the current executable, including after a rollback. Check scheduled captures first.

## Engine and platform notes

Gio is the current desktop UI. Fyne remains available for the original Phase 4A comparison.
See the [platform boundaries and Linux RC5 comparison](phase5a.md).

Continuous Gio rewind uses a private temporary file on the user cache
filesystem by default. Set `YAKKER_REWIND=memory` before launching for
RAM-only rewind. Live Only and saved playback do not create a disk ring.
See the [overnight results and remaining field checks](phase4j.md).
RC5 checks each page when reading it back. If playback needs an unreadable
or damaged page, it returns to live and rebuilds the history in memory.
A failed clip read leaves playback alone. See [storage stress tests and
fault injection](../go-player/engine/disk-soak.md), [RC4 disk rewind
results and tradeoffs](phase4i.md), the [RC2 and RC3 graphics
comparison](phase4h.md) and the earlier
[RC1 and RC2 performance results](phase4g.md). Set `YAKKER_SYSTEM_EGL=1`
when launching to keep system EGL selection on all hardware.

## Try Gio

Build from the repository root with Go, Python 3, a C toolchain, pkg-config
and the OpenGL/EGL, Wayland, X11 and xkbcommon development files installed.

```sh
tools/desktop/build.sh gio gio-test
build/desktop/yakker-gio -expanded
```

The first launch opens the full player. The view switch is labeled **Compact** and **Full player**. Ctrl+E also toggles the view
and saves it for next time. In compact mode, click the station name to open
the picker or **…** for more controls. In full mode, Settings stays below
the station list. Use `-compact` or `-expanded`
for a one-launch override. A cold start restores your station, volume, mute
and theme without starting audio. Reopening a background player returns to
the running session.
Use `-data "$(mktemp -d)"` for a fresh test library. By default Gio shares
the standalone CLI library under `$XDG_DATA_HOME/yakker-go` (normally
`~/.local/share/yakker-go`).

## Linux x86-64 AppImage

For the downloaded beta, substitute its versioned filename for `Yakker-x86_64.AppImage` in the launch commands below.

For Linux builds, install wayland-scanner and wayland-protocols with xdg-shell v6
or newer. These are build dependencies. The packaged player negotiates the
protocol supported by the compositor. The package build also uses curl,
binutils, Python 3, GNU patch and rsvg-convert. It checks hashes
for appimagetool and the Type 2 runtime, builds and tests Gio, packages the
executable and notices, extracts the result and tests launcher installation
in an isolated data directory. Set `YAKKER_APPIMAGE_TOOLS` to a directory
containing the pinned `appimagetool` and `runtime` for an offline packaging
step. If a continuous download changes, verify the new upstream build before
updating the hashes.

```sh
tools/desktop/appimage.sh
cd build/desktop
sha256sum -c Yakker-x86_64.AppImage.sha256
./Yakker-x86_64.AppImage -expanded
```

Without FUSE, use `./Yakker-x86_64.AppImage --appimage-extract-and-run -expanded`.
For a menu entry, keep the AppImage at a stable path and run it once with
`-launcher install`. Repeat after moving it. Use `-launcher remove` to remove
Yakker's menu entry and icon. The launcher starts the executable directly,
so on a FUSE-less host you can instead extract once with `--appimage-extract`
and run `squashfs-root/AppRun -launcher install` from a permanent location.

The Phase 5A build is 7,559,672 bytes (7.21 MiB), including a 17,897,576-byte
Gio executable. The highest imported glibc symbol is 2.34. The package still
uses system EGL, Wayland and X11 client libraries including xkbcommon-x11,
a working PulseAudio or ALSA output and system CA certificates. See
`usr/share/doc/yakker` in the extracted image for linked libraries, module
licenses, codec notices and station artwork credits.

## Linux candidate upgrades

Check `-version` against [the desktop version](VERSION). Keep the previous
image until playback and schedules have been checked. Quit the player,
including any tray session, before
replacing the file at the same path. Reinstall the launcher after changing
paths. The background recorder uses a separate installed copy. Wait for
recordings to finish before updating it through Settings. Rolling back the
launcher alone does not roll back the recorder or its data.

The [performance audit](performance-audit.md) compares RC1 with experimental
builds and profiles the desktop, recorder, audio engine and original app.
RC1 retains the baseline compiler and compression settings.

Run these checks from the repository root with the previous image and the
two-second 128 kbps MP3 fixture available.

```sh
tools/desktop/upgrade-smoke.sh build/desktop/Yakker-2.0.0-rc.4-x86_64.AppImage build/desktop/Yakker-x86_64.AppImage
cache=$(mktemp -d "$PWD/build/desktop/overnight.XXXXXXXX")
tools/desktop/compositor.sh sway env XDG_CACHE_HOME="$cache" \
    python3 tools/desktop/endurance.py build/desktop/yakker-gio tools/ci/tone.mp3 \
    --history disk > "$cache/disk.jsonl"
```

The first check uses isolated directories, verifies menu entries through
upgrade and rollback and checks that preferences survive removal. For the
recorder test, set `YAKKER_PREVIOUS_RECORDER` to the absolute path of the old
Gio executable when running TestLoginOwnership. It simulates a failed restart
with a systemctl stand-in and checks the restored bytes and saved schedule.

The second check runs for eight hours with a paced loopback stream, timed
silent output and a private Sway session. It hides and restores Gio, forces
a disconnect every 15 minutes and exercises rewind and return to live every
30 minutes, alternating ten seconds and the oldest retained audio. Check
the JSON lines for a final passed record. Use a distinct cache directory
and log with `--history memory` to compare the same player in RAM mode.
Use a disk filesystem for the cache because /tmp may be tmpfs. After
the first disk page is written, a separate terminal can monitor writes
through repeated wraps with `python3 tools/desktop/rewind-writes.py
"$cache/disk.jsonl" build/desktop/yakker-gio` using the same cache path.
A short smoke run can use `--seconds 90 --drop 20`. This does not exercise
physical suspend, hotplug or an upstream station.

### RC1 results • 2026-12-17

The [eight-hour run](phase4f.json) passed. Gio rendered 28,770.9 seconds in
28,801.5 seconds, recovered from 31 forced EOFs, passed 16 rewind checks
and exited cleanly. Mean CPU was 2.41% of one logical core. RSS was 270.2
MiB at one hour, 270.5 MiB at seven hours and peaked at 271.8 MiB after
restoring the window. Final PSS was 203.2 MiB. Every logged sample after
the first minute had 17 open descriptors. These figures include the test
rendering environment and should not be used as a hardware memory target.

The Phase 4E launcher upgrade, rollback, reinstall and removal passed,
as did the recorder replacement and failed-restart recovery tests. The
host denied FUSE mounts, so the AppImage checks used extraction. Verify
mounted startup on a FUSE-capable host before release.

A separate KWin smoke test recorded amdgpu graphics activity and routed
496,320 frames of digital silence through PipeWire to a C-Media USB output
at 48 kHz. Audible quality, physical hotplug, suspend and resume, and full
hardware sessions on each target desktop still need qualification.

## Desktop controls and file dialogs

The first Gio player on the session bus publishes `org.mpris.MediaPlayer2.Yakker`.
Media controls can play, pause, stop, change stations, seek, adjust volume and
read the title and playback state. They keep working on hidden workspaces.
Omarchy's existing Yakker widget retains its own playback session. General
MPRIS clients can control Gio independently.

Browse and Save as use the XDG Desktop Portal for recording folders, clips
and metadata backups. Choosing a path fills the field. Use the corresponding
save, export or review action to proceed. Only local file URIs are accepted.
Typed paths work without a portal. Show asks the desktop file manager to
reveal a recording or clip over `org.freedesktop.FileManager1`.

## Optional Omarchy Quickshell companion

**Already using the original bar slot?** Follow the [managed upgrade instructions](../../docs/releases/1.11.4.md). Middle-click opens stable settings and rollback. Use that channel for upgrades. The direct installer below writes to the same Desktop plugin directory and maintains a separate backup.

**Direct AppImage installation on Linux x86-64** includes the full Quickshell widget. Finish recordings
and quit any older Desktop build before switching. From your download folder, make the AppImage executable and install the widget.

```sh
chmod +x Yakker-2.0.0-linux-x86_64.AppImage
./Yakker-2.0.0-linux-x86_64.AppImage --appimage-extract-and-run -omarchy-widget install
```

Add **Yakker Desktop** to the bar in Omarchy settings. The installer leaves
the bar layout and original 1.11 plugin alone. It copies the engine into
the separate Desktop widget, so a launcher entry and a mounted AppImage
are optional. Repeat the install after updating the AppImage. Reload the
shell after replacing a widget already on the bar.

| Gesture | Action |
| --- | --- |
| Left-click | Open or close the player popup |
| Right-click | Search and select a station |
| Middle-click | Go back 30 seconds when rewind is available |
| Wheel | Change volume in 5% steps |
| Hover | See playback, program and recording details |
| Monitor button inside the popup | Open the full Gio window on the same player |

The widget starts a background engine if needed. A shell reload disconnects
the controls and leaves playback, rewind and local captures running. Stop
playback explicitly before removing the bar entry. To shut down a hidden
owner, remove the widget from the bar, finish captures, close the window,
then run the command below. A separate login recorder stays independent.

```sh
./Yakker-2.0.0-linux-x86_64.AppImage --appimage-extract-and-run -quit-background
```

Use `-omarchy-widget rollback` in place of `-omarchy-widget install` to
restore the previous **Desktop** widget if there was one. The stable
1.11 widget has its own bar entry and needs no file rollback. Review any
active schedules before switching. Read the [migration steps](omarchy/migration.md),
[historical updater rehearsal](omarchy/bridge/README.md) and [Phase 7 test notes](omarchy/README.md).

## Recording after closing the window

**Quitting the engine stops local recordings and schedule checks.** The widget-started owner stays up when you close its window.
Choose Settings → Storage → Run at login to opt into a systemd user service.
Yakker copies the executable to the library's private background directory,
enables a separate unit for that library and switches the window to the
recorder socket. The original Omarchy service keeps its own name and data.
The service follows your user login session. It does not wake a sleeping PC.

Use Retry if the service is unavailable. After replacing the AppImage, choose
Update recorder to refresh the copied executable. Disable login returns
recording to the window. Ownership changes wait for an idle scheduler. Try
again after active captures, pending recovery or shows due within three minutes.
Disable the service before moving or deleting its library.

On desktops without systemd, start the following command first and leave it
running. Open the player in another terminal with the same data root.

```sh
build/desktop/yakker-gio -recorder
```

## Listening and recording

- Click the compact station name or artwork, or press Ctrl+F in either view.
  Search by multiple words, then use Down to enter results. Use Up/Down to
  browse, F to favorite, Enter to choose and Escape to leave the list.
  In Record now and Schedule, the list changes the capture target only.
- Choose **Record…** to pick a station, show title and duration (1–720 minutes).
  A second capture can start from **Recordings → Record now**. Open **Details**
  for timing, gaps, recovery notes and file actions. Check **Schedule** for
  upcoming capture windows, missed attempts and suggested fixes.
- Set a custom 1–240 minute sleep timer in **Settings → Listening**. Expiry
  stops listening and leaves captures running. **Settings → Support** provides
  [widget migration and local diagnostics](../../docs/desktop/migration.md).

- Search or filter the station list, mark favorites or add a stream by name
  and URL. Selecting a station while stopped queues it for Play. During live
  playback it tunes immediately. Ctrl+P toggles playback and Ctrl+M mutes.
- Drag the waveform or skip 30 seconds. Live returns to the station.
  Settings offers 5, 15 or 30 minutes of rewind (default 30) or live-only
  listening with temporary pause storage. Changes take effect on the next tune.
- Set a sleep timer, manual capture duration, storage limits, simultaneous
  recording limit, sleep protection and recording alerts in Settings. Metadata
  backups do not contain audio. Review the restore preview before applying it.
- Create a one-time or weekly schedule. Pick the station without retuning,
  select weekdays, enter local times and a time zone, then set up to 600
  seconds of padding on each side. An earlier end time crosses midnight.
  Review the next capture, estimated space and warnings before saving.
  Edit, pause, resume or delete rules from the schedule list.
- Open a saved show to resume playback across recovered parts. This releases
  the live buffer. The speed control cycles from 0.75× to 2× in 0.25× steps.
  Save a named bookmark or leave the name blank for a timestamp. Jump reopens
  the recording at that point.

## Live controls in the 2.1 development build

Use **Ctrl+1 / 2 / 3** for 10, 30 or 60 seconds of replay. **Ctrl+S**
saves the length set in **Settings → Listening** (initially 30 seconds).
**Ctrl+Shift+S** saves one minute. Open the arrow beside Save for a custom
length or all retained audio through the playhead. Press **I** and **O**
during live playback to open the editor on a specific range.

**Ctrl+B** marks the playhead and **Ctrl+J** returns to the latest mark.
Under **Bookmarks**, rename a live mark, save a clip from it or choose
**Record from here**. **Record now** can also include the last 5, 10 or
15 minutes or all available rewind. The requested duration starts now.
See [examples, limits and downgrade guidance](../../docs/desktop/phase-9e.md).

## Editing clips

Press Ctrl+Shift+C during live, recording or clip playback. The editor freezes
up to two minutes around the playhead and initially selects up to 30 seconds.
Move the cursor and set I and O. Drag in the zoom view or nudge the selected
boundary with the arrow keys in 50 ms steps. Preview the start or end, or
press Ctrl+P to loop. Export to a new absolute `.opus` path in an existing
directory. Existing files are protected.

Under **Clips**, **Play** opens the export. **Edit** changes the library title,
leaving the filename alone. **Find moved file** reconnects the same audio by
fingerprint and **Play original** opens a linked source recording. **Show**
reveals the export in the file manager. **Remove** requires confirmation and
keeps the exported file. If a separate Beta 1 recorder is still running,
use **Settings → Storage → Update recorder** when idle before editing clips.

## Artwork, waveform and theme

The build stages all 37 logos at up to 256 pixels on their longest side.
Gio decodes them on demand. The original artwork stays at full resolution.
Live peaks are measured before volume and mute, using two bytes per 20 ms
packet (about 176 KiB for 30 minutes). Saved audio is scanned on a cancellable
background reader into 1,024 peak bins. Long files may take time to populate.
The waveform is an amplitude overview, not a spectrum or a loudness meter.

The palette button cycles between Omarchy (when detected), Dark and Light.
Gio reads `$XDG_STATE_HOME/omarchy/current/theme/colors.toml` once a second,
defaulting to `~/.local/state`, with a legacy config-directory fallback.
A missing or malformed update preserves the last working palette. Only
colours follow Omarchy. No desktop configuration is written. Theme overrides
last for the session.

## Phase 4E performance and recovery

[Results and limitations](phase4e.md) · [Run measurements](phase4e.json)

Use the dependencies and two-second MP3 fixture described below. Sway
switches workspaces. Plasma uses a temporary KWin script in the isolated
session to minimize and restore just the test window by PID.

```sh
export YAKKER_MP3="$PWD/tools/ci/tone.mp3"
for desktop in sway plasma; do
    YAKKER_HIDE=1 tools/desktop/compositor.sh "$desktop" python3 \
        tools/desktop/stability.py build/desktop/yakker-gio "$YAKKER_MP3" 120 || exit 1
done
YAKKER_HIDE=1 YAKKER_COMPACT=1 YAKKER_STAY_LIVE=1 tools/desktop/compositor.sh sway \
    python3 tools/desktop/stability.py build/desktop/yakker-gio "$YAKKER_MP3" 150
tools/go-player/build.sh
python3 tools/go-player/audit.py --all --rewind 10
for codec in mp3 aac; do
    python3 tools/go-player/soak.py "build/go-player/tone.$codec" --windows 12 || exit 1
done
python3 tools/go-player/recording_audit.py --playback
dbus-run-session -- python3 tools/go-player/recovery.py
python3 tools/go-player/network.py
```

The [engine notes](../go-player/README.md) cover audio fixtures, isolated
network namespaces and test dependencies. Run the live audit with network
access. The remaining checks use local fixtures.

## Phase 4D Linux checks

[Measurements and limitations](phase4d.md) · [Raw samples](phase4d.json)

The desktop harness starts private Wayland and D-Bus sessions. The GNOME and
Plasma modes need bubblewrap, a render node and the corresponding Arch desktop
packages. Hyprland mode uses a virtual KWin parent and Omarchy's Tokyo Night
theme. Use a two-second, tag-free 128 kb/s MP3 as described below. Run from
the repository root with a checkout visible outside /tmp and /run, which
are private mounts inside the full shells.

```sh
export YAKKER_MP3="$PWD/tools/ci/tone.mp3"
for desktop in hyprland gnome plasma; do
    YAKKER_FRAME_TIMING=1 tools/desktop/compositor.sh "$desktop" \
        python3 tools/desktop/compare.py "$YAKKER_MP3" gio gio || exit 1
    tools/desktop/compositor.sh "$desktop" python3 tools/desktop/stability.py \
        build/desktop/yakker-gio "$YAKKER_MP3" 120 || exit 1
done
# Uses the current systemd user manager and a temporary library.
python3 tools/desktop/service-smoke.py
# Uses a private Sway session with Quickshell and the Omarchy shell modules.
YAKKER_TEST_COMPANION=1 APPIMAGE_EXTRACT_AND_RUN=1 \
    tools/desktop/smoke.sh build/desktop/Yakker-x86_64.AppImage
```

For locally staged dependencies set `YAKKER_QA_PREFIX` to their absolute
`usr` directory with schemas compiled. The GNOME paths target Mutter 51.
Use `mutter` or `kwin` for compositor-only checks.

## Phase 4C verification

The packaged player ran under isolated Sway with software graphics, a private
session bus, a local MP3 stream and timed silent output. Tests covered media
controls while hidden, recording growth after closing the window, and Opus
finalization. A separate native GTK portal test opened the folder picker.
Service tests use a temporary home, simulated systemctl and a real copied
recorder process. They exercise a failed start, retry, digest check, disable
and schedule preservation. See Phase 4D for subsequent desktop tests.

```sh
# From the repository root, with a raw 128 kb/s MP3 fixture
export YAKKER_MP3="$PWD/tools/ci/tone.mp3"
dbus-run-session -- env YAKKER_TEST_BUS=1 tools/desktop/build.sh gio-test
APPIMAGE_EXTRACT_AND_RUN=1 tools/desktop/smoke.sh build/desktop/Yakker-x86_64.AppImage
```

The smoke test needs Sway, swaymsg, Python 3, dbus-run-session and gdbus.
Only set YAKKER_TEST_BUS inside a disposable bus. Tests temporarily claim the desktop portal and file manager names there.

## Phase 4B checks and limits

The stripped Linux amd64 build measured 16,418,184 bytes (15.66 MiB).
In isolated Sway with silent timed output, a live station exercised manual
recording, live and saved clip export, source navigation, 1.25× playback,
bookmark recall after restart and weekly rule creation and suspension with
a separate recorder. The desktop and engine race tests, recording suite
and Gio vet passed. The historical results below predate these changes.

The prototype still uses system graphics libraries and stages CLI adapters
in the build directory. Clip editing can hold about 22 MiB of decoded audio.
Decoding and export can briefly block the window. Program titles depend on
ICY metadata. Use `tools/desktop/build.sh gio fyne` to build both comparison targets.

## Repeat the checks

```sh
tools/desktop/build.sh test
# For the loopback test and benchmark use a raw 128 kb/s MP3 without tags.
export YAKKER_MP3="$PWD/tools/ci/tone.mp3"
YAKKER_MP3="$YAKKER_MP3" tools/desktop/build.sh test
# Run inside a dedicated Sway session, with swaymsg available.
LIBGL_ALWAYS_SOFTWARE=1 GSETTINGS_BACKEND=memory FYNE_SCALE=1 \
    python3 tools/desktop/compare.py "$YAKKER_MP3"
```

The tone file is a local lab artifact. Supply any equivalent MP3 or generate
one for testing with `sox -n -r 44100 -c 2 -b 16 -t wav - synth 2 sine 440 | lame -b 128 -t - tone.mp3`.
No audio utility is used at runtime. The optional integration test uses a
loopback HTTP server with a paced stream, null audio output and isolated data.
It records while playing, rewinds, returns live, stops capture, opens the saved
file, seeks and switches stations. The default test also checks mute, gain,
schedule validation, creation and cancellation.

## Measurement method

The harness polls Sway for the process's first mapped window, samples Linux
smaps_rollup and CPU ticks at 5 Hz and checks rendered frame counters before
and after rewind. Each fresh process waits six seconds, tunes, plays for eight
seconds, expands and seeks halfway back, then plays six more seconds.
CPU is a percentage of one logical core. PSS apportions shared pages. RSS
counts them in full. Startup includes process launch and compositor polling,
with a warm file cache. Both builds use stripped Go binaries and OpenGL.

## Phase 4A Linux results, 2026-12-16

Two runs per final binary on isolated Sway, native Wayland at 100%, software
graphics, a paced 128 kb/s MP3 stream over loopback and miniaudio null output.
Values below average the two runs in results.jsonl. Early measurements were
repeated after correcting window sizing. Both UIs continued rendering audio
after rewind in every run.

| Metric | Gio | Fyne |
|---|---:|---:|
| Executable (MiB) | 14.26 | 26.20 |
| gzip -9 equivalent (MiB) | 5.76 | 12.34 |
| First mapped window (ms) | 105.50 | 229.50 |
| Idle RSS (MiB) | 158.29 | 221.75 |
| Idle PSS (MiB) | 92.32 | 137.24 |
| Idle CPU (%) | 1.37 | 1.23 |
| Live RSS (MiB) | 195.13 | 225.76 |
| Live PSS (MiB) | 128.99 | 140.96 |
| Live CPU (%) | 5.70 | 6.25 |
| Expanded RSS (MiB) | 218.86 | 249.23 |
| Expanded PSS (MiB) | 151.58 | 163.30 |
| Expanded CPU (%) | 7.20 | 7.03 |

Gio wins on file size and startup. CPU samples are too short to call a clear
winner. Both exceed the early memory goals here. Software graphics include
driver and shader costs. Repeat on hardware before budgeting memory, including
a full 30-minute buffer, minimized playback and a populated library.

Gio 0.10.3 needed a local Wayland fix to refresh EGL when expanding the
window. The guarded edit in wayland.py touches only a staged copy. Check
upstream before adopting it long term. Fyne 2.8.5 needed a post-map resize
to avoid initial clipping at 150% scale. Both compact layouts were visually
checked at 150% and both expanded layouts at 100%.

This does not establish screen reader compatibility, full keyboard operation,
real speaker output, battery life, GNOME/KDE or Windows/macOS support.
