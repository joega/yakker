# Phase 9H · Windows playback CPU

[Phase 9F](phase-9f.md) found a repeatable difference in the expanded
Windows test. Each version ran twice per hosted runner, with 2.0 first
and last. The test expanded the window and sought about 18 seconds into
rewind at the same time. It could not separate those two costs.

| Windows run | 2.0 CPU | 2.1 development CPU | Largest component of the change |
| --- | ---: | ---: | --- |
| [First](https://github.com/joega/yakker/actions/runs/50529922014) | 6.08% | 7.29% | Playback owner, +1.01 points |
| [Repeat](https://github.com/joega/yakker/actions/runs/50532664901) | 4.30% | 5.94% | GUI, +1.36 points |

CPU is a percentage of one logical core. [Per-launch samples](phase-9f-native.csv)
show both candidate launches above both 2.0 launches in each run.
The difference moved between processes. The existing measurements cannot
attribute it to the new controls or the decoder alone.

## Engine isolation

We ran [BenchmarkHistoryPlayback](../../tools/go-player/engine/performance_test.go)
against the tagged 2.0.0 (`5fb80ba`) and 2.1 Beta 1 (`e4880b9`) sources
on the same Ryzen 9 5900HX Linux host with the same native libraries. Both
encode, update waveform peaks and render 15,000 stereo blocks of 20 ms
each. Live playback reads recent PCM. Delayed playback also decodes Opus.

| Median process CPU seconds for 300 seconds of audio | 2.0 | Beta 1 |
| --- | ---: | ---: |
| Live | 0.922 | 0.909 |
| 18 seconds behind | 1.402 | 1.380 |

These are 12 runs per version per mode on one logical CPU, repeating
ABBA then BAAB three times. A is 2.0. Each test process ran one mode
with `-test.cpu 1 -test.benchtime 15000x`. User plus system CPU includes
startup and the 18-second prefill in delayed runs. The ranges overlap.
The extra decode work is visible in both versions. This test excludes
disk access, MP3 input, graphics, output devices, interprocess communication
and Windows scheduling. It gives no evidence for a shared engine regression.

## Native comparison

Run **Standalone desktop** with **measure_visible** enabled. Inspect the
`logs-windows-x64` artifact.

- `playback.txt` retains the packaged ABBA comparison with 2.0.
- `windows-profile.txt` reverses order to BAAB. Both isolated builds use
  the [same diagnostic harness](../../tools/ci/testdata/benchmark_windows.go).
  It separates compact live, expanded live and expanded delayed playback,
  with 36 seconds in each and about 29 seconds of settled CPU samples.
  It checks the playhead delay and counts GUI frames over each whole phase.
- Both logs split GUI and owner CPU into kernel and user time. Compare
  process cycles per second alongside CPU on the same VM. CPU counters
  can be coarse and cycles vary with processor frequency.
- `layout-baseline.txt` and `layout-candidate.txt` run the identical warm
  Gio benchmark, including the caption below the waveform. These isolate
  layout from rendering, the audio engine and the display driver.

In a private Linux smoke check, the two staged UIs each submitted 36,
38 and 36 frames across the three playback phases. Expanded live ended
20 ms behind, followed by approximately 18.05 seconds behind after seeking.

## Native Windows results

The [first Windows job](https://github.com/joega/yakker/actions/runs/50551634400)
and [verification job](https://github.com/joega/yakker/actions/runs/50552226618)
ran the same player code on separate hosted Windows x64 machines. The
verification revision changes only a Linux test fixture. The comparison
is tagged 2.0.0 against 2.1 development with the Phase 9H updater. It does
not compare the 2.0.1 maintenance build against the public Beta 1 ZIP.

CPU means are percentages of one logical core, owner and GUI combined.
Each cell compares two launches per build within one runner. The normal
package test expands and rewinds together. The diagnostic test separates
the two actions and reverses launch order. [Per-trial data](phase-9h-windows.csv)
includes the process split, cycle rates, working sets and playback lag.

| Workload | First 2.0 → 2.1 | Repeat 2.0 → 2.1 |
| --- | ---: | ---: |
| Packaged compact | 3.50 → 4.06 | 2.76 → 2.28 |
| Packaged expand and seek | 6.20 → 8.27 | 4.81 → 4.42 |
| Diagnostic compact live | 3.84 → 4.46 | 2.73 → 2.27 |
| Diagnostic expanded live | 7.29 → 6.95 | 4.44 → 4.84 |
| Diagnostic expanded 18 seconds behind | 5.98 → 7.10 | 4.22 → 5.45 |

The delayed phase reported **1.12 and 1.23 points more CPU**. The first
difference came mainly from the owner and the second from the GUI. The
extra time did not correspond to a similar rise in measured cycles.
Owner cycles per second in delayed playback were about 1.5% lower on
both runners. GUI cycles rose about 3.0% and 2.4%. The frame counts matched
at 36 compact, 38 expanded live and 36 delayed across 36-second intervals.
The expanded live CPU difference changed sign. The packaged comparison
also changed sign, so a single predicted CPU penalty would be misleading.

Warm expanded Gio layout rose from 358 to 378 µs on the first machine
and 198 to 211 µs on the second (median of four samples each). The controls
under the waveform took 27 and 15 µs extra per layout. At about one frame
a second that accounts for less than 0.003 percentage points of CPU per
core. The benchmark excludes drawing and compositing.

Keep the delayed-playback observation open. The practical next check is
a longer physical Windows trace with randomized seek order, comparing
render work and thread scheduling. These short hosted runs don't establish
a decoder regression or justify reducing redraw frequency.
