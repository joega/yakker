package engine

/*
#cgo LDFLAGS: -lopusenc -lopus -lm
#include <opusenc.h>
#include <yakker_mp3.h>

static OggOpusEnc *clip_encoder(int rate, int *err) {
 OggOpusComments *tags = ope_comments_create();
 if (!tags) { *err=OPE_ALLOC_FAIL; return NULL; }
 OggOpusEnc *enc = ope_encoder_create_pull(tags, rate, 2, 0, err);
 ope_comments_destroy(tags);
 return enc;
}
*/
import "C"

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"unsafe"

	"github.com/gen2brain/aac"
	_ "github.com/gen2brain/malgo" // links miniaudio, including dr_mp3
	"github.com/joega/yakker/internal/recording"
)

type sampleSink func(pcm []int16, rate int) error // interleaved stereo

func skipID3(r *bufio.Reader) error {
	for {
		prefix, err := r.Peek(3)
		if err != nil {
			return err
		}
		if string(prefix) != "ID3" {
			return nil
		}
		h, err := r.Peek(10)
		if err != nil {
			return err
		}
		size := 0
		for _, b := range h[6:10] {
			if b >= 128 {
				return errors.New("invalid ID3 length")
			}
			size = size*128 + int(b)
		}
		if size > 4<<20 {
			return errors.New("oversized ID3 tag")
		}
		if h[3] == 4 && h[5]&16 != 0 {
			size += 10
		}
		if _, err = io.CopyN(io.Discard, r, int64(size+10)); err != nil {
			return err
		}
	}
}

func decode(r *bufio.Reader, sink sampleSink) error {
	if err := skipID3(r); err != nil {
		return err
	}
	b, err := r.Peek(8)
	if len(b) < 2 {
		return err
	}
	// Reject known non-radio containers immediately instead of scanning a
	// potentially endless body for a coincidental MP3 sync word.
	if len(b) >= 4 {
		switch string(b[:4]) {
		case "OggS", "fLaC", "RIFF":
			return errUnsupportedAudio
		}
	}
	if len(b) >= 8 && string(b[4:8]) == "ftyp" {
		return errUnsupportedAudio
	}
	if b[0] == 0xff && b[1]&0xf6 == 0xf0 {
		return decodeAAC(r, sink)
	}
	return decodeMP3(r, sink)
}

// Supply enough lookahead for a full standard Layer III frame and its
// next header. The high-level file reader buffers too much for live radio.
func decodeMP3(r *bufio.Reader, sink sampleSink) error {
	const lookahead = 2048
	r = bufio.NewReaderSize(r, lookahead)
	var dec C.ma_dr_mp3dec
	var info C.ma_dr_mp3dec_frame_info
	var pcm [C.MA_DR_MP3_MAX_SAMPLES_PER_FRAME]int16
	C.ma_dr_mp3dec_init(&dec)
	skipped := 0
	for {
		data, err := r.Peek(lookahead)
		if len(data) < 4 {
			return err
		}
		frames := int(C.ma_dr_mp3dec_decode_frame(&dec, (*C.ma_uint8)(&data[0]), C.int(len(data)), unsafe.Pointer(&pcm[0]), &info))
		used := int(info.frame_bytes)
		if used <= 0 || used > len(data) {
			return fmt.Errorf("%w: invalid MP3 frame length", errUnsupportedAudio)
		}
		if frames == 0 {
			// A failed search may include the beginning of a valid frame.
			// Keep enough overlap to decode it on the next read.
			if used == len(data) && err == nil {
				used = 512
			}
			skipped += used
			if skipped > 32768 {
				return fmt.Errorf("%w: lost MP3 synchronization", errUnsupportedAudio)
			}
			r.Discard(used)
			continue
		}
		r.Discard(used)
		skipped = 0
		if info.layer != 3 || (info.channels != 1 && info.channels != 2) || frames > len(pcm)/2 {
			return fmt.Errorf("%w: unsupported MP3 frame", errUnsupportedAudio)
		}
		if info.channels == 1 {
			for i := frames - 1; i >= 0; i-- {
				pcm[2*i], pcm[2*i+1] = pcm[i], pcm[i]
			}
		}
		if e := sink(pcm[:2*frames], int(info.sample_rate)); e != nil {
			return e
		}
	}
}

func decodeAAC(r *bufio.Reader, sink sampleSink) error {
	var dec *aac.Decoder
	var skipped, failed int
	var samples []float32
	pcm := make([]int16, 0, 8192)
	for {
		if err := skipID3(r); err != nil {
			return err
		}
		head, err := r.Peek(7)
		if err != nil {
			return err
		}
		n := int(head[3]&3)<<11 | int(head[4])<<3 | int(head[5]>>5)
		if head[0] != 255 || head[1]&0xf6 != 0xf0 || n <= 7 || head[2]>>2&15 >= 13 {
			if skipped >= 32768 {
				return fmt.Errorf("%w: lost ADTS synchronization", errUnsupportedAudio)
			}
			r.Discard(1)
			skipped++
			continue
		}
		frame, err := r.Peek(n)
		if err != nil {
			return err
		}
		if dec == nil {
			h, e := aac.ParseADTS(frame)
			err = e
			if err == nil {
				dec, err = aac.NewDecoder(h.Config)
			}
		}
		if err == nil {
			samples, err = dec.DecodeADTS(samples[:0], frame)
		}
		if err != nil {
			// Seek the next sync word instead of trusting a damaged length.
			dec = nil
			failed++
			if failed >= 8 {
				return fmt.Errorf("%w: repeated AAC decode errors: %w", errUnsupportedAudio, err)
			}
			r.Discard(1)
			continue
		}
		r.Discard(n)
		failed, skipped = 0, 0
		if len(samples) == 0 {
			continue
		}
		cfg := dec.Config()
		rate := cfg.SampleRate
		if cfg.SBR && cfg.ExtSampleRate > 0 {
			rate = cfg.ExtSampleRate
		}
		if cfg.Channels != 1 && cfg.Channels != 2 {
			return fmt.Errorf("%w: unsupported channel count %d", errUnsupportedAudio, cfg.Channels)
		}
		pcm = pcm[:0]
		for _, f := range samples {
			v := int16(min(32767, max(-32768, int(f*32768))))
			pcm = append(pcm, v)
			if cfg.Channels == 1 {
				pcm = append(pcm, v)
			}
		}
		if err := sink(pcm, rate); err != nil {
			return err
		}
	}
}

func SaveClip(path string, pcm []int16, rate int) error {
	if len(pcm) == 0 {
		return errors.New("empty clip")
	}
	return saveStream(context.Background(), path, rate, func(emit func([]int16)) error { emit(pcm); return nil })
}
func (a *FrozenAudio) Export(ctx context.Context, path string, from, to int64) error {
	return saveStream(ctx, path, Rate, func(emit func([]int16)) error { return a.Walk(ctx, from, to, emit) })
}
func saveStream(ctx context.Context, path string, rate int, stream func(func([]int16)) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".yakker-*.opus")
	if err != nil {
		return err
	}
	// Keep the original handle through encoding. Reopening a temp name via C
	// can lose Windows path information and breaks exclusive creation.
	err = encodeClip(f, rate, stream)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close(), ctx.Err()); err == nil {
		err = recording.PublishAudio(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

func encodeClip(f *os.File, rate int, stream func(func([]int16)) error) error {
	var rc C.int
	enc := C.clip_encoder(C.int(rate), &rc)
	if enc == nil {
		return opeError(rc)
	}
	defer C.ope_encoder_destroy(enc)
	var writeErr error
	err := stream(func(chunk []int16) {
		if writeErr != nil || len(chunk) == 0 {
			return
		}
		writeErr = opeError(C.ope_encoder_write(enc, (*C.opus_int16)(unsafe.Pointer(&chunk[0])), C.int(len(chunk)/2)))
		if writeErr == nil {
			writeErr = writeOpusPages(enc, f)
		}
	})
	if err != nil || writeErr != nil {
		return errors.Join(err, writeErr)
	}
	if err = opeError(C.ope_encoder_drain(enc)); err != nil {
		return err
	}
	return writeOpusPages(enc, f)
}
