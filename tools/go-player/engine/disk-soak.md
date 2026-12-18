# Phase 4J • Rewind storage checks

The engine was tested on Linux x86-64 with temporary files on Btrfs. Two
players encoded identical stereo input with a changing frequency. One used
the original RAM ring as the reference and one used the unlinked disk ring.
Each run processed 21,693.84 seconds of synthetic audio per player at maximum
ingest speed. This measures retained audio integrity separately from the
overnight, paced desktop sessions.

| Engine | Physical revolutions | Full two-minute snapshots compared | One-second playback comparisons | File length | Test time |
|---|---:|---:|---:|---:|---:|
| RC4 before hardening | 12 | 180 | 36 | 28,917,760 bytes | 134.30 s |
| Hardened engine (`0664729`) | 12 | 180 | 36 | 28,917,760 bytes | 136.57 s |

After every revolution, the test compared the entire 30-minute window
in 15 snapshots, including Opus packets, preroll, frame offsets and the
original PCM tail. It also checked waveform bins, expired-range rejection,
absence of memory fallback and bounded resident write pages. Playback
checks compared rendered samples from the oldest position, an unaligned
page boundary and the transition into live PCM. Cold reads can insert
silence while the cursor waits. This comparison checks the samples after
rendering resumes and does not measure audio-device latency.

## Fault injection

In RC4, zeroing a cold 80 KiB page after feeding 24 seconds allowed a
full-length read to succeed. After a seek to second seven, 50 successive
render calls made no progress. The fix stores a CRC32 per physical slot
(1,412 bytes for 353 slots). Computation runs outside the player lock
on the producer and read paths. The audio callback does no file I/O.
This detects accidental corruption and does not authenticate the cache.

With the fix, both a zeroed page and a short read rejected a clip without
moving the cursor. Seeking into the same damaged page returned playback
to live and discarded inaccessible history. New audio played and remained
available for clipping through a subsequent RAM wrap. A separate check
rejected a recycled slot even when the replacement data was valid.

The engine passed race tests and vet. A concurrent test ran five seeks
alongside a wrapping producer and an Opus export, then decoded the saved
clip and checked its length and waveform against the RAM reference.

## Repeat

After staging native dependencies via the [player build](../README.md),
run from the repository root. Choose a fresh TMPDIR on a disk filesystem.
The long test is opt-in. The shorter regression tests run by default.

```sh
core="$PWD/build/go-player"
export CGO_CPPFLAGS="-I$core/native/include -I$core/native/include/opus"
export CGO_LDFLAGS="-L$core/native/lib"
export TMPDIR="$(mktemp -d "$core/disk-test.XXXXXXXX")"
cd tools/go-player
go test -race -count=1 ./engine
go vet ./engine
YAKKER_DISK_SOAK=1 go test -v -count=1 -timeout 45m -run '^TestDiskFullRingSoak$' ./engine
```
