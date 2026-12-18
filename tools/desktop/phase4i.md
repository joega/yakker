# Phase 4I • Linux RC4 disk rewind

Gio now keeps 30 minutes of 128 kb/s stereo Opus in a bounded file. The
latest two seconds of PCM, waveform peaks and a small playback cache stay
in memory. Live Only, saved playback and the CLI keep their previous paths.
Set `YAKKER_REWIND=memory` before launch for the original RAM ring.

## RC3 comparison

Median player RSS in MiB and CPU as a percentage of one logical core.
Cold starts used separate empty XDG caches on Btrfs. Warm starts reused
each build and window size's own graphics and font caches. Each launch
created a fresh rewind buffer. See [measurements and hashes](phase4i.json).

| Cache and player | RC3 RSS | RC4 RSS | RC3 CPU | RC4 CPU |
|---|---:|---:|---:|---:|
| Cold compact | 152.58 | 116.02 | 2.47% | 2.48% |
| Warm compact | 139.78 | 110.34 | 2.57% | 2.68% |
| Cold expanded | 164.13 | 152.17 | 2.67% | 2.67% |
| Warm expanded | 164.83 | 137.12 | 2.77% | 2.67% |

Compact missed 100 MiB in both runs. Expanded cleared 150 MiB with a
warm cache and missed by 2.17 MiB with a fresh cache. These are short
samples, with no consistent CPU difference.

One AMD host ran four private KWin sessions concurrently. Each ingested
over 30 minutes of local MP3 at accelerated speed, settled to real time,
sought live, then rewound ten seconds for ten seconds of sampling. The
test then sought to the oldest audio, verified continued rendering there
and returned live. Timed silent output does not measure audible quality.
The first test attempted to seek during the initial burst and failed the
live-edge check. The paired reruns wait for a full paced interval first.

An earlier two-process prototype trial measured 111.1 MiB compact and
135.4 MiB expanded. With GOMEMLIMIT=14MiB and MALLOC_ARENA_MAX=2 the
prototype used 106.7 and 130.2 MiB but CPU rose to 7.94% and 12.87%.
RC4 leaves these settings alone. Heap timing and graphics allocations
vary between runs. The ring itself replaces about 27.5 MiB of Go data.
RSS includes shared libraries and excludes unmapped filesystem cache.
Disk pages may still consume reclaimable system RAM, especially on tmpfs.
No eight-hour or live station matrix was repeated for RC4.

## Storage and recovery

- The producer writes 80 KiB every 5.12 seconds outside the player lock,
  about 55 MiB of logical writes per hour. The 353 slots occupy at most
  28,917,760 bytes (27.58 MiB), including wrap and decoder warm-up space.
  Slow writes can delay ingestion. A worker fetches playback pages.
  A cold seek can briefly produce silence while the cursor waits for data.
- The private temporary file is unlinked before writing in the user cache
  directory. Closing the last descriptor releases it. This is neither
  encryption nor secure erasure. An unavailable cache falls back to RAM.
  A failed write retains that page and subsequent pages in memory.
  An unreadable required page returns playback to live and starts a new
  RAM history. A failed clip read returns an error.
- Engine tests compare samples, waveforms and clips with RAM, including
  wrap, concurrent export, storage errors and descriptor cleanup. Desktop
  and engine race tests and vet passed. Launcher install, replacement,
  rollback and removal preserved preferences. The AppImage grew by 4,096
  bytes to 7,551,480 bytes. The binary grew by 12,288 to 17,885,160 bytes.

## Reproduction

From the repository root, use the staged MP3 and a writable disk cache.
Use a distinct cache per build and mode, then repeat with the same paths.
Omit `YAKKER_VERIFY_DISK` for RC3. Add `-expanded` after the MP3 for the
larger window. Set `YAKKER_QA_PREFIX` for locally staged KWin dependencies.

```sh
cache=$(mktemp -d "$PWD/build/desktop/cache.XXXXXXXX")
tools/desktop/compositor.sh kwin env XDG_CACHE_HOME="$cache" YAKKER_VERIFY_DISK=1 \
  python3 tools/desktop/graphics-history.py build/desktop/yakker-gio build/go-player/tone.mp3
```
