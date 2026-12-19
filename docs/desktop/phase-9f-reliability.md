# Phase 9F · Reliability checks for 2.1

## Recordings and clips

Four failure modes now have regression coverage.

- **Crash during Stop.** Restart honors a committed stop, even if the
  encoder was still draining audio or the partial file disappeared.
- **Low disk space.** Admission estimates the size of the rewind prefix at
  24 kb/s. Runtime checks interrupt queued work at the library cap or free
  space reserve, including during a graceful drain. This is a VBR estimate,
  so actual bytes can cross the limit between checks.
- **Retune during clip editing.** The owner rejects a delayed freeze request
  for a different station generation, even when the same frame offsets
  exist in the new buffer.
- **Crash during a recording from rewind.** The first forced owner exit
  recovered the audio but lost a named mark. The recorder now saves pending
  marks before starting the encoder in the existing library index. It
  exposes only those covered by the final or recovered duration. An
  unrelated clip write during recording preserves the marks. If they
  cannot be stored, the start returns an error before creating audio.

In a private Sway session, the final Linux player recorded a paced local
MP3 from a named live mark. Killing the owner and restarting it produced
a playable 7.99-second first part with the original mark and a 4.92-second
linked continuation. A persistent Quickshell client was attached for
library refreshes. A restart can leave a gap between parts.

The Linux engine and recorder race suites passed. Targeted repetitions
covered stop during drain, cap and reserve pressure, cancellation, retune,
network recovery and bookmark persistence. The original Linux race pass
had 118 desktop tests. The portable check also verified Go boundaries and
Gio dependency selection for amd64 and arm64 on Windows and Mac.

## Playback and stations

The [station sweep](phase-9f-stations.csv) used the Phase 9F Linux
executable from the AppImage at `38550a7`, before the final bookmark fix.
[The checker](../../tools/desktop/check-stations.py) uses isolated test
homes, real station URLs and timed silent output. All 37 stations passed
playback, disk rewind, replay, return to live, clip indexing and decoding.
FFmpeg independently decoded each two-second Opus export to 96,000
stereo frames with a nonzero peak. No station audio was retained.

35 passed first time. BBC Radio 5 Live and KYW passed on the built-in
second attempt. Both initial seeks ended 125 ms from live. Within half
a second their buffer ends moved by 6.4 and 2.56 seconds respectively,
exceeding the delayed two-second gap threshold. Follow-up traces showed
the BBC stream delivering 6.4-second blocks on both 2.0 and 9F. Go live
can exhaust the current segment and wait several seconds for the next.
KYW continued advancing in both traces. Keep the initial failures in the
report. These short checks cannot predict regional restrictions or blackouts.

## Recovery and load

- The 603.4-second Linux split-player run used a paced local MP3 and
  15 forced disconnects. The owner rendered 588.2 of 588.4 seconds received.
  Across 545.5 seconds with the GUI verified closed, 104 samples gave a
  median 29.65 MiB RSS and 2.18% of one core. The GUI restored and playback
  continued. The [paired tests](phase-9f-linux.md) use shorter windows.
- The accelerated disk test compared 21,693.84 seconds of generated audio
  against memory through 12 ring wraps in 130.73 seconds. The disk file
  stayed at 28,917,760 bytes.
- The headless desktop test simultaneously exported 1,800 seconds of
  buffered audio and recorded 1,801 seconds. A separately timed run peaked
  at 27.55 MiB RSS for the test process. Generating the input and encoding
  both files cost 35.05 CPU seconds in 25.08 seconds elapsed. This is a
  burst of encoding work, separate from ordinary playback. The first run
  accepted the recording in 15.7 ms and finished both files in 16.6 seconds.
- Private GNOME Shell and Plasma each passed two GUI crash and relaunch
  cycles on one connection. Plasma passed compact and full window
  suspension, workspace changes, ten rapid round trips per mode and a
  separate virtual lock-screen check.
- The final AppImage in nested Hyprland kept recording through a workspace
  switch, GUI exit and Quickshell restart. It saved a 13.3-second recording
  with a named bookmark at zero, a 10.65-second marked clip and a
  2.04-second quick save.

## Before downgrading

The [rollback check](../../tools/ci/check-library-rollback.sh) compiles the
actual tagged 2.0 reader alongside the current one. The 2.0 reader rejects
the clip and bookmark library when it contains a long export. With 2.1
still installed, remove clip entries over two minutes or 8 MiB before
returning to 2.0. **Remove** keeps the audio. The test confirmed the
original short clip was visible again and both fixture files were unchanged.
Recording data lives in a separate index. Back up metadata before testing.

The tests do not cover overnight playback, physical audio routing, laptop
suspend or a real network handoff.
