# Phase 8E · Live stations on Desktop Beta 3

On December 19, 2026 between 9:26 and 9:30 AM Eastern, all 37 bundled stations
played and rewound on their first attempt. **34 passed every check immediately.
All 37 passed after one retry on each of three stations.** No reconnects were
logged in the 40 attempts.

The [published Linux AppImage](https://github.com/joega/yakker/releases/tag/v2.0.0-beta.3)
matched the release SHA-256 digest
`6ed6d6c7e58b51cdcbb53744ca65635c0045a6107491b872b90b5be49e614983`.
Its embedded catalog matched the 37 station IDs and stream URLs in the checkout.

## What needed a retry

A half-second after **Go live**, the test requires a gap below two seconds
between the playhead and the latest buffered audio. Three stations exceeded
that limit. Their streams were playing and the rewind and clip export steps
had succeeded. The same test passed on fresh connections.

| Station | Initial gap | Retry gap |
| --- | ---: | ---: |
| KDKA-FM | 2.41 s | 0.95 s |
| WINS | 2.24 s | 0.79 s |
| WWJ-AM | 2.29 s | 0.68 s |

A separate follow-up measured the gap immediately as well as half a second
later. All three returned to 0.125 seconds behind the edge on the command.
The edge advanced 1.10 seconds during the next half-second on WWJ-AM.
The other two edges did not advance in that interval. Bursty delivery can
affect the later reading. The original attempts lack the immediate reading,
so the cause remains unconfirmed. There was no evidence of a sports blackout.

## Per-station results

Each attempt used a private D-Bus session, a disposable library, the packaged
Quickshell interface and timed silent audio. After at least 13 seconds of
playhead progress, the test verified a nonempty disk rewind file, requested
a ten-second skip back and observed 9.53–9.55 seconds of displacement after
about 0.45 seconds of continued playback. Replay advanced 2.01–2.02 seconds
during the next two seconds. Frame counters confirmed the player rendered audio.

Each successful trial saved a clip in the library. An independent FFmpeg
decode produced exactly 96,000 stereo frames at 48 kHz per clip. Peak is
the largest absolute signed 16-bit sample from seconds 2–4 on the first
attempt or seconds 5–7 on retry. The table uses the successful attempt for
each station. The gap measures distance from the local buffer edge. Actual
broadcast latency was outside the scope of this test. Temporary audio was discarded.

| Station | ID | Attempt | Go live gap (s) | Clip peak |
| --- | --- | ---: | ---: | ---: |
| 98.5 The Sports Hub | `wbz-fm` | 1 | 0.14 | 32,468 |
| 92.9 The Game | `wzgc-fm` | 1 | 0.67 | 22,500 |
| WEEI 93.7 | `weei-fm` | 1 | 0.80 | 14,924 |
| 104.3 The Score | `wscr` | 1 | 0.36 | 21,771 |
| 92.3 The Fan | `wkrk-fm` | 1 | 0.00 | 27,670 |
| 97.1 The Fan | `wbns-fm` | 1 | 0.04 | 32,767 |
| 105.3 The Fan | `krld-fm` | 1 | 0.00 | 23,744 |
| 104.3 The Fan | `kkfn-fm` | 1 | 0.42 | 7,852 |
| 97.1 The Ticket | `wxyt-fm` | 1 | 0.58 | 28,440 |
| AM 570 LA Sports | `klac` | 1 | 0.36 | 18,488 |
| KFAN 100.3 | `kfan` | 1 | 0.11 | 22,886 |
| ESPN New York 880 | `espn-new-york` | 1 | 0.00 | 22,368 |
| WFAN 101.9 / 660 | `wfan` | 1 | 0.00 | 23,479 |
| SportsRadio 94WIP | `wip-fm` | 1 | 0.00 | 15,540 |
| 93.7 The Fan | `kdka-fm` | 2 | 0.95 | 27,421 |
| 97.3 The Fan | `kwfn-fm` | 1 | 0.00 | 22,909 |
| Seattle Sports 710 | `kiro-am` | 1 | 0.26 | 26,160 |
| TSN 690 | `tsn-690` | 1 | 0.00 | 17,573 |
| Sportsnet 590 The FAN | `sportsnet-590` | 1 | 0.00 | 26,429 |
| TSN 1050 | `tsn-1050` | 1 | 0.70 | 20,871 |
| BBC Radio 5 Live | `bbc-radio-5-live` | 1 | 0.00 | 18,567 |
| talkSPORT | `talksport` | 1 | 0.29 | 18,426 |
| talkSPORT 2 | `talksport-2` | 1 | 0.12 | 18,153 |
| Off The Ball | `off-the-ball` | 1 | 0.41 | 32,389 |
| WBZ NewsRadio 1030 | `wbz-am` | 1 | 0.20 | 22,979 |
| WBUR 90.9 | `wbur` | 1 | 0.45 | 27,310 |
| 1010 WINS / 92.3 FM | `wins` | 2 | 0.79 | 25,018 |
| WNYC 93.9 | `wnyc-fm` | 1 | 0.40 | 10,514 |
| KNX News 1070 | `knx-am` | 1 | 0.00 | 16,219 |
| LAist 89.3 | `kpcc` | 1 | 0.39 | 29,718 |
| WBBM Newsradio | `wbbm-am` | 1 | 0.00 | 16,807 |
| KYW Newsradio | `kyw-am` | 1 | 0.00 | 16,807 |
| WWJ Newsradio 950 | `wwj-am` | 2 | 0.68 | 25,018 |
| CPR News | `kcfr` | 1 | 0.02 | 24,855 |
| MPR News | `know` | 1 | 0.00 | 27,185 |
| KUOW 94.9 | `kuow` | 1 | 0.13 | 9,509 |
| KPBS 89.5 | `kpbs` | 1 | 0.40 | 20,350 |

## Repeat

Use Linux x86-64 with Python 3, D-Bus and FFmpeg for independent clip
validation. From the matching checkout, place the release AppImage and
`SHA256SUMS` in `build/8d/downloaded` and run the following commands.

```sh
set -e
mkdir -p build/8e/stations
(
  cd build/8d/downloaded
  image=Yakker-2.0.0-beta.3-linux-x86_64.AppImage
  grep -F "  $image" SHA256SUMS | sha256sum -c -
  install -m700 "$image" ../../8e/stations/beta3
)
(cd build/8e/stations && ./beta3 --appimage-extract >/dev/null)
python3 tools/desktop/check-stations.py build/8e/stations/squashfs-root/AppRun
```

The [live check](../../tools/desktop/check-stations.py) opens up to four
stations at once, emits JSON per attempt and retries failures once. Append
`--only kdka-fm wins wwj-am` to restrict it to the three retries. The first
matrix used commit `5c3a43a`. The follow-up added immediate seek and edge
movement measurements while keeping the same delayed threshold.

These short samples check playback, rewind, clip export and return to live.
They cannot establish program identity, continuous availability, physical
speaker output, regional access or whether a specific game will air.
