// Package engine owns a single station's audio timeline independently of the UI
// and output device. Positions count stereo frames at 48 kHz.
package engine

/*
#cgo LDFLAGS: -lopus -lm
#include <opus.h>
static int configure(OpusEncoder *e, int *delay) {
    int rc = opus_encoder_ctl(e, OPUS_SET_BITRATE(128000));
    if (!rc) rc = opus_encoder_ctl(e, OPUS_SET_VBR(0));
    if (!rc) rc = opus_encoder_ctl(e, OPUS_SET_COMPLEXITY(5));
    if (!rc) rc = opus_encoder_ctl(e, OPUS_GET_LOOKAHEAD(delay));
    return rc;
}
static void reset_decoder(OpusDecoder *d) { opus_decoder_ctl(d, OPUS_RESET_STATE); }
*/
import "C"

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"unsafe"
)

const (
	Rate    = 48000
	Seconds = 30 * 60
	block   = 960 // 20 ms
	preroll = 6
	recent  = 2 * Rate
)

type packet [320]byte

// Reserve indices for the full rewind window, but commit 5.12 seconds
// at a time. Only the producer allocates pages, once per physical slot.
const pageSize = 256

type history struct {
	slots int64
	pages []*[pageSize]packet
}

func newHistory(slots int) history {
	return history{int64(slots), make([]*[pageSize]packet, (slots+pageSize-1)/pageSize)}
}
func (h *history) at(index int64) *packet {
	i := index % h.slots
	return &h.pages[i/pageSize][i%pageSize]
}

type stereo [block * 2]int16

type Player struct {
	refresh             chan error
	captures            map[*LiveCapture]struct{}
	closed              bool
	mu                  sync.Mutex
	encoder             *C.OpusEncoder
	pending             stereo
	filled              int
	packets             history
	disk                *diskHistory
	encoded             packet
	peaks               []uint16
	delay, capacity     int64
	tail                [recent * 2]int16
	reader              reader
	end, cursor, played int64
	paused, muted       bool
	expired             bool
	liveOnly, deferred  bool
	floor               int64
	volume              int
}

func New(seconds int) (*Player, error) {
	if seconds < 1 || seconds > Seconds {
		return nil, errors.New("invalid history duration")
	}
	p := &Player{refresh: make(chan error, 1), capacity: int64(seconds) * Rate, volume: 100, packets: newHistory(seconds*50 + preroll + 2)}
	var rc, delay C.int
	p.encoder = C.opus_encoder_create(Rate, 2, C.OPUS_APPLICATION_AUDIO, &rc)
	if rc != 0 {
		return nil, opusError(rc)
	}
	if rc = C.configure(p.encoder, &delay); rc != 0 {
		p.Close()
		return nil, opusError(rc)
	}
	p.delay = int64(delay)
	if err := p.reader.init(); err != nil {
		p.Close()
		return nil, err
	}
	return p, nil
}
func opusError(rc C.int) error { return fmt.Errorf("opus: %s", C.GoString(C.opus_strerror(rc))) }

// Close after the producer and output device have stopped.
func (p *Player) Close() {
	p.mu.Lock()
	p.closed = true
	for c := range p.captures {
		c.sealLocked(ErrCaptureInterrupted)
	}
	p.mu.Unlock()
	if p.encoder != nil {
		C.opus_encoder_destroy(p.encoder)
		p.encoder = nil
	}
	p.reader.close()
	if d := p.disk; d != nil {
		select {
		case <-d.done:
			return
		default:
		}
		close(d.stop)
		<-d.done
		d.file.Close()
	}
}

// Append has one producer. Publish complete packets and their original PCM
// together so the output callback never waits for the encoder.
func (p *Player) Append(samples []int16) error {
	if len(samples)%2 != 0 {
		return errors.New("incomplete stereo frame")
	}
	for len(samples) > 0 {
		n := copy(p.pending[p.filled:], samples)
		p.filled += n
		samples = samples[n:]
		if p.filled < len(p.pending) {
			break
		}
		p.filled = 0
		p.mu.Lock()
		// Keep a short PCM runway in live-only mode. If input bursts ahead
		// of playback, retain the backlog rather than dropping unheard audio.
		if p.liveOnly && !p.paused && p.end+block-p.cursor <= recent-preroll*block {
			if !p.deferred {
				clear(p.packets.pages)
				p.reader.index = -1
				p.deferred = true
			}
			p.floor = max(0, p.end+block-recent+preroll*block)
			p.publishBlock()
			p.mu.Unlock()
			continue
		}
		deferred, end := p.deferred, p.end
		p.mu.Unlock()
		if deferred {
			// Only this producer writes tail. Fill all needed decoder preroll
			// before publishing a frame that would overwrite an older PCM block.
			for pos := max(0, end-recent); pos < end; pos += block {
				if err := p.encodeBlock(pos, p.tail[2*(pos%recent):]); err != nil {
					return err
				}
			}
		}
		if err := p.encodeBlock(end, p.pending[:]); err != nil {
			return err
		}
		p.mu.Lock()
		p.deferred = false
		p.publishBlock()
		p.mu.Unlock()
	}
	return nil
}

// SetLiveOnly permits discarding played audio until a pause. It never
// changes the configured rewind capacity or the quality of retained audio.
func (p *Player) SetLiveOnly(v bool) { p.mu.Lock(); p.liveOnly = v; p.mu.Unlock() }

func (p *Player) encodeBlock(pos int64, pcm []int16) error {
	pkt := &p.encoded
	rc := C.opus_encode(p.encoder, (*C.opus_int16)(unsafe.Pointer(&pcm[0])), block, (*C.uchar)(&pkt[0]), C.opus_int32(len(pkt)))
	if rc < 0 {
		return opusError(rc)
	}
	if int(rc) != len(pkt) {
		return errors.New("unexpected Opus packet size")
	}
	p.mu.Lock()
	idx := (pos / block) % p.packets.slots
	if p.packets.pages[idx/pageSize] == nil {
		p.packets.pages[idx/pageSize] = new([pageSize]packet)
	}
	*p.packets.at(idx) = *pkt
	data := p.packets.pages[idx/pageSize]
	spill := p.disk != nil && !p.disk.failed && idx%pageSize == pageSize-1
	p.mu.Unlock()
	if spill {
		p.spill(pos/(block*pageSize), data)
	}
	return nil
}
func (p *Player) publishBlock() {
	for c := range p.captures {
		c.publishLocked(&p.pending)
	}
	if p.peaks != nil {
		p.peaks[(p.end/block)%p.packets.slots] = Peak(p.pending[:])
	}
	copy(p.tail[(p.end%recent)*2:], p.pending[:])
	p.end += block
	if floor := p.first(); p.cursor < floor {
		if p.paused {
			p.expired = true
		}
		p.cursor = floor
	}
}

type reader struct {
	dec     *C.OpusDecoder
	pcm     stereo
	index   int64
	minimum int64
}

func (r *reader) init() error {
	var rc C.int
	r.dec = C.opus_decoder_create(Rate, 2, &rc)
	r.index = -1
	if rc != 0 {
		return opusError(rc)
	}
	return nil
}
func (r *reader) close() {
	if r.dec != nil {
		C.opus_decoder_destroy(r.dec)
		r.dec = nil
	}
}

// An Opus packet includes encoder delay. Warm the decoder on earlier packets
// after a seek, even when the requested position is the oldest retained frame.
func (r *reader) read(at func(int64) *packet, position int64) ([]int16, error) {
	index := position / block
	if index != r.index && index != r.index+1 {
		C.reset_decoder(r.dec)
		r.index = max(r.minimum, index-preroll) - 1
	}
	for r.index < index {
		pkt := at(r.index + 1)
		if pkt == nil {
			return nil, errors.New("missing rewind packet")
		}
		rc := C.opus_decode(r.dec, (*C.uchar)(&pkt[0]), C.opus_int32(len(packet{})), (*C.opus_int16)(unsafe.Pointer(&r.pcm[0])), block, 0)
		if rc != block {
			return nil, opusError(rc)
		}
		r.index++
	}
	return r.pcm[position%block*2:], nil
}

func (p *Player) first() int64 { return max(p.floor, p.end-p.capacity) }
func (p *Player) Render(out []byte) {
	clear(out)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.paused {
		return
	}
	for len(out) >= 4 && p.cursor < p.end {
		var pcm []int16
		if p.cursor >= p.end-recent {
			pcm = p.tail[p.cursor%recent*2:]
		} else {
			var err error
			if !p.warm() {
				return
			}
			pcm, err = p.reader.read(p.packetAt, p.cursor+p.delay)
			if err != nil {
				return
			}
		}
		n := min(int64(len(pcm)/2), int64(len(out)/4), p.end-p.cursor)
		if !p.muted {
			dst := out[:4*n]
			gain := int32(p.volume)
			for i, v := range pcm[:2*n] {
				binary.LittleEndian.PutUint16(dst[2*i:], uint16(int32(v)*gain/100))
			}
		}
		out = out[4*n:]
		p.cursor += n
		p.played += n
	}
}
func (p *Player) SeekFrames(delta int64) int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	old := p.cursor
	p.expired = false
	p.cursor += max(p.first()-old, min(delta, p.end-old))
	p.warm()
	return p.cursor - old
}

// PlayFrom resumes at an absolute frame in retained history. Check and move
// under one lock so an expired bookmark cannot jump to unrelated audio.
func (p *Player) PlayFrom(frame int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.liveOnly || frame < p.first() || frame > p.end {
		return false
	}
	p.cursor, p.paused, p.expired = frame, false, false
	p.warm()
	return true
}

func (p *Player) Live() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cursor = max(p.first(), p.end-Rate/8)
	p.paused, p.expired = false, false
}
func (p *Player) Pause(v bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.paused = v
	if !v {
		p.expired = false
	}
}

// HistoryExpired reports forced displacement of a paused playhead. Both
// clients can read the notice until resume, explicit seek or Go live.
func (p *Player) HistoryExpired() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.expired
}
func (p *Player) Mute(v bool)  { p.mu.Lock(); p.muted = v; p.mu.Unlock() }
func (p *Player) Volume(v int) { p.mu.Lock(); p.volume = min(100, max(0, v)); p.mu.Unlock() }
func (p *Player) Stats() (end, cursor, played int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.end, p.cursor, p.played
}

// Clip snapshots only the required packets and recent PCM. Decode outside
// the device lock with independent state. Gain and mute never affect exports.
func (p *Player) Clip(frames int64) ([]int16, error) {
	return p.clipAt(frames, -1)
}

// ClipRange uses absolute frame positions, independent of playback or mute.
func (p *Player) ClipRange(start, end int64) ([]int16, error) {
	if start < 0 || end <= start {
		return nil, errors.New("invalid clip range")
	}
	return p.clipAt(end-start, end)
}
func (p *Player) clipAt(frames, end int64) ([]int16, error) {
	if frames <= 0 || frames > 120*Rate {
		return nil, errors.New("clip must be at most 120 seconds")
	}
	if end < 0 {
		_, end, _ = p.Stats()
	}
	a, err := p.Freeze(end-frames, end)
	if err != nil {
		return nil, err
	}
	return a.Samples(context.Background(), 0, frames)
}
