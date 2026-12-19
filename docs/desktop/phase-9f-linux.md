# Phase 9F · Linux playback and recovery

| Renderer and playback state | 2.0 RSS MiB | 9F RSS MiB | 2.0 CPU | 9F CPU |
| --- | ---: | ---: | ---: | ---: |
| AMD idle | 93.0 | 93.7 | 0.25% | 0.25% |
| AMD compact | 99.1 | 99.4 | 2.38% | 2.20% |
| AMD expanded | 105.1 | 105.5 | 2.98% | 2.74% |
| llvmpipe idle | 156.6 | 161.5 | 0.62% | 0.57% |
| llvmpipe compact | 163.2 | 167.4 | 2.66% | 2.80% |
| llvmpipe expanded | 181.4 | 186.2 | 4.90% | 5.04% |
| GUI closed | 26.0 | 28.9 | 2.21% | 2.16% |

On the GPU, the 0.4 MiB expanded RSS difference was smaller than the
3.9 MiB spread between the two 2.0 trials. With software rendering the
candidate used about 5 MiB more in expanded mode. The closed player
consistently used about 3 MiB more. Both increases also appeared in the
initial trials. Expanded CPU differences changed direction between the
initial and paired comparisons on both renderers. Two launches per build
give little evidence for a repeatable CPU change.

All ten background trials restored the GUI and rendered audio after two
forced stream drops and a ten-second rewind. These were short recovery
checks with less than two minutes of buffered audio. They cannot establish
long-term stability.

## How to read the measurements

[Individual trials](phase-9f-linux.csv) include the executable SHA-256,
memory, CPU and playback counters. All runs used a Ryzen 9 5900HX, private
headless Sway displays, the same paced local 128 kb/s MP3 and timed silent
output. This isolates the player from internet stalls and output hardware.
The [published 2.0 executable](phase-9a.md) used Go 1.26.12. The local
9E and 9F executables used Go 1.27.4. The 9F build was taken at
`38550a7` before later recorder persistence changes. Differences can include toolchain
and packaging effects.

For the visible comparison, the **paired** series ran 2.0, 9F, 9F, 2.0 on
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
interval is shorter than the window. The table averages the **paired**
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
