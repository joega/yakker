# Phase 8E · Recording duration under Wine

## What the first overnight run measured

On December 18–19, 2026, the Windows 5G test kit ran under Wine during the
Phase 5H comparison. Its eight-hour timer lasted 28,800 seconds. The library
reopened a 92,583,041-byte Opus recording lasting 28,618.89 seconds. The
181.11-second difference is 0.63% of the timer.

The [original test](https://github.com/joega/yakker/blob/v2.0.0-beta.3/tools/desktop/shell_windows_test.go)
started that timer **after** capture was growing and stopped the recorder
**after** reopening the window. The recording connection therefore ran
longer than the timer. The 95 forced disconnects targeted playback while
the recorder used its own uninterrupted connection. All 480 minute checks
showed a growing file. Consecutive readings increased by 192,150 to 193,462
bytes, with a median of 192,806. This looks like a consistent rate difference.

The old HTTP fixture flushed a block, then waited for its nominal duration.
Each pass through [tone.mp3](../../tools/ci/tone.mp3) took 20 blocks of 1,600
bytes and one of 600. Socket work and timer overshoot accumulated across
roughly 295,000 waits. Just 0.61 ms extra per wait would explain 181 seconds.

The original file and the repository fixture have the same SHA-256
(`2aa013c19ad37c0f44db3bc8ad2bb1398b6975138330aa0373fb92038d7c6959`).
Each 32,600-byte loop contains 78 MP3 frames of 1,152 samples per channel
at 44.1 kHz, or 2.037551 seconds. Dividing bytes by 16,000 gives 2.037500
seconds. That approximation alone would supply about **0.72 seconds more**
audio over eight hours.

## Controlled comparison

I cross-compiled a temporary Go test for Windows x64 using the Beta 3
[recorder](../../tools/go-player/engine/record.go) and ran it under Wine
with an isolated prefix. Two local HTTP servers each delivered 90 identical
loops, or 2,934,000 bytes in 1,890 writes, to independent recorder jobs.
Both served the entire input through EOF. One used the original relative
wait. The other targeted the start time plus cumulative bytes divided by
16,000. Keeping the same chunk boundaries and bitrate assumption isolated
the effect of the clock. No audio output device was needed.

| Wait strategy | Server elapsed | Writer duration | Reopened duration |
| --- | ---: | ---: | ---: |
| Relative, after each flush | 184.985641 s | 183.379583 s | 183.379583 s |
| Absolute, from cumulative bytes | 183.376051 s | 183.379583 s | 183.379583 s |

Both files measured 594,200 bytes. I independently decoded each complete
Opus file with `ffmpeg -xerror -v error -i INPUT.opus -f s16le OUTPUT.pcm`.
Both yielded 8,802,220 mono samples at 48 kHz, within one sample of the
expected 183.379592 seconds. The decoded output was byte-identical
(SHA-256 `bab4fedca949717d06c6139e92d4471eb4506dc679c87c3e7e3b7022ac9fb137`).
FFmpeg was used only as an independent check.

## Conclusion and next overnight check

The original pacing added 1.610 seconds across 1,890 writes, or about
0.85 ms per wait, enough to explain a discrepancy of the observed scale.
The recorder preserved the delivered audio duration in both trials.
The original overnight log lacks recorder source counts and exact connection
timing, so we cannot attribute all 181.11 seconds retrospectively. The
experiment used Wine and a loopback fixture. Its timings do not predict
native Windows scheduling or behavior during an actual station outage.

The [new Windows test](../../tools/desktop/shell_windows_test.go) uses
[cumulative MP3 sample deadlines](../../tools/desktop/soak_fixture_test.go).
Compare the connection's actual elapsed time with the audio served, then
compare that audio with the saved duration and full decode. A short source
points to the sender. A growing difference between delivered and saved
audio warrants investigation of the recording path.
