# Yakker 2.0 standalone engine · Phase 1

A Linux x86-64 terminal player with the 37-station Yakker catalog embedded at build time.
Go handles HTTP, direct streams, HLS playlist refresh, MPEG-TS audio extraction, playback
position, reconnects, and 30 minutes of compressed history. AAC uses gen2brain/aac v0.2.1,
MP3 uses go-mp3, and Opus exports use statically linked libopusenc and libopus.
Audio output goes through miniaudio to PulseAudio (including PipeWire's Pulse server)
or ALSA on Linux. The player runs entirely in process.
The engine package owns streaming, decoding, history and export. The terminal
client owns station selection, commands and the device. The existing Omarchy
app and its installation remain independent.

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
current playhead. Clips can be 1 to 60 seconds long anywhere in retained audio.
Spaces in filenames work. Existing files are protected.

## History and recovery

The timeline advances in 20 ms blocks of 48 kHz stereo audio. The last two
seconds are also available as direct PCM. Older audio uses 128 kbps constant
bitrate Opus, about 27.5 MiB for the packet ring. This trades an extra lossy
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

On Linux x86-64 the stripped player measured 8,965,000 bytes (8.55 MiB),
or 3.66 MiB with gzip. Peak process RSS across two full-buffer trials was
67.6–68.4 MiB for AAC and 71.9–72.4 MiB for MP3. These measurements use the
paced null device. Physical audio, older Linux distributions, Windows and
macOS still need testing. Desktop UI, scheduled recording and the Omarchy
controller protocol remain in the existing application.

## Codec licensing

Yakker's code is MIT-licensed. The AAC decoder is MIT-licensed and credits
miniaac (0BSD) for its codebooks and scalefactor tables and oxideav-aac (MIT)
for its SBR and parametric stereo tables. The standalone binary carries
the license texts for Yakker, its Go modules, libopus and libopusenc.
Run `yakker-go -credits` to read them. The decoder documents AAC patent
considerations separately in its [upstream README](https://github.com/gen2brain/aac/tree/v0.2.1#license).
