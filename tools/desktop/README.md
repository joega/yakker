# Yakker desktop feasibility lab

Two Linux amd64 prototypes share the standalone Go player, timed audio device,
30-minute history, recording manager and saved deck. Neither launches mpv or
FFmpeg. The production Omarchy interface stays unchanged. Peak tracking is opt-in.

## Try it

From the repository root, with Go, Python 3, a C toolchain, pkg-config,
OpenGL/EGL, Wayland, X11 and xkbcommon development files installed:

```sh
tools/desktop/build.sh
build/desktop/yakker-gio -data "$(mktemp -d)"
build/desktop/yakker-fyne -data "$(mktemp -d)"
```

The temporary directories isolate the experiments. Omit `-data` to use the
standalone CLI library. Run one at a time. Each process owns its own playback.
Leave the window running for scheduled captures unless the standalone recorder
service owns that library. Closing a local owner ends its recordings.

Start with Play. Prev and Next tune immediately through the embedded catalog.
Drag the timeline to rewind. Live returns to the selected station. Record 1h
starts a one-hour capture of that station and toggles to Stop rec. Expand
reveals one-time local schedules, cancellation, active jobs and saved playback.
The scheduler uses the CLI defaults of 30 seconds early and 60 seconds late.
Ctrl+P toggles playback, Ctrl+M mutes and Ctrl+E switches modes. Theme switches
light and dark palettes for the current launch.

These are experimental builds, without release packaging or bundled toolkit
notices. They still require system graphics libraries. The build stages CLI
package-main adapters in the ignored build directory and imports the engine
directly. Before shipping, extract those adapters into an importable package,
move blocking session operations off the UI thread and unify session ownership.
The saved player replaces the live session, so returning to live starts fresh.

## Gio player

Run `tools/desktop/build.sh gio gio-test` to build just Gio and test the UI
helpers. Launch with `-expanded` for the searchable station browser and
recording workspace. The mini player opens by default. Use the top-right
control or Ctrl+E to switch modes without replacing the audio session.
Selecting a station tunes it immediately. The 30-second skip buttons and the
waveform operate on the live buffer or the current recording part.

All 37 logos are embedded from the repository artwork and decoded on demand.
Live peaks are measured before volume and mute, using two bytes per 20 ms
packet (about 176 KiB for 30 minutes). Saved audio is scanned on a cancellable
background reader into 1,024 peak bins. Long files may take time to populate.
The waveform is an amplitude overview, not a spectrum or a loudness meter.

The palette button cycles between Omarchy (when detected), Dark and Light.
Gio reads `$XDG_STATE_HOME/omarchy/current/theme/colors.toml` once a second,
defaulting to `~/.local/state`, with a legacy config-directory fallback.
A missing or malformed update preserves the last working palette. Only
colours follow Omarchy. No desktop configuration is written. Theme overrides
last for the session.

The polished Linux build measured 16,135,464 bytes (15.39 MiB). The original
comparison below predates the new Gio interface and embedded artwork.

## Repeat the checks

```sh
tools/desktop/build.sh test
# For the loopback test and benchmark use a raw 128 kb/s MP3 without tags.
export YAKKER_MP3="$PWD/build/go-player/tone.mp3"
YAKKER_MP3="$YAKKER_MP3" tools/desktop/build.sh test
# Run inside a dedicated Sway session, with swaymsg available.
LIBGL_ALWAYS_SOFTWARE=1 GSETTINGS_BACKEND=memory FYNE_SCALE=1 \
    python3 tools/desktop/compare.py "$YAKKER_MP3"
```

The tone file is a local lab artifact. Supply any equivalent MP3 or generate
one for testing with `sox -n -r 44100 -c 2 -b 16 -t wav - synth 2 sine 440 | lame -b 128 -t - tone.mp3`.
No audio utility is used at runtime. The optional integration test uses a
loopback HTTP server with a paced stream, null audio output and isolated data.
It records while playing, rewinds, returns live, stops capture, opens the saved
file, seeks and switches stations. The default test also checks mute, gain,
schedule validation, creation and cancellation.

## Measurement method

The harness polls Sway for the process's first mapped window, samples Linux
smaps_rollup and CPU ticks at 5 Hz and checks rendered frame counters before
and after rewind. Each fresh process waits six seconds, tunes, plays for eight
seconds, expands and seeks halfway back, then plays six more seconds.
CPU is a percentage of one logical core. PSS apportions shared pages. RSS
counts them in full. Startup includes process launch and compositor polling,
with a warm file cache. Both builds use stripped Go binaries and OpenGL.

## Linux results, 2026-12-16

Two runs per final binary on isolated Sway, native Wayland at 100%, software
graphics, a paced 128 kb/s MP3 stream over loopback and miniaudio null output.
Values below average the two runs in results.jsonl. Early measurements were
repeated after correcting window sizing. Both UIs continued rendering audio
after rewind in every run.

| Metric | Gio | Fyne |
|---|---:|---:|
| Executable (MiB) | 14.26 | 26.20 |
| gzip -9 equivalent (MiB) | 5.76 | 12.34 |
| First mapped window (ms) | 105.50 | 229.50 |
| Idle RSS (MiB) | 158.29 | 221.75 |
| Idle PSS (MiB) | 92.32 | 137.24 |
| Idle CPU (%) | 1.37 | 1.23 |
| Live RSS (MiB) | 195.13 | 225.76 |
| Live PSS (MiB) | 128.99 | 140.96 |
| Live CPU (%) | 5.70 | 6.25 |
| Expanded RSS (MiB) | 218.86 | 249.23 |
| Expanded PSS (MiB) | 151.58 | 163.30 |
| Expanded CPU (%) | 7.20 | 7.03 |

Gio wins on file size and startup. CPU samples are too short to call a clear
winner. Both exceed the early memory goals here. Software graphics include
driver and shader costs. Repeat on hardware before budgeting memory, including
a full 30-minute buffer, minimized playback and a populated library.

Gio 0.10.3 needed a local Wayland fix to refresh EGL when expanding the
window. The guarded edit in wayland.py touches only a staged copy. Check
upstream before adopting it long term. Fyne 2.8.5 needed a post-map resize
to avoid initial clipping at 150% scale. Both compact layouts were visually
checked at 150% and both expanded layouts at 100%.

This does not establish screen reader compatibility, full keyboard operation,
real speaker output, battery life, GNOME/KDE or Windows/macOS support.
