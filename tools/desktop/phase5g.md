# Phase 5G • Background playback endurance

## Try the Linux preview

Run the x86-64 AppImage with `-split` to open the player. Closing the
window exits its Gio process and keeps the engine running, even when idle.
Run Yakker again with the same library to bring the window back. Start
with `-background` to skip the first window. To exit the hidden player,
run Yakker with `-quit-background`. Stop active local recordings first.
Quitting ends local scheduling. A separately managed login recorder has
its own lifetime.

The normal Linux launch still uses one process unless the same library
already has a split owner. Keep using the normal launch if you want
closing the window to quit. The preview uses the desktop session bus and
MPRIS Raise and Quit. It creates no Linux tray icon or login entry. If
the session bus or the Yakker MPRIS name is unavailable at startup, it
falls back to a foreground window. Save editor work before closing.
The new window loads saved settings and the owner's playback state.
Unfinished forms and navigation are local to the previous window.

The owner and window use the same executable and private inherited
pipes, as on [Windows in Phase 5F](phase5f.md). The parent keeps the
decoder, device, rewind file, media controls and local scheduler. The
Linux MPRIS recording count remains available to Quickshell when the
GUI is gone. A library-specific D-Bus name lets a fresh launch find
the right owner without publishing its directory.

## Run the Windows checks

Extract the Windows x64 test ZIP into its own directory. Run
`windows-qa.cmd` for the regular suite. Run `windows-qa.cmd endurance`
for a silent 35-minute playback and recording test on a local stream.
Set `YAKKER_WINDOWS_SOAK` to a duration such as `8h` first for a longer
run (minimum 1 minute, maximum 11 hours). Keep the session awake.
The harness deliberately terminates its own test GUI once. It then
restores the player repeatedly and interrupts the playback connection
while an independent recording continues. The log includes recording
growth, process counts, memory, CPU, frame totals and a final check that
the saved recording reopens. Each invocation replaces
`windows-results.txt`, so save a copy between runs.

The optional `windows-qa.cmd audio` check plays a tone on the selected
device. Lower volume before starting. Native Windows validation should
also cover sleep and wake, switching endpoints, physical media keys,
Explorer tray restart, and Task Manager memory with and without a window.

## Repeat the Linux comparison

Use a clean build of [the Phase 5F revision](phase5f.md) at `4aaea35`
for the baseline. Run the following from the repository root with the
two binary paths and a two-second 128 kb/s MP3 fixture set in the shell.
The Sway harness uses a temporary home, private D-Bus session, loopback
stream and timed silent output. Its elapsed times are real time.

```sh
tools/desktop/compositor.sh sway python3 -Bu tools/desktop/endurance.py \
  "$BASELINE" "$YAKKER_MP3" --seconds 1950 --history disk --drop 300
tools/desktop/compositor.sh sway python3 -Bu tools/desktop/endurance.py \
  "$PLAYER" "$YAKKER_MP3" --seconds 1890 --history disk --drop 300 --split
tools/desktop/compositor.sh sway python3 -Bu tools/desktop/endurance.py \
  "$PLAYER" "$YAKKER_MP3" --seconds 1200 --history disk --drop 30 --split
tools/desktop/compositor.sh sway python3 -B tools/desktop/linux-split.py \
  "$PLAYER" "$YAKKER_MP3"
```

The last check also runs under `hyprland`, `gnome` and `plasma` with
the [isolated desktop prerequisites](README.md). It starts without a
window, relaunches twice, rejects a quit while visible and kills only
the verified test GUI through a PID file descriptor. Pause and play must
still work through MPRIS on the original connection.

To test scheduling, use the staged Gio tests with absolute paths for
the player and fixture, and an isolated session bus.

```sh
export YAKKER_LINUX_QA_EXE="$PLAYER" YAKKER_MP3
YAKKER_TEST_BUS=1 dbus-run-session -- tools/desktop/build.sh gio-test
```

The scheduled test waits for MPRIS to report zero, one and then zero
active recordings. It verifies that quit fails while recording and
reopens the temporary library after a clean shutdown.

## Test environment and limitations

The [measurements](phase5g.json) use MiB, with CPU expressed as a percentage
of one logical core. Linux figures are median process RSS and proportional
set size from procfs. CPU is the change in CPU seconds divided by elapsed
wall time across the sample window. Visible RSS sums both processes and
counts shared pages twice. Tests overlapped on one host, so small CPU
differences are noise. The temporary cache was on tmpfs. The 28,917,760-byte
rewind file consumes system memory there, outside process RSS. This checks
file-backed rewind behavior, excluding physical drive wear and latency.

No native Windows machine or configured Windows VM was available. Wine
11.23 ran the x64 player under Xvfb with software graphics. Windows figures
are Linux host samples of the owner only, every ten seconds after startup.
They exclude GUI children during brief restores and Wine helper processes.
The tests use local synthetic audio with a silent device. Hardware output,
real network transitions, sleep and wake and overnight reliability remain
open field checks.

## Results

| Linux expanded player | Visible RSS at 10 s | Background median RSS | Background median PSS | Background CPU |
| --- | ---: | ---: | ---: | ---: |
| 5F on another workspace | 174.5 | 202.1 | 157.9 | 2.05% |
| 5G with GUI closed | 194.8 | 25.6 | 22.15 | 2.06% |

From 63 to 1,803.5 seconds the new design saved 176.5 MiB of median RSS
(87%). It cost 20.3 MiB of summed RSS at the initial visible sample.
The comparison is between two ways of keeping playback alive. Closing
the original Linux window would have ended playback. Both tests recovered
from six disconnects, played from almost 1,800 seconds behind live,
returned to live and restored the window. The 31.5-minute split run
held nine owner file descriptors and stayed below 26 MiB in background
samples. A second split prototype passed 32.5 minutes.

The packaged build adds a startup lock around MPRIS registration after
those full-ring tests. Its 20-minute stress test passed 38 disconnects
at 30-second intervals, with 25.5 MiB median background RSS. It also
passed two GUI crash and relaunch cycles per desktop on Sway, nested
Hyprland with the Omarchy theme, GNOME Shell and KDE Plasma. The hidden
scheduler test reopened 69.96 seconds of audio. AppImage extraction,
binary comparison, launcher installation and removal all passed.
The Linux executable grew from 17,918,120 to 18,234,536 bytes.
The AppImage is 7,690,744 bytes.

| Windows under Wine, simultaneous playback and recording | Median owner RSS | Owner CPU | Outcome |
| --- | ---: | ---: | --- |
| 5F | 57.01 | 5.52% | Interrupted after 34 minutes |
| 5G | 58.26 | 5.54% | Passed 24 minutes |

The 5F test session ended with status 143 and a broken X connection
before the planned 35-minute finalization. The cause is unconfirmed.
Opening that test library with 5G recovered 2,041.79 seconds as partial
audio. An independent FFmpeg decode of the entire retained Opus file
completed without error. The original loopback station was already
offline during recovery.

The packaged 5G run rendered 69,487,680 frames and reopened a playable
1,437.96-second recording after four playback reconnects. The broad
Windows suite passed 150 top-level tests with seven skips. The overlapping
extracted kit passed all 27 checks and the separate endurance mode.
The Windows x64 player is 16,326,656 bytes and the ZIP is 6,999,565 bytes.
Linux race tests for recording, engine and Gio passed along with vet,
portable builds and Windows and Darwin Go compile and dependency checks.
