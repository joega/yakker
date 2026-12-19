# Phase 9A · Live station baseline for Yakker 2.0.0

**All 37 stations passed.** The published Linux x86-64 player completed
36 on the first attempt and one on retry, with no logged reconnects across
38 attempts. The run took 3 minutes 12 seconds on December 19, 2026,
from 12:42:01 to 12:45:13 Eastern. The extracted binary matched the published
AppImage payload byte for byte. Its station IDs and URLs matched the catalog.

## Why one station needed a retry

On 93.7 The Fan (KDKA-FM), **Go live** landed 0.125 seconds from the local
buffer edge. During the following half-second the edge advanced by 2.50
seconds. The gap reached 2.44 seconds, exceeding the check's two-second limit.
On a fresh connection the same seek landed 0.125 seconds from the edge again.
This time the edge stayed still for half a second and playback caught up.

KDKA-FM also needed a retry in the [Beta 3 run](phase-8e-stations.md), which
had 34 first-pass successes. Delivery timing varies between connections.
These samples alone cannot establish an improvement between releases.

## Per-station measurements

Each row shows the successful attempt. The player rendered audio and advanced
at least 13 seconds with 30-minute disk rewind enabled. The test checked for a
nonempty rewind file and skipped back ten seconds. Rewind is the net displacement
after about 0.45 seconds of continued playback. Replay advanced 2.00–2.02 seconds
in the following two seconds.

Every seek to live landed 0.125 seconds from the local edge. The table shows
the gap half a second later, with a median of 0.11 seconds and maximum of
1.31 seconds. The broadcaster's end-to-end latency is unknown.

All 37 clips appeared in the library and decoded independently to exactly
96,000 stereo frames at 48 kHz. Peak is the largest absolute signed 16-bit
sample in seconds 2–4 of playback, or seconds 5–7 on retry.

| Station | ID | Attempt | Rewind (s) | Go live gap (s) | Clip peak |
| --- | --- | ---: | ---: | ---: | ---: |
| 98.5 The Sports Hub | `wbz-fm` | 1 | 9.54 | 0.41 | 12,993 |
| 92.9 The Game | `wzgc-fm` | 1 | 9.53 | 0.00 | 25,631 |
| WEEI 93.7 | `weei-fm` | 1 | 9.53 | 0.00 | 13,834 |
| 104.3 The Score | `wscr` | 1 | 9.53 | 0.67 | 25,204 |
| 92.3 The Fan | `wkrk-fm` | 1 | 9.54 | 0.00 | 22,162 |
| 97.1 The Fan | `wbns-fm` | 1 | 9.54 | 0.11 | 32,767 |
| 105.3 The Fan | `krld-fm` | 1 | 9.55 | 0.00 | 23,744 |
| 104.3 The Fan | `kkfn-fm` | 1 | 9.54 | 0.26 | 7,942 |
| 97.1 The Ticket | `wxyt-fm` | 1 | 9.54 | 0.00 | 27,568 |
| AM 570 LA Sports | `klac` | 1 | 9.54 | 0.14 | 26,387 |
| KFAN 100.3 | `kfan` | 1 | 9.54 | 0.27 | 25,555 |
| ESPN New York 880 | `espn-new-york` | 1 | 9.54 | 0.00 | 20,338 |
| WFAN 101.9 / 660 | `wfan` | 1 | 9.55 | 0.00 | 27,683 |
| SportsRadio 94WIP | `wip-fm` | 1 | 9.55 | 0.00 | 19,510 |
| 93.7 The Fan | `kdka-fm` | 2 | 9.54 | 0.00 | 19,985 |
| 97.3 The Fan | `kwfn-fm` | 1 | 9.53 | 0.00 | 25,631 |
| Seattle Sports 710 | `kiro-am` | 1 | 9.54 | 0.27 | 24,331 |
| TSN 690 | `tsn-690` | 1 | 9.53 | 0.75 | 18,402 |
| Sportsnet 590 The FAN | `sportsnet-590` | 1 | 9.54 | 0.00 | 22,235 |
| TSN 1050 | `tsn-1050` | 1 | 9.54 | 0.20 | 16,740 |
| BBC Radio 5 Live | `bbc-radio-5-live` | 1 | 9.54 | 0.00 | 13,105 |
| talkSPORT | `talksport` | 1 | 9.55 | 0.22 | 17,073 |
| talkSPORT 2 | `talksport-2` | 1 | 9.53 | 0.20 | 17,591 |
| Off The Ball | `off-the-ball` | 1 | 9.55 | 0.12 | 32,389 |
| WBZ NewsRadio 1030 | `wbz-am` | 1 | 9.54 | 0.17 | 21,535 |
| WBUR 90.9 | `wbur` | 1 | 9.55 | 0.01 | 23,261 |
| 1010 WINS / 92.3 FM | `wins` | 1 | 9.53 | 0.00 | 22,489 |
| WNYC 93.9 | `wnyc-fm` | 1 | 9.53 | 0.05 | 12,057 |
| KNX News 1070 | `knx-am` | 1 | 9.54 | 0.00 | 26,162 |
| LAist 89.3 | `kpcc` | 1 | 9.55 | 0.42 | 32,767 |
| WBBM Newsradio | `wbbm-am` | 1 | 9.54 | 1.31 | 22,489 |
| KYW Newsradio | `kyw-am` | 1 | 9.54 | 1.04 | 22,489 |
| WWJ Newsradio 950 | `wwj-am` | 1 | 9.55 | 0.00 | 23,368 |
| CPR News | `kcfr` | 1 | 9.54 | 0.04 | 26,319 |
| MPR News | `know` | 1 | 9.53 | 0.11 | 27,835 |
| KUOW 94.9 | `kuow` | 1 | 9.54 | 0.19 | 9,890 |
| KPBS 89.5 | `kpbs` | 1 | 9.53 | 0.39 | 20,805 |

## Repeat the check

From the 2.0 source checkout on Linux, put the [published AppImage](https://github.com/joega/yakker/releases/download/v2.0.0/Yakker-2.0.0-linux-x86_64.AppImage)
in the repository root. The check needs Python 3, a private D-Bus session
via `dbus-run-session`, access to `/proc`, and FFmpeg as an independent clip
decoder. Yakker itself uses its bundled audio engine.

```sh
set -e
image=Yakker-2.0.0-linux-x86_64.AppImage
echo "60c27557d46cf15de105cd56a9b39e5fccb41121025e485436145331797c51c6  $image" | sha256sum -c -
chmod +x "$image"
mkdir -p build/9a/stations
(cd build/9a/stations && "../../../$image" --appimage-extract usr/bin/yakker-gio)
python3 tools/desktop/check-stations.py build/9a/stations/squashfs-root/usr/bin/yakker-gio
```

The [station harness](../../tools/desktop/check-stations.py) runs four workers
in disposable homes, retries each failure once, and emits JSON per attempt.
It discards the temporary audio. The test uses timed silent output. It cannot
verify physical speakers, identify the program, detect substitutions during
sports blackouts, or establish regional or long-term availability.
