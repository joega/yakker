# Phase 5C • Windows x64

Extract the player ZIP and run `Yakker.exe`. This unsigned development build
uses the same Go engine and Gio interface as Linux. It requires no media
player installation. Windows may display an unknown publisher warning.

## Using the library

- Ctrl+E opens the station browser. The player remembers the selected
  station by ID, volume, mute, theme, favorites, custom stations, replay
  buffer and recording duration. Restoring a selection leaves playback idle.
- Settings and indexes live under `%LOCALAPPDATA%\yakker-go`. The default
  audio folder is `%LOCALAPPDATA%\yakker-go\audio`. Settings → Storage accepts
  a different absolute folder path and storage limits. Use a local NTFS
  volume for the private library. The recorder requires exclusive ownership.
- Record and stop a stream from the player. Keep Yakker open during
  recordings and for schedules. There is no Windows background service.
- Ctrl+Shift+C opens the clip editor. Adjust the selection, then save the
  suggested file or enter a different absolute path ending in `.opus`.
  The configured folder is created on first save. Other parent folders must
  exist. Existing files are never replaced. The Clips tab lists saved audio.
  Windows uses text paths until a native file picker is available.
- The temporary rewind file is separate from the library. Closing the
  player releases rewind history and keeps saved audio.

## Testing on Windows

The optional test ZIP contains the console tests and a synthetic stereo MP3.
Extract it to a writable local folder. In Command Prompt run `windows-qa.cmd`.
It runs 16 checks in temporary libraries and writes `windows-results.txt`
beside the script. A new run replaces the previous log. The default output
is silent. To exercise the default sound device at low volume, run
`windows-qa.cmd audio`. The script pauses before playing a tone.
Review local paths in the log before sharing it.

On physical hardware, check a standard Windows account with a non-ASCII
profile name, a second launch while the library is open, restart and
replay, disk-space warnings and a removable audio destination. Check
headphones, sleep and wake during playback, plus recovery after terminating
a recording in a disposable library. Native NTFS permissions and hardware
audio still need verification on Windows.

## Build and repeat on Linux

Use the [Windows build prerequisites](phase5b.md). The optional test kit
uses FFmpeg only to generate its test tone. The player has no such dependency.
Use an isolated Wine prefix for each concurrent display.

```sh
tools/desktop/windows.sh test
tools/desktop/windows.sh package
tools/desktop/windows-qa.sh
export WINEPREFIX="$PWD/build/windows/qa-5c"
export WINEDLLOVERRIDES="mscoree,mshtml="
xvfb-run -a python3 -B tools/desktop/windows-smoke.py \
  build/windows/Yakker-2.0.0-rc.5+phase5c-windows-x64.zip build/windows/tone.mp3
xvfb-run -a python3 -B tools/go-player/disk_audit.py --wine --cross-page --output build/windows
```

The storage adapter creates private files with explicit Windows access
controls, rejects unsafe links and validates ownership on open. Data is
flushed before write-through publication. Existing audio names are protected
against collisions. The engine feeds Opus output into an already open file
to preserve Unicode paths. The Linux build retains its Unix locking and
automatic Omarchy palette.

## Verification on 18 December 2026

The Windows x64 player measured 15,694,336 bytes. The ZIP measured
6,747,876 bytes, up 14,811 bytes from Phase 5B. The optional diagnostic
kit is a separate download.

- Wine ran 136 top-level Windows tests across the desktop, recording and
  engine suites. The live test reopened an indexed clip in a child process
  under a Unicode path. The recording test closed and reopened the library
  before replay. Both tests passed five additional consecutive runs.
- All 37 live stations passed ten-second rewind and cross-page clip export
  with independent decoding of two seconds of non-silent Opus. No reconnect
  was observed during these short samples. Loopback tests forced recovery.
- The packaged GUI passed checksum verification, startup, playback,
  expansion, rewind and clean shutdown in a dedicated Wine prefix.
- The extracted test kit passed its 16 checks in silent mode under Wine.
  Linux race tests passed for the desktop, recorder and audio engine.
  The four Windows and macOS platform compile checks also passed.

These results came from a Linux host with Wine 11.23. No physical Windows
machine was connected. The [Phase 5B endurance run](phase5b.md) covered the
previous binary.
