#!/usr/bin/env bash
set -euo pipefail
if [[ ${2:-} == --copied ]]; then
    header=$1/miniaudio.h
else
    go mod download github.com/gen2brain/malgo
    ln -sf "$(go list -m -f '{{.Dir}}' github.com/gen2brain/malgo)/miniaudio.h" miniaudio.h
    header=miniaudio.h
    ln -sf "$(readlink -f miniaudio.h)" "$1/miniaudio.h"
fi
# malgo already links dr_mp3. Extract just its frame declarations from
# the exact miniaudio header used for the implementation, avoiding a
# duplicated decoder or a hand-maintained copy of the C structs.
{
    echo '#include <miniaudio.h>'
    sed -n '/^#define MA_DR_MP3_MAX_PCM_FRAMES_PER_MP3_FRAME /,/^MA_API int ma_dr_mp3dec_decode_frame(.*);$/p' "$header"
} > "$1/yakker_mp3.h"
test "$(grep -c '^MA_API int ma_dr_mp3dec_decode_frame(.*);$' "$1/yakker_mp3.h")" = 1
test "$(wc -l < "$1/yakker_mp3.h")" -lt 40
