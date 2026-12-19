# Phase 8E · Beta 3 field checks

- [Live station playback, rewind and clips](phase-8e-stations.md)
- [Recording duration investigation](phase-8e-duration.md)

## December 19 overnight plan

Start at 21:00 US Eastern. Allow eight hours plus setup, full audio verification and teardown. The [runner](../../tools/desktop/overnight-8e.sh) checks the published files against fixed SHA-256 values during preparation. It extracts the players directly from the release downloads. Only the Windows test driver is built from the Phase 8E checkout.

| Job | Checks |
| --- | --- |
| Linux Beta 2 and Beta 3 | Separate headless Sway and D-Bus sessions, timed silent playback, 30-minute disk history, 15-minute stream interruptions, alternating short and oldest-available seeks, return to live, window close and restore |
| Windows Beta 3 under Wine | Private Xvfb and Wine prefix, simultaneous playback and recording, five-minute playback interruptions, repeated tray restores, one forced GUI child exit, capture growth, source timing, Opus integrity and full decode |

The fixtures are local. These runs do not exercise native Windows hardware, Macs, a physical sound device or remote stations.

## Repeat the rehearsal

From a Linux checkout with the [desktop dependencies](../../tools/desktop/README.md), MinGW, Wine and Xvfb, put the tools on PATH and run the following. The three environment variables are paths to downloaded release packages.

```sh
tools/desktop/windows.sh test
tools/desktop/overnight-8e.sh --prepare "$BETA2_APPIMAGE" "$BETA3_APPIMAGE" "$BETA3_WINDOWS_ZIP"
tools/desktop/overnight-8e.sh --smoke
```

Omit `--smoke` for the full run. Each smoke test uses a new directory. The full run refuses a second start for the same Eastern date. The run copies its inputs into a private directory under `build/8e` and verifies them again before playback. Check `exit`, all three `*.exit` files, both Linux JSON line logs and `kit/windows-results.txt`. A successful smoke run does not establish long-term stability.

For comparison with Phase 5H, report median background RSS and PSS after the first 30 minutes and before the window returns, peak RSS including the GUI and final cumulative CPU as a percentage of one core. Report Wine working set and CPU separately. Compare source time, source audio duration, saved duration and decoded frame count. The clock and recording checks each allow one second over the whole run.

## Rehearsals on December 19

Both short runs completed with all four exit codes zero. In the final run both Linux players closed and restored their windows, recovered from three dropped connections each, rewound and returned to live. Windows under Wine served 66.769 seconds of audio over 66.739 seconds and reopened 66.620 seconds. The complete 216,503-byte recording decoded to 3,197,740 stereo frames. Both rehearsals showed approximately 149 ms between input and saved audio, including the block in flight at stop. The overnight run will check whether that difference grows.

A separate negative test changed a copy of the staged Linux executable. Startup refused it before launching a player. A second attempt against the same test directory was also refused.
