package engine

/*
#cgo LDFLAGS: -lopusenc -lopus -lm
#include <stdlib.h>

#include <opusenc.h>

static int save_opus(const char *path, short *pcm, int frames, int rate) {
    int err = OPE_OK;
    OggOpusComments *tags = ope_comments_create();
    if (!tags) return OPE_ALLOC_FAIL;
    OggOpusEnc *enc = ope_encoder_create_file(path, tags, rate, 2, 0, &err);
    ope_comments_destroy(tags);
    if (!enc) return err;
    err = ope_encoder_write(enc, pcm, frames);
    if (err == OPE_OK) err = ope_encoder_drain(enc);
    ope_encoder_destroy(enc);
    return err;
}
*/
import "C"

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"unsafe"

	"github.com/gen2brain/aac"
	mp3 "github.com/hajimehoshi/go-mp3"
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
	b, err := r.Peek(2)
	if err != nil {
		return err
	}
	if b[0] == 0xff && b[1]&0xf6 == 0xf0 {
		return decodeAAC(r, sink)
	}
	dec, err := mp3.NewDecoder(r)
	if err != nil {
		return fmt.Errorf("MP3: %w", err)
	}
	buf := make([]byte, 4608)
	pcm := make([]int16, len(buf)/2)
	for {
		n, err := io.ReadFull(dec, buf)
		for i := 0; i < n/2; i++ {
			pcm[i] = int16(binary.LittleEndian.Uint16(buf[i*2:]))
		}
		if n >= 4 {
			if e := sink(pcm[:n/4*2], dec.SampleRate()); e != nil {
				return e
			}
		}
		if err != nil {
			return err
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
				return errors.New("lost ADTS synchronization")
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
				return fmt.Errorf("repeated AAC decode errors: %w", err)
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
			return fmt.Errorf("unsupported channel count %d", cfg.Channels)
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
	f, err := os.CreateTemp(filepath.Dir(path), ".yakker-*.opus")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Close(); err != nil {
		return err
	}
	name := C.CString(f.Name())
	defer C.free(unsafe.Pointer(name))
	rc := C.save_opus(name, (*C.short)(unsafe.Pointer(&pcm[0])), C.int(len(pcm)/2), C.int(rate))
	if rc != 0 {
		return errors.New(C.GoString(C.ope_strerror(rc)))
	}
	return os.Link(f.Name(), path) // Publish only complete clips; never replace a user's file.
}
