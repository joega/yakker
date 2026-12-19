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
Those checks validate the harness. Windows behavior still needs the native
run. Profile on physical hardware before drawing conclusions about battery
life or changing frame cadence.
