# Yakker 2.0 standalone engine · Phase 2

A Linux x86-64 terminal player with the 37-station Yakker catalog embedded at build time.
Go handles HTTP, direct streams, HLS playlist refresh, MPEG-TS audio extraction, playback
position, reconnects, and 30 minutes of compressed history. AAC uses gen2brain/aac v0.2.1,
MP3 uses miniaudio's bundled dr_mp3 decoder, and Opus exports use statically linked libopusenc and libopus.
Audio output goes through miniaudio to PulseAudio (including PipeWire's Pulse server)
or ALSA on Linux. The player runs entirely in process.
The engine package owns streaming, decoding, history, saved playback and export. The terminal
client owns station selection, commands and the device. The existing Omarchy
app and its installation remain independent.

## Host adapters · Phase 5A

The CLI and Gio stage the same device opening, supervision and shutdown
code. The Linux preference remains PulseAudio then ALSA, including
PipeWire's Pulse service on Omarchy. The backend table in
[host_audio.go](host_audio.go) also selects Core Audio on macOS and
WASAPI, DirectSound then WinMM on Windows. Only the explicit test mode
selects miniaudio's timed null device. The recorder owns runtime paths
and reports whether authenticated background control is available.

The disk ring uses an immediately unlinked temporary file on Unix and
requests an exclusive, delete-on-close handle on Windows. If file creation
fails, the existing RAM ring remains available. Disk rewind is opt-in at
the engine boundary. CLI playback still uses RAM by default.

The file adapters can be compile-checked without target codec libraries.
Run from this module and put the output in a temporary directory.

```sh
out=$(mktemp -d)
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go test -c -o "$out/rewind.exe" \
  engine/rewindfile_windows.go engine/rewindfile_test.go
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go test -c -o "$out/rewind-mac" \
  engine/rewindfile_unix.go engine/rewindfile_test.go
```

These checks compile just the file contract and its tests. Full native
builds still require a target C toolchain, miniaudio, libopus and libopusenc.
Audio devices and delete-on-close behavior need testing on each target.

## Build and play

From the repository root:

```sh
tools/go-player/build.sh
build/go-player/yakker-go -list
build/go-player/yakker-go espn-new-york
```

The native build needs Linux development tools (C compiler, make,
pkg-config), Go 1.26 or newer, curl, and the certificate store. The script verifies
both native source archive hashes and builds static codec libraries in
`build/go-player/`. The project is a separate Go module. The script stages the
current catalog from the repository and runs the prototype tests before linking.
For the resulting player, copy just `yakker-go` to a compatible system with a
working audio device and HTTPS trust store. The measured Arch build imports glibc
symbols through version 2.43. A public release targeting older distributions
would need a build using an older platform baseline.

You can also pass a direct HTTP or HTTPS stream URL instead of a station ID.
While listening, enter `pause`, `resume`, `back 30`, `forward 30`, `live`,
`volume 75`, `mute`, `unmute`, `status` or `quit`. Seek by 1 to 1800 seconds.
Enter `clip 2 quote.opus` to save the two seconds immediately preceding the
current playhead. Library clips can be 0.5 to 120 seconds long within retained audio.
Spaces in filenames work. Existing files are protected.

## Listening to saved shows

Open the library without connecting a live station or start a station and
use the same commands while listening. Both use the standalone recording
index. The scheduler continues to run while you listen.

```sh
build/go-player/yakker-go -library
```

Type `shows` or `shows morning` to list or filter shows by title or station.
Copy the ID from the JSON output. In the following examples replace the
uppercase IDs with the values from your library.

```text
parts SHOW-ID
play SHOW-ID
pause
seek 125.5
bookmark Interview begins
speed 1.25
resume
status
```

- `play SHOW-ID` resumes the most recently played unfinished part, or starts
  the next available part after a completed one. `play PART-ID` uses that
  part's own position. `restart ID` starts the selection at zero.
- `back 10`, `forward 30` and `seek 90.25` use seconds within the current
  part. `status` shows its ID, position, duration, pause state and speed.
  `speed` accepts 0.75 to 2. The engine matches overlapping audio windows
  to preserve pitch. Speed follows automatic transitions between parts.
- Playback queues the next available part from zero and skips missing files.
  There is no inserted silence for the period a stream was offline. Lost
  broadcast audio cannot be recreated. Each part keeps its own bookmarks.
- `bookmarks` lists the current part's marks. `bookmarks PART-ID` also works
  from idle. `jump BOOKMARK-ID` opens the marked position. `unmark BOOKMARK-ID`
  removes a mark. Each part supports up to 64 named marks.
- Progress tracks audio sent to the device. The player saves progress about
  every five seconds and on pause, seek, source changes and clean exit.
  A forced exit can lose progress since the most recent successful write.
- `stop-playback` leaves the saved player. In a station session, `live`
  jumps to the incoming audio edge. `-library` has no live stream attached.

### Clip selection and playback

```text
pause
preview-clip 125.5 142
stop-preview
extract 125.5 142 Interview excerpt.opus
clips
play-clip CLIP-ID
source CLIP-ID
```

`preview-clip START END` loops a range at original speed without advancing
the part. `stop-preview` restores the previous playback state. `extract`
exports the selected range. `clip 10 quote.opus` exports the preceding ten
seconds at the playhead. Ranges stay inside one part or clip. Exports use
the original audio regardless of speed, volume or mute. Existing files are
protected. The interactive player indexes exports and accepts filenames
with spaces. `source` jumps to the original saved recording, including when
a clip was trimmed again. A live-only clip has no saved source.

Use `locate-clip CLIP-ID PATH.opus` after moving an export. The library
verifies the file fingerprint. `remove-clip CLIP-ID` removes the entry and
keeps the file. Listening commands run in the player. The headless
`-ctl` interface manages the recorder.

## Recording and scheduling

A normal listening session opens its own recorder or connects to an already
running standalone recorder. Type `record 30` to record the current station
for 30 minutes, or `record wbur 30 Morning news` for a different station.
Each capture uses its own HTTP connection. Pause, rewind, mute, device loss
and volume changes do not alter the saved audio.

To keep recording after the listening client closes, **start the recorder
first** and keep it running in its own terminal or under a supervisor.

```sh
build/go-player/yakker-go -recorder
```

In another terminal, use the same binary to send commands over a private
same-user Unix socket. Responses are JSON. Without a headless recorder,
enter the same commands directly in the listening session without `-ctl`.

```sh
player=build/go-player/yakker-go
"$player" -ctl record wbz-fm 60 Afternoon show
"$player" -ctl preview weekly wbur mon,tue,wed,thu,fri 08:00 09:00 America/New_York
"$player" -ctl schedule weekly wbur mon,tue,wed,thu,fri 08:00 09:00 America/New_York 30 60 Morning show
"$player" -ctl schedule once bbc-radio-5-live 2027-05-01 23:30 00:30 Europe/London 0 120 Late show
"$player" -ctl schedules
"$player" -ctl recordings
"$player" -ctl snapshot
```

Use a future local date for a one-time show. Station arguments also accept
HTTP or HTTPS URLs. A dot selects the currently playing station in interactive
mode. Stream URLs are stored in private metadata and included in schedule
responses, so avoid sharing raw output for private feeds.

- `preview` and `schedule` take a kind, station, date or weekday list, start,
  end, IANA timezone and optional early/late seconds followed by a title.
  Padding defaults to 30 seconds early and 60 seconds late, up to 600 each.
  An earlier end time means the next day. Durations are 1 to 720 minutes.
  Preview includes the next window, estimated storage and concurrent shows.
- `edit ID` takes the same arguments as `schedule` and preserves a paused
  rule. `enable ID`, `disable ID` and `unschedule ID` affect future starts.
  Use `stop ID` with a **recording** ID to end an active capture.
- `storage` prints the settings. `storage 5120 1024 3` sets the library cap
  and disk reserve in MiB and the simultaneous recording limit (1–3).
  Append an absolute folder to change the destination for future captures.
  Missed recordings and their reasons appear in `recordings`.
- `sleep on` requests optional Linux sleep protection during active captures
  using systemd-inhibit and cat. It defaults to off each process start.
  An unavailable helper is reported in `snapshot` and does not stop recording.
- `delete-recording ID confirm` permanently deletes one managed part.
  Use `showId` to group parts and `parentId` to trace recovery.

Data lives under the XDG data directory in `yakker-go` (normally
`~/.local/share/yakker-go`), with recordings in its `audio` subdirectory.
Pass `-data-dir /absolute/parent` before other flags on every process to
use a separate parent. The Omarchy index and schedules are not imported.
Null-device tests only open the recorder with an explicit data directory.
The headless mode does not install or automatically restart a system service.
A running process is required to trigger schedules. Restarting during an
active window can resume it. Audio broadcast while offline is unavailable.

### Capture format and recovery

The shared recording manager handles time zones, overnight shows, occurrence
deduplication, conflict checks, metadata backups, disk limits, and retry policy.
The standalone backend writes 48 kHz mono Ogg Opus at a nominal 24 kbps
directly to an exclusive file. It retains the newest second of initial burst
audio and limits encoded samples to the remaining capture window. Delivery
latency and segment boundaries can shorten the output. During a crash the
initial buffer and any incomplete page may be lost.

Unexpected early termination permits up to two retries inside the original
window. A suspend gap or recorder restart can also produce linked parts.
After a crash the recorder validates complete Ogg pages by sequence, serial
number, checksum and Opus timing. It retains the interrupted file with its
`.partial` suffix. Normally finalized parts use `.opus`. Saved playback reads both formats
directly. It indexes page offsets and granules as needed, decodes ahead
of the device callback and discards Opus delay and end padding. The reader
targets the single-stream mono and stereo Opus files Yakker produces.

## History and recovery

The timeline advances in 20 ms blocks of 48 kHz stereo audio. The last two
seconds are also available as direct PCM. Older audio uses 128 kbps constant
bitrate Opus. The ring grows in 80 KiB pages every 5.12 seconds, reaching
about 27.5 MiB at 30 minutes and reusing pages after wrap. This trades an extra lossy
encode and some CPU for a fixed memory budget across input codecs. Queued
audio more than two seconds behind the incoming edge, including HLS bursts,
uses the compressed path. Seeking accounts for codec delay and warms the
decoder with earlier packets. Clip export snapshots the selected history and
encodes a new Opus file independently of playback volume and mute.

Ingestion continues while paused. A paused playhead advances to the oldest
retained frame as history expires. Network failures preserve that history.
Reconnect waits grow from one to eight seconds and reset after five seconds
of audio. Missing broadcast time is omitted. The AAC decoder scans for the
next ADTS sync word after isolated corruption, with bounded retries. HLS
remembers the next segment across reconnects and rejoins an advancing window.
The HLS reader covers packed AAC and MPEG-TS from the measured catalog. Encrypted
HLS, byte-range HLS, and initialization maps are outside this implementation.

## Sleep, network and device recovery

The terminal player samples interface addresses and wall time every second.
An address change interrupts the current request or retry wait. A gap of five
seconds or more also reopens audio output. This detects suspend on systems
where monotonic time pauses during sleep. A large forward clock correction
can cause the same refresh. A route change with unchanged addresses relies
on normal socket recovery or the decoder watchdog. The watchdog reconnects
after 25 seconds without decoded frames, even when metadata is still arriving.
The old producer exits before the next one can write to the same timeline.

The OS routes normal default-device changes. A stop callback or three missed
one-second callback checks triggers a fresh device. The player explicitly
stops the native worker before teardown so a disconnected Pulse server cannot
leave it waiting in the audio loop. Failed opens retry with a delay capped
at eight seconds. The stream continues buffering while output is unavailable.
Pause, volume, mute and rewind history belong to the player and survive
device replacement. Recovery cannot retrieve audio missed during an outage.

## Verification

```sh
python3 tools/go-player/audit.py
python3 tools/go-player/audit.py --all --rewind 15
```

The harness runs each station in a fresh Linux mount namespace containing the
executable, glibc, name resolution configuration, TLS certificates, a writable
output directory, and an empty executable search path. It uses bubblewrap and
a paced miniaudio null device. On the host, Python independently parses the Ogg
pages, checks the final granule and preskip, and decodes the resulting Opus clip
with libopus. Each run writes its own logs, clip files, and results JSON under
`build/go-player/audit-*/`. CPU time and peak RSS come from the player process.

The catalog command checks 15 seconds of rewind, a non-silent two-second
clip, resumed playback and return to live. The default command checks WBZ-FM,
ESPN New York, BBC Radio 5 Live and WBUR with a 30-second rewind.

### Live disk rewind check

After staging the native dependencies with the build script, run:

```sh
python3 -B tools/go-player/disk_audit.py
python3 -B tools/go-player/disk_audit.py wbz-fm wbur
python3 -B tools/go-player/disk_audit.py --cross-page sportsnet-590
```

The default checks the entire catalog in groups of up to four concurrent
streams. Each runs in an opt-in engine test with 20 ms timed rendering and
a fresh 30-minute disk ring. After 12 seconds of playback, the test clears
the read-ahead cache, confirms the first page was spilled, seeks back ten
seconds and compares every replayed sample with an independent two-second
snapshot from the file. It exports that selection, returns live and checks
that rendering resumes. Python then verifies Ogg duration and non-silent
Opus audio with the system libopus. This check uses the shared engine
without the desktop window, audio server or physical output.

The `--cross-page` variant renders 15 seconds and replays seconds 5–7,
spanning two spilled pages. The default replays seconds 2–4.
Use `--output DIR` to choose a disk-backed filesystem for the temporary
files, test binary and results. The default is `build/go-player/`. Clips
are temporary. Keep failure logs private as they may contain stream URLs.

### Full history check

Generate two short stereo test inputs on a development machine. FFmpeg is
only used here to manufacture fixtures. The measured player runs with an
empty executable search path. Run from the repository root.

```sh
tone='aevalsrc=0.3*sin(2*PI*440*t)|0.3*sin(2*PI*880*t):s=48000:d=2'
ffmpeg -f lavfi -i "$tone" -c:a aac -b:a 128k -f adts build/go-player/tone.aac
ffmpeg -f lavfi -i "${tone/48000/44100}" -c:a libmp3lame -b:a 128k -write_xing 0 -id3v2_version 0 build/go-player/tone.mp3
python3 -B tools/go-player/soak.py build/go-player/tone.aac
python3 -B tools/go-player/soak.py build/go-player/tone.mp3
```

The loopback server drops the first connection, then sends more than 30
minutes of audio at accelerated speed. The test fills and wraps the ring
while paused, seeks back 1800 seconds, saves and independently decodes the
oldest two seconds, resumes and returns to live. This measures storage and
decoder load. It does not simulate 30 minutes of real network conditions.

### Extended playback and failure injection

After generating both fixtures above, run these checks from the repository root.

```sh
python3 -B tools/go-player/audit.py --rewind 300
python3 -B tools/go-player/soak.py build/go-player/tone.aac --windows 4
python3 -B tools/go-player/soak.py build/go-player/tone.mp3 --windows 4
python3 -B tools/go-player/network.py
dbus-run-session -- python3 -B tools/go-player/recovery.py
```

The network test requires unprivileged user and network namespaces, util-linux
and iproute2. It changes addresses on private loopback, then serves empty ID3
tags until the player replaces the stalled request. The device test uses
PipeWire, pipewire-pulse, a policy-only WirePlumber session and pactl. It
changes virtual sinks, removes the active one, suspends just the player for
six seconds with SIGSTOP, resumes it with SIGCONT, and restarts the private
Pulse service. These tools are development dependencies only.

### Recording verification

After creating the two tone fixtures, run the isolated recovery audit and
optional live check. Both use temporary libraries with empty executable
search paths for the player and the recorder.

```sh
python3 -B tools/go-player/recording_audit.py
python3 -B tools/go-player/recording_audit.py --live
python3 -B tools/go-player/recording_audit.py --playback
```

The local audit forces an AAC disconnect, resumes with MP3, simulates
suspend, kills and restarts the recorder, and independently decodes linked
parts. It checks weekly post-roll, the slot limit, client exit, and explicit
deletion of a generated fixture. The live audit records WBZ-FM, BBC Radio
5 Live and WBUR concurrently for one minute and decodes all three files.

The `--playback` audit uses the generated recovery library, a paced null
device and an empty executable search path. It verifies four-part playback,
missing media, clean and forced-exit resume, offline bookmarks, exact clip
lengths, original-source offsets, relinking and return to a loopback station.
Unit tests check sample continuity, pitch, source positions, corrupt pages,
and seeks across a synthetic twelve-hour timeline. The latter repeats an
encoded page with corrected checksums and timestamps. It is a seek test,
not a twelve-hour listening session.

### Phase 2 Linux x86-64 measurements

With saved playback the stripped player measured 10,228,072 bytes (9.75 MiB),
or 4.07 MiB with gzip. The earlier recorder-only build was 9.64 MiB.
Before saved playback, all 37 stations passed a 10-second rewind and all four reference
stations passed five-minute playback and rewind. Both sets produced
non-silent two-second clips without reconnects. The four-window accelerated
runs used 71.1 MiB peak RSS for AAC and 72.4 MiB for MP3. Each processed
over two hours of input while paused, then replayed audio from the oldest
retained portion. These are process measurements with a paced null device.

The isolated Linux tests passed with virtual speakers and simulated suspend.
Physical suspend, Bluetooth and USB hardware, long real-time listening,
other Linux distributions, Windows and macOS still need verification.
The desktop UI and Omarchy controller protocol remain
in the existing application.

## Codec licensing

Yakker's code is MIT-licensed. The AAC decoder is MIT-licensed and credits
miniaac (0BSD) for its codebooks and scalefactor tables and oxideav-aac (MIT)
for its SBR and parametric stereo tables. The standalone binary carries
the license texts for Yakker, its Go modules, libopus and libopusenc.
Run `yakker-go -credits` to read them. The decoder documents AAC patent
considerations separately in its [upstream README](https://github.com/gen2brain/aac/tree/v0.2.1#license).
