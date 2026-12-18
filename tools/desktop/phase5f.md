# Phase 5F • Windows GUI process separation

Extract the unsigned Windows x64 ZIP. Run `Yakker.exe` normally or run
`Yakker.exe -background` to start in the notification area. No service,
installer, additional executable or login registration is required.

The first process owns the tray, media keys, audio device, decoder, rewind
history, settings, library lock and scheduler. It starts a second instance
of the same executable for the Gio window. They exchange playback state,
commands and recording requests over inherited anonymous pipes. Audio
rendering continues independently of the GUI. The editor can request a
bounded live clip with decoder preroll and send preview audio back to the
owner. An open window therefore has two entries in Task Manager.

## Closing and restoring

- **Hide to tray** closes the GUI process. The window close button keeps
  Yakker in the tray for active playback (including pause), recording,
  enabled schedules or **Always close to tray**. An idle window otherwise
  exits. Use **Quit Yakker** to end the session.
- Show Yakker from the tray or launch it again to attach a new window.
  Expanded mode and playback state survive an ordinary hide. Window-local
  navigation and form drafts reset. The GUI asks before discarding an
  open clip or schedule editor. A crashed window loses unsaved edits.
- The tray owner clears previews when the GUI exits. A failed GUI can be
  reopened from the tray. If the tray cannot start, Yakker uses its
  single-process window. As in [Phase 5E](phase5e.md), background jobs
  require an awake, signed-in session. Quit ends scheduling.

## Comparison

Both packaged x64 executables ran the same seven-state test with a local
128 kb/s MP3, silent audio device, Wine 11.23, Xvfb and software graphics.
These are Linux host measurements. No physical Windows PC or configured
Windows VM was available. Native GPU, audio hardware, memory and CPU
behavior still require Windows validation.

| State | 5E RSS MiB | 5F RSS MiB | 5E CPU % | 5F CPU % |
| --- | ---: | ---: | ---: | ---: |
| Playback after hiding | 252.94 | 51.47 | 6.18 | 5.44 |
| Manual recording after closing | 255.18 | 53.33 | 2.53 | 1.72 |
| Direct tray idle | 49.55 | 46.98 | 0.27 | 0.28 |
| Direct tray playback | 53.11 | 51.53 | 4.59 | 4.87 |
| Direct tray scheduled recording | 53.34 | 51.49 | 1.43 | 1.15 |
| Visible idle | 249.46 | 290.74 | 3.66 | 3.91 |
| Visible compact playback | 251.85 | 295.30 | 8.16 | 8.16 |

The closed-window saving was about **201 MiB** during playback and
**202 MiB** during recording. The visible player cost an extra 41–43 MiB
in summed RSS. RSS counts shared pages in both processes. For context,
visible playback proportional set size (PSS) measured 147.36 MiB in 5E
and 182.73 MiB in 5F. PSS varies with other processes sharing those pages.

Samples cover the player processes only. The driver verifies the window
PID and waits for the child to disappear before sampling the tray. The
Linux sampler sums RSS, PSS and CPU across the expected processes every
150 ms. Reported RSS is the median inside each four-second interval.
CPU is the change in process CPU time as a percentage of one logical core.
Small differences are noisy. This short comparison does not measure a
full 30-minute ring or prolonged use.

The executable grew from 15,862,784 to 16,324,608 bytes and the ZIP from
6,825,770 to 6,998,966 bytes. The measured executable matched both archives.

## Reproduction

See the [build prerequisites](phase5b.md). Keep the previous ZIP in the
build directory. On a dedicated Linux display with an isolated Wine prefix,
run the following from the repository root.

```sh
tools/desktop/windows.sh test
tools/desktop/windows.sh package
tools/desktop/windows-qa.sh
export WINEPREFIX="$PWD/build/windows/qa-5f"
export WINEDLLOVERRIDES="mscoree,mshtml="
for phase in 5e 5f; do
  dir="build/windows/compare-$phase"
  unzip -oq build/windows/*phase${phase}-windows-x64.zip Yakker.exe -d "$dir"
  xvfb-run -a python3 -Bu tools/desktop/windows-tray-performance.py "$dir/Yakker.exe"
done
```

For Windows, extract the separate test kit to a writable local directory.
Run `windows-qa.cmd` from Command Prompt. It replaces `windows-results.txt`
in that directory. The results include combined native working set,
private memory and CPU. Use `windows-qa.cmd audio` at low volume to include
an audible output test. To require a separate UI and exercise recovery
from forced GUI termination in the disposable test player, use the following.

```cmd
set YAKKER_QA_SPLIT=1
set YAKKER_QA_GUI_CRASH=1
windows-qa.cmd
```

## Verification on the build host

- 150 top-level Windows tests passed under Wine. Six skipped entries
  cover a subprocess helper, three packaged scenarios run separately,
  the full-ring soak and the live station check.
- All 27 checks in the overlapping extracted test kit passed with split
  mode and forced GUI exit enabled. The expected child exit status 1
  appeared during the deliberate crash. Six hide/restore cycles and
  recovery from the forced exit used one continuous stream connection.
  Manual and scheduled recordings reopened as playable.
- A pipe test detached and reattached a client to a paused disk-backed
  stream, checked position, volume, mute and favorites, then previewed,
  exported and replayed a clip at a changed speed.
- The packaged benchmark rendered 666,240 frames through expansion and
  seek. Linux engine, recording and Gio race checks, platform checks,
  vet and archive checksum verification passed.
