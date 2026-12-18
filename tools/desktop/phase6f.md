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

## Native Mac results

Each hosted Mac ran 6D, 6F, 6F, 6D, with fresh data directories, the
same local stream and timed silent output. The table averages two launches
per build. CPU combines the owner and GUI in percent of one logical core,
using about 19 seconds idle and 29 seconds per playback mode per launch.
See the [individual measurements](phase6f.csv).

| Mac | Ready ms 6D → 6F | Submitted ms 6D → 6F | Idle CPU | Compact CPU | Expanded CPU |
|---|---:|---:|---:|---:|---:|
| Intel | 613 → 581 | 1289 → 602 | 2.13 → 2.13 | 4.66 → 4.88 | 5.36 → 4.71 |
| Apple Silicon | 552 → 600 | 735 → 666 | 1.33 → 1.13 | 2.22 → 2.91 | 2.97 → 3.09 |

The Apple Silicon ready signal came later while frame submission came
earlier. Intel's 6D submission times were 993 and 1585 ms, so the exact
speedup is uncertain. The earlier Intel expanded CPU increase did not
repeat. Apple Silicon compact CPU was higher in both candidate runs.
The GUI accounted for about 0.32 percentage points of the 0.70-point
increase and the owner for the rest. This warrants a physical Mac
power and CPU profile before making a battery-life claim. These data
do not isolate a specific rendering or audio routine as the cause.

## Native endurance results

The hosted test branch sets `YAKKER_DESKTOP_SOAK=1`. Normal main and
pull request builds retain their short smoke tests. The endurance stream
is a local paced MP3. The recorder has a separate continuous connection.
The forced stream failures exercise playback while recording continues.

- Windows x64 passed the 35-minute tray test with seven playback reconnects,
  a forced GUI failure before recording and repeated close and restore cycles
  during recording. The library reopened 2097.82 seconds of Opus audio.
  Six background samples spanned 14.86–15.17 MiB working set and
  53.18–53.38 MiB private bytes.
- Each Mac recovered eight playback disconnects. After 35 minutes of
  background recording, the harness reopened the window, terminated the
  verified GUI child and restored it while capture continued. Recovery took
  0.50 seconds on Intel and 0.61 seconds on Apple Silicon. Both files passed
  size and Opus header checks. The library marked both as partial because
  the test stopped them manually before the requested hour.

| Mac | Recording seconds | Median background RSS MiB | Background CPU % |
|---|---:|---:|---:|
| Intel | 2119.14 | 33.53 | 3.75 |
| Apple Silicon | 2119.35 | 45.27 | 3.30 |

## Integration assessment

The candidate passed the [Linux checks](https://github.com/joega/yakker/actions/runs/50364893004),
[native UI checks](https://github.com/joega/yakker/actions/runs/50364893156)
and all three desktop jobs. All native ZIP checksums and architectures
were verified. The original Omarchy installer, widget and storage paths
are unchanged. These results support merging the desktop beta with
history intact. They do not cover overnight stability, live station
availability, actual speaker output, physical sleep and wake or battery
life. Windows signing and Mac notarization remain release work.
