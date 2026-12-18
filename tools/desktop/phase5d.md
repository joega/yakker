# Phase 5D • Windows x64

Extract the unsigned player ZIP and run `Yakker.exe`. The [Phase 5C library
and settings](phase5c.md) carry forward. Windows may warn about the publisher.

## Using the Windows desktop

- Use the native pickers for the recording folder, clips and backup files.
  Use local storage. Choosing a destination leaves the final save to Yakker.
  Existing clips stay protected. Reveal opens Explorer with the item selected.
- Left-click the tray icon to show Yakker. Right-click for playback, previous
  or next station, record or stop the selected station, hide, show and quit.
  The tooltip includes the number of active recordings.
- Closing the window keeps Yakker in the tray during recording or while any
  schedule is enabled. Otherwise closing exits by default. Settings → Storage
  has **Always close to tray**, **Recording alerts** and **Include starts**.
  Windows notification preferences can suppress balloons.
- Launching again with the same library restores the running player.
  Use `Yakker.exe -background` for a hidden launch. The window remains
  accessible if tray registration fails. Quit asks before stopping active
  recordings. Quitting also stops the scheduler.
- Background recording runs inside the signed-in player's process. Keep
  Windows awake and Yakker running. This build installs no service or login
  task and cannot record through sleep, shutdown or sign-out.
- Verify the time zone in the schedule editor. New schedules default to the
  IANA reference zone for the Windows time zone key, with a valid TZ override
  taking priority and UTC as fallback. Regional exceptions and manually
  disabled daylight saving may need an explicit zone. Existing rules keep
  their saved zone. Time zone rules ship in the executable.
- Play/pause, stop and station navigation use focused media commands and
  register global media keys during playback, including pause. Other apps
  may own those keys. Windows keeps volume and mute.

## Windows hardware check

Extract the separate test ZIP to a writable local folder. Run
`windows-qa.cmd` from Command Prompt on an interactive desktop. It runs the
packaged player with a synthetic local stream and temporary libraries,
opens and hides windows, exercises a tray popup and test notification, and
replaces `windows-results.txt` beside the script. Review paths before sharing.
Use `windows-qa.cmd audio` for an audible test after lowering the volume.
The shell tests report working set, private bytes and CPU as a percentage of
one logical processor over four seconds per state.

Physical Windows validation remains open. Check File Explorer selection,
notification visibility with Do Not Disturb on and off, headset controls
with another player open, normal and high DPI, sleep/wake, and a timed
recording during a locked session. Compare the test log with Task Manager
or Process Explorer. Task Manager generally normalizes CPU across processors.

## Linux-hosted validation

Wine 11.23, Xvfb, software graphics, silent playback and a local 128 kb/s
MP3. The Windows suite passed 146 top-level tests, including real shell
dialogs with Unicode paths and cancellation, Explorer reveal, synthetic
media input, tray re-registration and balloon submission. Five tests skipped
in that run include a child-process helper, two packaged-player scenarios
covered by the kit, a long rewind soak and a live station test. The extracted
kit passed all 25 checks, overlapping the broader suite. The manual and timed
tray runs reopened playable 6.40 s and 6.19 s recordings after restoring the
owner and stopping capture. The timed run exercised a one-off start with
pre-roll. The Linux Gio and recording race tests and platform checks passed.

| Player state | 5C RSS MiB | 5D RSS MiB | 5C CPU % | 5D CPU % |
| --- | ---: | ---: | ---: | ---: |
| Idle | 243.3 | 246.8 | 4.24 | 4.90 |
| Compact playback | 247.1 | 249.9 | 9.11 | 8.17 |
| Expanded playback | 255.3 | 257.8 | 12.05 | 11.42 |
| Hidden playback | — | 251.5 | — | 7.89 |
| Hidden manual recording | — | 253.5 | — | 4.22 |
| Hidden scheduled recording | — | 250.4 | — | 5.35 |

Linux /proc samples cover the Wine player process alone. RSS is the median
and CPU is a percentage of one logical processor. Visible comparisons used
16 samples spaced 200 ms apart. Hidden figures came from a separate shell
test run sampled every 150 ms for about 3.6 s per state. Both builds rendered
666,240 frames. Short samples vary with load. Hiding retains the Gio process.
Wine reported zero private bytes and much lower CPU through Win32 counters.
Use physical Windows measurements for budgeting.

The executable grew from 15,694,336 to 15,859,712 bytes and the ZIP from
6,747,876 to 6,825,178 bytes. Both ZIP checksums and the extracted player
matched. The player needs no separately installed Go, mpv or FFmpeg.

## Reproduction

Follow the [build prerequisites](phase5b.md). Use an isolated Wine prefix
and virtual display for shell and key input tests. FFmpeg generates the
synthetic fixture at build time.

```sh
tools/desktop/windows.sh test
tools/desktop/windows.sh package
tools/desktop/windows-qa.sh
export WINEPREFIX="$PWD/build/windows/qa-5d"
export WINEDLLOVERRIDES="mscoree,mshtml="
export YAKKER_TEST_TRAY=1 YAKKER_DIALOG_QA=1 YAKKER_REVEAL_QA=1 YAKKER_TEST_KEY_INPUT=1
xvfb-run -a python3 -B tools/desktop/windows-smoke.py \
  build/windows/*phase5d-windows-x64.zip build/windows/tone.mp3
xvfb-run -a python3 -B tools/desktop/windows-performance.py \
  build/windows/tone.mp3 build/windows/*phase5[cd]-windows-x64.zip
```
