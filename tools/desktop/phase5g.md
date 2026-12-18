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
