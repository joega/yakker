# Phase 5B • Windows x64

Extract the ZIP and launch `Yakker.exe`. Use Ctrl+E to open the station
browser, select a station and press Play. The build includes all 37 stations
and their artwork. It uses Windows audio and graphics APIs and requires no
separate media player, codec pack or WebView. It is an unsigned development
build. Windows may display a publisher warning.

Continuous rewind defaults to 30 minutes. The private, exclusive file in
`%LOCALAPPDATA%\yakker` uses Windows delete-on-close. A cache failure falls
back to memory. Set `YAKKER_REWIND=memory` to opt out of disk storage.
Preferences and favorites last for the session. Recording, saving clips,
schedules, media keys and background services remain outside this build.

## Rebuild from Linux

Use Go as specified by the modules, x86_64-w64-mingw32 GCC and binutils
(including windres), Bash, make, curl, tar, pkg-config, Python 3, rsvg-convert
and zip. On systems with a different MinGW layout, set `MINGW_NOTICE` to
the runtime notice file `COPYING.MinGW-w64-runtime.txt`. From the repo root run

```sh
tools/desktop/windows.sh test
tools/desktop/windows.sh package
(cd build/windows && sha256sum -c *.zip.sha256)
```

The first build compiles pinned Opus and libopusenc sources into a Windows
prefix separate from Linux. Rerun `tools/go-player/windows-codecs.sh` after
changing compilers or codec options. The package includes the target's
dependency notices. Direct DLL imports were Kernel32 and Windows CRT APIs.

## Reproduce the checks

Use a disposable Wine prefix, Xvfb with xauth, and a short 128 kb/s MP3.
The fixture is local test data. The station audit connects to live streams
and uses system libopus to check exported samples independently.

```sh
export WINEPREFIX="$PWD/build/windows/qa-prefix"
export WINEDLLOVERRIDES="mscoree,mshtml="
xvfb-run -a python3 -B tools/desktop/windows-smoke.py \
  build/windows/Yakker-2.0.0-rc.5+phase5b-windows-x64.zip build/go-player/tone.mp3
xvfb-run -a python3 -B tools/go-player/disk_audit.py --wine --output build/windows
xvfb-run -a env YAKKER_DISK_SOAK=1 wine build/windows/engine.test.exe \
  -test.run '^TestDiskFullRingSoak$' -test.v -test.timeout 20m
```

The smoke test uses timed silent output. To exercise a sound device on a
Windows machine, copy the desktop test executable and fixture and run in
PowerShell with the output volume low. This plays a test tone.

```powershell
$env:YAKKER_MP3 = (Resolve-Path .\tone.mp3).Path
$env:YAKKER_TEST_DEVICE = '1'
.\desktop.test.exe -test.run '^TestWindowsLivePlayer$' -test.v -test.timeout 90s
```

## Linux-hosted results

The ZIP measured 6,733,065 bytes and the executable 15,661,568 bytes.
Wine 11.23 ran the Windows x64 binaries. The playback test exercised idle
selection, forced EOF and reconnect, volume, mute and restore, rewind,
return to live and switching stations while playing. A separate run routed
Windows audio to a private virtual sink and captured a nonzero peak of
5,820 in signed 16-bit PCM. This verifies output through Wine. Physical
Windows speakers, endpoint changes, suspend/resume, GPU drivers and
SmartScreen behavior still need real Windows testing.

All 37 stations passed short live checks, including a ten-second cold seek
and independent decoding of a two-second Opus sample. The engine export
was used for validation only. Linux Gio, playback-only tests, four platform
compile checks and AppImage packaging also passed.

The extracted ZIP passed checksum validation, launched compact, rendered
376,800 frames before expansion and seek, reached 665,280 frames and
exited cleanly. The Windows suites passed 46 top-level tests. Six tests
require persistent library support. The two opt-in engine checks ran
separately. WBZ-FM and KUOW also passed cross-page replay checks.

The accelerated stress test processed 21,693.84 seconds of synthetic
audio in 143.23 seconds. All 12 wraps of the 30-minute disk ring matched
the in-memory reference. The file stayed at 28,917,760 bytes with no
fallback. Wall-clock endurance remains a separate test.
