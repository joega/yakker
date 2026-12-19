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
	plan := p.planLocked(start, end)
	a := &FrozenAudio{frames: end - start, tail: plan.tail, skip: plan.skip}
	if plan.count > 0 {
		a.packets = make([]byte, plan.count*int64(len(packet{})))
		a.sizes = make([]uint16, plan.count)
		var scratch []byte
		if err := p.copyPacketsLocked(plan.base, a.packets, &scratch); err != nil {
			return nil, err
		}
		for i := range a.sizes {
			a.sizes[i] = uint16(len(packet{}))
		}
	}
	return a, nil
}

// Pin the raw tail before releasing the player lock for any disk I/O.
// The compressed prefix includes decoder preroll and encoder delay.
type freezePlan struct {
	base, count, skip int64
	tail              []int16
}

func (p *Player) planLocked(start, end int64) (plan freezePlan) {
	split := min(end, max(start, p.end-recent))
	if split < end {
		plan.tail = make([]int16, (end-split)*2)
		n := copy(plan.tail, p.tail[split%recent*2:])
		copy(plan.tail[n:], p.tail[:])
	}
	if start < split {
		plan.base = max(p.reader.minimum, (start+p.delay)/block-preroll)
		plan.count = (split-1+p.delay)/block + 1 - plan.base
		plan.skip = start + p.delay - plan.base*block
	}
	return plan
}

// Called with p.mu held. A cold read temporarily drops the lock; the
// producer may advance or wrap, but must never substitute newer audio.
func (p *Player) copyPacketsLocked(base int64, dst []byte, scratch *[]byte) error {
	const size = int64(len(packet{}))
	for len(dst) > 0 {
		index := base % p.packets.slots
		offset := index % pageSize
		n := min(int64(len(dst))/size, pageSize-offset, p.packets.slots-index)
		data := p.packets.pages[index/pageSize]
		if p.end/block >= base+p.packets.slots || base < p.reader.minimum ||
			(p.disk != nil && p.end/(block*pageSize) >= base/pageSize+int64(len(p.packets.pages))) {
			return errors.New("clip expired during read")
		}
		if data == nil {
			if p.disk == nil {
				return errors.New("missing rewind page")
			}
			if *scratch == nil {
				*scratch = make([]byte, pageBytes)
			}
			if err := p.readPage(base/pageSize, *scratch); err != nil {
				return err
			}
			copy(dst, (*scratch)[offset*size:(offset+n)*size])
		} else {
			for j := int64(0); j < n; j++ {
				copy(dst[j*size:], data[offset+j][:])
			}
		}
		base += n
		dst = dst[n*size:]
	}
	return nil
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
