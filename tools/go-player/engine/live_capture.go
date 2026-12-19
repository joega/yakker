package engine

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
)

var (
	ErrCaptureInterrupted = errors.New("recording source closed")
	ErrCaptureLagged      = errors.New("recording could not keep up with live audio")
)

// LiveCapture supplies unmuted stereo frames from a fixed rewind selection
// and optionally continues with each subsequent block on this same stream.
// Start and End are immutable frame bounds [Start, End) at subscription.
type LiveCapture struct {
	Start, End int64
	player     *Player
	live       chan *stereo
	reuse      chan *stereo
	terminal   error // published by closing live under Player.mu

	readMu              sync.Mutex
	closed              bool
	decoder             reader
	packet              packet
	packets             io.Reader
	spool               *os.File
	position, remaining int64
	pending             []int16
	active              *stereo
}

// Subscribe snapshots [start, live edge) and follows the producer. Holding
// the registration and boundary under the same lock prevents gaps and repeats.
func (p *Player) Subscribe(start int64) (*LiveCapture, error) {
	return p.subscribe(start, 0, true, false)
}

// SubscribeAll starts at the oldest retained frame allowed by the caller.
func (p *Player) SubscribeAll(floor int64) (*LiveCapture, error) {
	return p.subscribe(floor, 0, true, true)
}

// SubscribeRange pins a finite selection for a streaming export. A start
// of -1 selects all retained history before end.
func (p *Player) SubscribeRange(start, end int64) (*LiveCapture, error) {
	return p.subscribe(start, end, false, start == -1)
}

func (p *Player) subscribe(start, end int64, follow, oldest bool) (*LiveCapture, error) {
	p.mu.Lock()
	if oldest {
		start = max(start, p.first())
	}
	if follow {
		end = p.end
	}
	if p.closed || p.liveOnly || start < p.first() || start > end || end > p.end || (!follow && start == end) {
		p.mu.Unlock()
		return nil, errors.New("selection outside rewind history")
	}
	c := &LiveCapture{Start: start, End: end}
	if follow {
		// Allocate PCM blocks on demand, capped at 90 s while encoding
		// the prefix or catching up with a bursty HLS source.
		c.player = p
		c.live = make(chan *stereo, 90*Rate/block)
		c.reuse = make(chan *stereo, 8)
		if p.captures == nil {
			p.captures = make(map[*LiveCapture]struct{})
		}
		p.captures[c] = struct{}{}
	}
	plan := p.planLocked(start, end)
	c.pending = plan.tail
	c.position = plan.skip
	c.remaining = end - start - int64(len(plan.tail)/2)
	err := c.snapshotLocked(p, plan)
	p.mu.Unlock()
	if err == nil && plan.count > 0 {
		err = c.decoder.init()
	}
	if err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// A long recording must not copy the whole rewind buffer into RAM. Spool
// compressed packets in a private, delete-on-close file in bounded batches.
// No file creation, read, write or decoding holds up the playback callback.
func (c *LiveCapture) snapshotLocked(p *Player, plan freezePlan) error {
	const batch = 8 * pageSize
	if plan.count == 0 {
		return nil
	}
	size := plan.count * int64(len(packet{}))
	data := make([]byte, min(size, batch*int64(len(packet{}))))
	var scratch []byte
	for plan.count > 0 {
		n := min(plan.count, batch)
		chunk := data[:n*int64(len(packet{}))]
		if err := p.copyPacketsLocked(plan.base, chunk, &scratch); err != nil {
			return err
		}
		if c.spool == nil && plan.count == n {
			c.packets = bytes.NewReader(chunk)
			return nil
		}
		p.mu.Unlock()
		var err error
		if c.spool == nil {
			dir := os.TempDir()
			if p.disk != nil {
				dir = filepath.Dir(p.disk.file.Name())
			}
			c.spool, err = createRewindFile(dir)
		}
		if err == nil {
			_, err = c.spool.Write(chunk)
		}
		p.mu.Lock()
		if err != nil {
			return err
		}
		plan.count -= n
		plan.base += n
	}
	c.packets = bufio.NewReaderSize(io.NewSectionReader(c.spool, 0, size), pageBytes)
	return nil
}

// Called only by the single producer, with p.mu held. A slow consumer
// receives its continuous part followed by an explicit error, never a gap.
func (c *LiveCapture) publishLocked(pcm *stereo) {
	if len(c.live) == cap(c.live) {
		c.sealLocked(ErrCaptureLagged)
		return
	}
	var b *stereo
	select {
	case b = <-c.reuse:
	default:
		b = new(stereo)
	}
	*b = *pcm
	c.live <- b
}

func (c *LiveCapture) sealLocked(err error) {
	if _, ok := c.player.captures[c]; ok {
		delete(c.player.captures, c)
		c.terminal = err
		close(c.live)
	}
}

// Stop seals the stream immediately. ReadPCM drains the prefix and all
// published frames before reporting EOF. It is safe to call during a read.
func (c *LiveCapture) Stop() {
	if c.player != nil {
		c.player.mu.Lock()
		c.sealLocked(io.EOF)
		c.player.mu.Unlock()
	}
}

// ReadPCM returns a count of stereo frames. Reads may be short. Only after
// the frozen prefix has been read does it wait for live audio.
func (c *LiveCapture) ReadPCM(dst []int16) (int, error) {
	c.readMu.Lock()
	defer c.readMu.Unlock()
	if c.closed {
		return 0, os.ErrClosed
	}
	if len(dst) < 2 {
		return 0, nil
	}
	if c.remaining > 0 {
		pcm, err := c.decoder.read(func(_ int64) *packet {
			if _, err := io.ReadFull(c.packets, c.packet[:]); err != nil {
				return nil
			}
			return &c.packet
		}, c.position)
		if err != nil {
			return 0, err
		}
		n := min(int64(len(dst)/2), int64(len(pcm)/2), c.remaining)
		copy(dst, pcm[:n*2])
		c.position += n
		c.remaining -= n
		if c.remaining == 0 {
			c.releasePrefix()
		}
		return int(n), nil
	}
	if len(c.pending) == 0 {
		if c.live == nil {
			return 0, io.EOF
		}
		b, ok := <-c.live
		if !ok {
			return 0, c.terminal
		}
		c.active = b
		c.pending = b[:]
	}
	n := min(len(dst)/2, len(c.pending)/2)
	copy(dst, c.pending[:n*2])
	c.pending = c.pending[n*2:]
	if len(c.pending) == 0 {
		c.pending = nil
		if c.active != nil {
			select {
			case c.reuse <- c.active:
			default:
			}
			c.active = nil
		}
	}
	return n, nil
}

// Export consumes a finite SubscribeRange selection without materializing
// its PCM. Cancellation or an encoder error never publishes a partial clip.
func (c *LiveCapture) Export(ctx context.Context, path string) error {
	if c.player != nil {
		return errors.New("export requires a fixed selection")
	}
	return saveStream(ctx, path, Rate, func(emit func([]int16)) error {
		var buf stereo
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			n, err := c.ReadPCM(buf[:])
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			emit(buf[:2*n])
		}
	})
}

func (c *LiveCapture) releasePrefix() {
	c.decoder.close()
	c.packets = nil
	if c.spool != nil {
		c.spool.Close()
		c.spool = nil
	}
}

// Close releases an abandoned or fully drained stream and wakes a blocked
// reader. Closing the player itself still allows frozen frames to be drained.
func (c *LiveCapture) Close() {
	c.Stop()
	c.readMu.Lock()
	defer c.readMu.Unlock()
	if c.closed {
		return
	}
	c.closed = true
	c.releasePrefix()
	c.pending, c.active, c.live, c.reuse = nil, nil, nil, nil
}
