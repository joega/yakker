# Phase 5H • Background playback and Linux tray

Open **Settings → Listening** in the expanded player. The bottom row
controls what happens when the window closes.

| Choice | Behavior |
| --- | --- |
| Exit (default) | Run one process and quit on close. |
| Keep if busy | Keep the engine when playing or paused, recording locally, or waiting for an enabled local schedule. Exit if idle when closed. |
| Always keep | Leave the engine running even when idle. |

Restart once after enabling background playback from the default player.
Changes within a split session take effect on its next close. An active
local capture keeps a split owner alive even if the preference changes
to Exit. A separately managed login recorder continues independently.
Busy is checked when closing the window. Stopping playback later does
not automatically quit the owner.

Relaunch the same library to reopen it. Use **Quit now** and confirm
in Listening to end a split session. The tray and `-quit-background`
can also quit a hidden owner. Stop active local captures before quitting.
Quitting stops future local schedules. Save edits before closing the GUI.
The `-split` and `-background` flags override the close policy for that
launch only. The latter starts hidden.

The owner publishes a StatusNotifierItem icon and DBusMenu on the
session bus. Primary activation restores the window, secondary activation
toggles playback, and vertical scrolling adjusts volume. The menu has
Show, Play/Pause, Previous station, Next station, Stop playback and Quit.
The tooltip includes playback and recording status. A restarted watcher
can register the same item again. With no compatible tray host, including
GNOME sessions without an indicator extension, relaunch and MPRIS remain
available. Without the session bus or Yakker MPRIS name the player falls
back to a foreground window. No shell configuration or autostart changes
are made.

## Visible memory

Median RSS in MiB for the packaged Linux executable using a local 128 kb/s
MP3 and silent device. The split columns sum the owner and the visible
expanded GUI. Shared pages can count twice. Desktop pairs ran concurrently
on the same host, with 5G followed by 5H in each session.

| Desktop | 5H compact, default | 5H expanded, default | 5G split | 5H split |
| --- | ---: | ---: | ---: | ---: |
| Hyprland with Omarchy theme | 107.75 | 112.70 | 157.15 | 133.11 |
| GNOME Shell | 105.54 | 109.90 | 150.18 | 127.29 |
| KDE Plasma | 105.70 | 110.74 | 150.10 | 126.72 |

[graphics.py](graphics.py) covers the default player. [linux-visible.py](linux-visible.py)
samples both processes 20 times over five seconds after six seconds of
warmup. Run it through compositor.sh with the fixture and both binary paths.
It verifies delivered frames before accepting a result. The tests are
short, and memory depends on compositor, fonts and driver. The separate
[controlled icon comparison](phase5h-memory.md) attributes about 18–19 MiB
of expanded savings to avoiding a large font fallback.

## Validation

- [linux-background.py](linux-background.py) uses a private Sway seat to
  click settings, cold-launch each policy, close idle windows, restore
  paused playback and confirm Quit now.
- The private tray test checks the wire protocol, actions and watcher
  restart. A separate Plasma session registered the packaged player before
  and after restarting its watcher and returned the six-item menu.
- The AppImage is 7,711,224 bytes. Packaging verifies extraction, embedded
  binary equality, launcher installation and removal in temporary storage.

## Overnight run

[overnight-5h.sh](overnight-5h.sh) runs the frozen 5G and 5H split players
in independent Sway sessions with disk rewind, periodic disconnects and
oldest-audio seeks. In parallel the unchanged Windows 5G test kit runs
under Xvfb in a private Wine prefix with simultaneous recording, repeated
GUI disposal and stream interruptions. Use `--smoke` for a short rehearsal.
The full run takes eight real hours plus setup and teardown. A named
directory under build/desktop/5h prevents duplicate starts and preserves
logs and individual exit codes. A successful rehearsal does not establish
overnight reliability or native Windows behavior.

Two short rehearsals passed, including one on the final packaged binary.
The latter reopened 66.30 seconds of recorded audio under Wine. Both
Linux builds restored the window and returned to live after rewind.
Gio race checks including hidden scheduling, vet, portable tests and Go
compile checks for macOS and Windows on amd64 and arm64 also passed.
