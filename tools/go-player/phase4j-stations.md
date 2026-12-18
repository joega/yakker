# Phase 4J • Live station checks

On December 17, 2026 (Eastern), both engines eventually passed playback,
ten-second disk rewind, an independently decoded two-second clip and return
to live on all 37 stations. Each had one initial failure in the evening. See the
[station results, retries and test executable hashes](phase4j-stations.json).

| Engine | First attempt | With additional checks | Reconnects reported |
|---|---:|---:|---:|
| RC4, 9c4ea18 | 36/37 | 37/37 | 0 |
| RC5 with page checksums, 0664729 | 36/37 | 37/37 | 0 |

A second complete RC5 pass from 3:54 to 3:57 AM Eastern on December 18
passed **37/37 on the first attempt** with no reported reconnects. It used
the original seconds 2–4 clip window for every station. Sportsnet 590
peaked at 16,680 and WBZ-AM at 19,384. These later observations cannot
establish the cause of either evening result.

- WBZ-AM exceeded the RC4 test's 60-second deadline without a reported
  reconnect. The same executable passed on retry in 14.25 seconds. The
  cause remains unknown. For later runs the test caps the final warmup
  callback at the target frame and reports frame counters on timeout.
  RC5 passed on the first attempt in 14.30 seconds.
- Sportsnet 590 returned quiet or silent audio in some checks. Peaks are
  absolute 16-bit sample values. The initial RC4 peak was 5, just above
  the nonzero acceptance threshold. A repeat yielded 0. RC5 initially
  yielded 0. In a separate diagnostic, FFmpeg decoded three consecutive
  HLS segments independently. Seconds 2–4 were entirely silent in both
  that decode and the exported RC4 clip from the identical bytes played
  through a loopback server. Other seconds peaked above 30,000 in the
  source. A sports broadcast blackout is one possible explanation for
  evening interruptions. The samples establish source silence for this
  interval only. They cannot identify the cause or prove a blackout.
  For future checks, preserve the initial result and retry outside game
  hours before attributing a silent or unavailable feed to the player.
- The additional Sportsnet checks used fresh live streams and seconds
  5–7, spanning the first disk page boundary. RC4 peaked at 16,229. RC5
  peaked at 80, then 0, then 15,837. Every station thus had at least one
  clearly nonzero result on each build. The quiet results are retained.

The [audit instructions](README.md#live-disk-rewind-check) describe the
opt-in test. Each player rendered stereo at 48 kHz on a timer with a
30-minute ring on Btrfs. The audit forced cold reads by clearing the
engine read-ahead cache, compared 96,000 replayed frames with the frozen
selection and used system libopus to decode the exported Ogg file. At
most four stations ran together per matrix. Short checks do not test a
full ring, the packaged GUI, physical output or sustained station uptime.
The external decoders were used only for QA.
