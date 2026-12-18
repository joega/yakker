#!/usr/bin/env bash
# Package the diagnostic binaries separately from the player. The tone is
# synthetic. Only this build-time fixture generator uses ffmpeg.
set -euo pipefail
src=$(cd "$(dirname "$0")" && pwd)
cd "$src/../../build/windows"
tone='aevalsrc=0.3*sin(2*PI*440*t)|0.3*sin(2*PI*880*t):s=44100:d=2'
ffmpeg -nostdin -loglevel error -y -f lavfi -i "$tone" -c:a libmp3lame -b:a 128k -write_xing 0 -id3v2_version 0 tone.mp3
sed 's/$/\r/' "$src/windows-qa.cmd" > windows-qa.cmd
archive=Yakker-phase5g-windows-x64-tests.zip
files=(Yakker.exe windows-qa.cmd tone.mp3 desktop.test.exe recording.test.exe engine.test.exe LICENSE.txt THIRD-PARTY.txt MinGW-runtime.txt station-artwork.md)
sha256sum "${files[@]}" > QA-SHA256.txt
zip -q -9 -FS "$archive" "${files[@]}" QA-SHA256.txt
sha256sum "$archive" > "$archive.sha256"
