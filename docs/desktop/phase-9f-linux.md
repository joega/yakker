# Phase 9F · Linux playback and recovery

| Renderer and playback state | 2.0 RSS MiB | 9F RSS MiB | 2.0 CPU | 9F CPU |
| --- | ---: | ---: | ---: | ---: |
| AMD idle | 93.0 | 91.6 | 0.25% | 0.25% |
| AMD compact | 98.9 | 97.8 | 2.21% | 2.20% |
| AMD expanded | 105.0 | 103.9 | 2.74% | 2.70% |
| llvmpipe idle | 156.2 | 160.8 | 0.59% | 0.62% |
| llvmpipe compact | 162.9 | 167.7 | 2.64% | 2.72% |
| llvmpipe expanded | 180.9 | 186.8 | 4.76% | 4.83% |
| GUI closed | 25.7 | 26.5 | 2.08% | 2.08% |

On the GPU, expanded playback used 1.1 MiB less in the final series and
0.4 MiB more in the earlier paired series. Software rendering consistently
cost more, by 5.9 MiB and 4.8 MiB respectively. Closing the window left
0.8 MiB more resident in the final series and 2.9 MiB more in the earlier
one. CPU moved by at most 0.08 percentage points in the final table.
Two launches per build are too few to establish small changes.

All fourteen background trials restored the GUI and rendered audio after two
forced stream drops and a ten-second rewind. These were short recovery
checks with less than two minutes of buffered audio. They cannot establish
long-term stability.

## How to read the measurements

The table uses the **final** series at `9abffcd`. The earlier **paired**
series at `38550a7` used the same order and preceded the crash recovery
fix. The earlier series is retained for comparison and excluded from the
table.

[Individual trials](phase-9f-linux.csv) include the executable SHA-256,
memory, CPU and playback counters. All runs used a Ryzen 9 5900HX, private
headless Sway displays, the same paced local 128 kb/s MP3 and timed silent
output. This isolates the player from internet stalls and output hardware.
The [published 2.0 executable](phase-9a.md) used Go 1.26.12. The local
9E and 9F executables used Go 1.27.4. Differences can include
toolchain and packaging effects.

For the visible comparison, the **final** series ran 2.0, 9F, 9F, 2.0 on
the AMD Renoir GPU. A separate display ran 9F, 2.0, 2.0, 9F on llvmpipe.
Both series ran concurrently with each other. The table uses the mean of
two launches per build per renderer. The [player benchmark](../../tools/desktop/compare.py)
sampled one process five times per second for 20 seconds idle, 30 seconds
in compact playback and 30 seconds expanded. Expansion also seeks halfway
back through the buffer. The expanded figures include decoding rewind.
Every launch had to show at least 30 seconds of output in each playback
phase. The CSV repeats both cumulative frame counters across the three rows
for each launch.

The **initial** series ran 2.0 and 9E in opposite orders on the two
renderers. **initial-9f** ran two 9F launches per renderer in fresh sessions
overlapping the initial trials. These exploratory visible runs are included
for transparency and excluded from the paired averages.

The separate **owner** trials used the split player. Each 96-second trial
closed the GUI after ten seconds, rewound ten seconds, returned to live,
reconnected after two forced stream drops, then restored the GUI. The
[owner-only sampler](../../tools/desktop/endurance.py) checks for the absence
of a GUI child on every observation in the 48–84 second window. It uses
the first and last observation for elapsed time and CPU, so the measured
interval is shorter than the window. The table averages the **final**
owner trials in 2.0, 9F, 9F, 2.0 order. These overlapped with the visible
runs on separate displays. The initial trials ran in 9E, 2.0, 2.0, 9E
order and two additional 9F trials overlapped the later initial trials.
The first 9E trial used an equivalent local sampler with the same window
before the command-line option was added.

CPU is a percentage of one logical core. RSS is median resident memory
per launch. PSS divides shared pages between processes, so simultaneous
workloads and unrelated desktop activity can affect these values. The
measurements exclude compositor CPU, VRAM, physical audio devices and
long-term growth.

## Reproduce

Set `stable` and `candidate` to absolute paths to the extracted 2.0 and
9F executables. Use a writable render node for the GPU command.

```bash
export YAKKER_BENCH_LONG=1
YAKKER_SWAY_RENDER_NODE=/dev/dri/renderD128 tools/desktop/compositor.sh sway \
  python3 -Bu tools/desktop/compare.py tools/ci/tone.mp3 \
  "$stable" "$candidate" "$candidate" "$stable" &
gpu=$!
YAKKER_SOFTWARE=1 tools/desktop/compositor.sh sway \
  python3 -Bu tools/desktop/compare.py tools/ci/tone.mp3 \
  "$candidate" "$stable" "$stable" "$candidate"
wait "$gpu"

for exe in "$stable" "$candidate" "$candidate" "$stable"; do
  tools/desktop/compositor.sh sway python3 -Bu tools/desktop/endurance.py \
    "$exe" tools/ci/tone.mp3 --split --history disk --seconds 96 --drop 43 \
    --owner-window 48 84
done
```

## Longer paired recovery check

The same published binary and final candidate ran concurrently in separate
software-rendered Sway sessions for 723.4 seconds each. Both recovered
from 17 forced disconnects, played the ten-second rewind, returned to live
and restored the GUI. Each received 706.4 seconds and rendered 706.2. The
missing wall time includes the one-second reconnect waits. The disk rings
ended at 11,223,040 bytes each.

| Window closed | Samples | Seconds | Median RSS MiB | Median PSS MiB | CPU |
| --- | ---: | ---: | ---: | ---: | ---: |
| 2.0 | 124 | 649.5 | 26.40 | 23.00 | 2.14% |
| 9F | 123 | 650.0 | 27.12 | 23.80 | 2.14% |

To repeat, run the above owner command once per binary in parallel with
`YAKKER_SOFTWARE=1`, `--seconds 720 --drop 40 --owner-window 35 690`.
