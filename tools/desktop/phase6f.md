# Startup, CPU and endurance checks

[Phase 6E](phase6e.md) showed higher CPU in some short Mac samples.
The earlier ready marker runs before the initial layout. In Phase 6D
that excludes system font discovery. In 6E the two bundled faces are
parsed before that marker. Comparing just that signal misses work done
on opposite sides of the measurement boundary.

The [native comparison](https://github.com/joega/yakker/actions/runs/50364893057)
uses the same benchmark code and first-frame marker in the candidate
and a temporary build of the pinned Phase 6D reference. Only the staged
reference is instrumented. The new marker runs after Gio accepts the
first frame. It cannot measure physical display latency. The candidate
has the Phase 6E font and artwork changes. Normal playback timing is
unchanged.

## Linux

Both 35-minute [Sway tests](endurance.py) used the packaged player's
binary and a paced local MP3 with timed silent output. Run inside a
private compositor with `--seconds 2100 --drop 300 --history disk`,
then repeat with `--split`. The first hides an expanded window on
another workspace. The second closes the GUI process and restores it
from the background owner. The tests ran concurrently.

| Mode | Seconds rendered | Oldest seek (seconds behind live) | CPU, one core | Peak RSS MiB |
|---|---:|---:|---:|---:|
| Hidden workspace | 2094.2 | 1799.94 | 2.12% | 151.1 |
| GUI closed and reopened | 2094.1 | 1799.93 | 2.14% | 165.8 |

Each test recovered six times and verified playback after short and
full-depth seeks and a return to live. Disk storage stopped growing at
28,917,760 bytes. The split owner used 25.9 MiB RSS at 34 minutes.
The peak includes the software-rendered window and can count shared
pages twice. Linux race tests, vet, portability checks, AppImage
extraction, launcher installation and removal passed. The extracted
binary matched the one exercised above.
