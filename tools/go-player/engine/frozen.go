package engine

/*
#include <opus.h>
*/
import "C"

import (
	"context"
	"errors"
	"unsafe"
)

// FrozenAudio owns the original Opus packets, decoder preroll and any
// uncompressed live tail. A file replacement or ring wrap cannot move a cut.
type FrozenAudio struct {
	packets      []byte
	sizes        []uint16
	skip, frames int64
	tail         []int16
}

func (a *FrozenAudio) Frames() int64 { return a.frames }

func (p *Player) Freeze(start, end int64) (*FrozenAudio, error) {
	if start < 0 || end <= start || end-start > 120*Rate {
		return nil, errors.New("invalid clip range")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if start < p.first() || end > p.end {
		return nil, errors.New("clip outside rewind buffer")
	}
	split := min(end, max(start, p.end-recent))
	a := &FrozenAudio{frames: end - start}
	if split < end {
		a.tail = make([]int16, (end-split)*2)
		n := copy(a.tail, p.tail[split%recent*2:])
		copy(a.tail[n:], p.tail[:])
	}
	if start < split {
		base := max(p.reader.minimum, (start+p.delay)/block-preroll)
		count := (split-1+p.delay)/block + 1 - base
		a.skip = start + p.delay - base*block
		a.packets = make([]byte, count*int64(len(packet{})))
		a.sizes = make([]uint16, count)
		const size = int64(len(packet{}))
		var buf []byte
		for i := int64(0); i < count; {
			index := (base + i) % p.packets.slots
			offset := index % pageSize
			n := min(count-i, pageSize-offset, p.packets.slots-index)
			data := p.packets.pages[index/pageSize]
			if p.disk != nil && p.end/(block*pageSize) >= (base+i)/pageSize+int64(len(p.packets.pages)) {
				return nil, errors.New("clip expired during read")
			}
			if data == nil {
				if buf == nil {
					buf = make([]byte, pageBytes)
				}
				if err := p.readPage((base+i)/pageSize, buf); err != nil {
					return nil, err
				}
				copy(a.packets[i*size:], buf[offset*size:(offset+n)*size])
			} else {
				for j := int64(0); j < n; j++ {
					copy(a.packets[(i+j)*size:], data[offset+j][:])
				}
			}
			for j := int64(0); j < n; j++ {
				a.sizes[i+j] = uint16(len(packet{}))
			}
			i += n
		}
	}
	return a, nil
}

// Freeze captures the same preroll as SeekFrames and reads through the last
// selected packet. Bound compressed storage for untrusted saved files.
func (s *SavedFile) Freeze(ctx context.Context, start, end int64) (*FrozenAudio, error) {
	if start < 0 || end <= start || end > s.length || end-start > 120*Rate {
		return nil, errors.New("invalid clip range")
	}
	a := &FrozenAudio{frames: end - start, packets: make([]byte, 0, (end-start)/3), sizes: make([]uint16, 0, (end-start)/block+64)}
	s.capture = a
	defer func() { s.capture = nil }()
	if err := s.SeekFrames(start); err != nil {
		return nil, err
	}
	var buf [4096]int16
	for s.position < end {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if _, err := s.ReadPCM(buf[:2*min(int64(len(buf)/2), end-s.position)]); err != nil {
			return nil, err
		}
	}
	return a, nil
}

// Walk decodes with independent state. Samples are valid only during emit.
func (a *FrozenAudio) Walk(ctx context.Context, from, to int64, emit func([]int16)) error {
	if from < 0 || to <= from || to > a.frames {
		return errors.New("invalid selection")
	}
	split := a.frames - int64(len(a.tail)/2)
	if from < split {
		var rc C.int
		dec := C.opus_decoder_create(Rate, 2, &rc)
		if rc != 0 {
			return opusError(rc)
		}
		defer C.opus_decoder_destroy(dec)
		var pcm [5760 * 2]int16
		pos := -a.skip
		data := a.packets
		limit := min(split, to)
		for _, size := range a.sizes {
			if err := ctx.Err(); err != nil {
				return err
			}
			n := int64(C.opus_decode(dec, (*C.uchar)(unsafe.Pointer(&data[0])), C.opus_int32(size), (*C.opus_int16)(unsafe.Pointer(&pcm[0])), 5760, 0))
			if n <= 0 {
				return errPage
			}
			data = data[size:]
			if pos+n > from {
				emit(pcm[2*max(0, from-pos) : 2*min(n, limit-pos)])
			}
			pos += n
			if pos >= limit {
				break
			}
		}
		if pos < limit {
			return errPage
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if to > split {
		emit(a.tail[2*max(0, from-split) : 2*(to-split)])
	}
	return nil
}
func (a *FrozenAudio) Samples(ctx context.Context, from, to int64) ([]int16, error) {
	if from < 0 || to <= from || to > a.frames {
		return nil, errors.New("invalid selection")
	}
	pcm := make([]int16, 0, 2*(to-from))
	err := a.Walk(ctx, from, to, func(chunk []int16) { pcm = append(pcm, chunk...) })
	return pcm, err
}
