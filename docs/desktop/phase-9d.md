# Phase 9D · KWin suspension and recovery

The [9C timeouts](phase-9c.md) exposed two problems. The virtual compositor
could pick up the host's login state, and the player could stop processing
window events behind a lock screen. Both affected the published 2.0 player
and the 9B build.

## What happened

Virtual KWin 6.8.3 started its own screen locker. The test window received
xdg-shell states 4 (activated) and 9 (suspended) together. The benchmark
advances on redraws, so it could no longer reach the next test phase.
We confirmed the locker was active through the private ScreenSaver service.
Giving KWin the isolated D-Bus connection for system services allowed both
unchanged executables to complete playback, expansion, rewind and exit.
An unattended session also has its own KDE idle timer. The [test
launcher](../../tools/desktop/compositor.sh) sets `Autolock=false` only
in the temporary KWin or Plasma test home. Neither the system bus change
nor the idle timer setting ships as part of the application.

There was a separate client problem. An already queued frame could reach
EGL after the compositor suspended the window. Gio asked EGL to disable
its own wait before the draw surface was current. A protocol trace showed
Mesa requesting a frame callback and a Go stack dump showed the UI thread
blocked inside `eglSwapBuffers`. The playback process could still answer
media commands and play audio. The published binary failed to exit within
eight seconds of a Wayland close request in the locked-launch test.

The [Linux Wayland build patch](../../tools/desktop/wayland.py) sets the
swap interval once after making the surface current and skips presentation
of a queued frame if the surface has since been suspended. Gio still paces
visible redraws. On resume, the next configure redraws the window. A repeat
trace showed the new build acknowledging subsequent configurations and
returning to its event loop. No settings on the login desktop are changed.

## Verification

The extracted AppImage player matched the tested binary byte for byte.
The package passed extraction, library compatibility, launcher registration
and widget install and rollback checks. All 109 Linux desktop tests passed
with the Go race detector.

| Test | Virtual KWin 6.8.3 | Full Plasma 6.8.3 |
| --- | --- | --- |
| Expanded player minimize, restore and desktop switch | Pass | Pass |
| Compact player minimize, restore and desktop switch | Pass | Pass |
| Start behind lock, play and close via Wayland | Pass | Pass |
| Two GUI crash and relaunch cycles on a single stream | Pass | Pass |

Each window size also completed ten rapid minimize and desktop round trips
per environment. The steady tests counted surface commits and checked the
audio frame counter independently. Hidden windows stopped submitting frames
after the animation settled. Playback continued, then fresh commits arrived
on return. Separate checks covered locking after playback started on Plasma
and compact locked launches with Mesa's vblank override set to 0 and 3.

Two-minute Plasma, Hyprland and Sway runs each recovered three forced
stream disconnects, paused, rewound five seconds while hidden and resumed.
Hyprland and Sway accepted keyboard input after restore. GNOME passed
compact and expanded playback with rewind. The packaged Omarchy widget
recovered its recording and live bookmark after a Quickshell restart and
saved a playable 5.03-second clip.

## Unattended playback

The third long run initially timed out near the five-minute mark. A control
virtual display with KDE defaults reported unlocked at 296 seconds and
locked at 301. The isolated test configuration stayed unlocked through all
four launches, including the final check after the last process exited.

The [four samples](phase-9d-kwin.jsonl) used one virtual KWin session,
AMD graphics, fresh library directories, 30 seconds per playback mode and
the order 2.0, 9D, 9D, 2.0. The table averages each pair of CPU readings
(percent of one logical core) and per-run median RSS.

| Player | Compact CPU | Compact MiB | Expanded CPU | Expanded MiB |
| --- | ---: | ---: | ---: | ---: |
| Published 2.0 | 2.31% | 99.5 | 2.79% | 105.4 |
| Phase 9D | 2.29% | 98.3 | 2.80% | 104.1 |

Other QA jobs overlapped some samples. The small differences are within
run-to-run variation. All four completed the midpoint rewind and rendered
over 3.45 million audio frames per launch.

## Reproduce on Linux

Use a staged executable or the binary extracted from an AppImage.
The [KDE check](../../tools/desktop/kde-recovery.py) requires a private
virtual KWin and checks its process and log before scripting it. The
locked variant additionally verifies that the virtual KWin process owns
the ScreenSaver service. It exits with the temporary display still locked.

```sh
exe="$PWD/build/desktop/yakker-gio"
for desktop in kwin plasma; do
    for mode in full compact locked; do
        set --
        if [ "$mode" != full ]; then set -- "--$mode"; fi
        tools/desktop/compositor.sh "$desktop" python3 -B \
            tools/desktop/kde-recovery.py "$exe" "$@" || exit 1
    done
    tools/desktop/compositor.sh "$desktop" python3 -B \
        tools/desktop/linux-split.py "$exe" tools/ci/tone.mp3 || exit 1
done
```

These checks use a local MP3, timed silent output and isolated Wayland
sessions. The full Plasma check also starts plasmashell. The locked launch
tests responsiveness under cover. No credentials are entered. Unlock on
a physical KDE session, physical audio devices, laptop sleep and other
GPU drivers remain field checks.
