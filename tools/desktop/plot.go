//go:build gio

package main

import (
	"context"
	"io"
	"math"
	"os"
	"sync"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/joega/yakker/tools/go-player/engine"
)

// Decode once on a separate reader. An abandoned seek or part never owns
// the audio device or publishes a result into a newer recording.
type savedWave struct {
	id     string
	cancel context.CancelFunc
	result chan []uint16
	peaks  []uint16
}

func (w *savedWave) stop() {
	if w.cancel != nil {
		w.cancel()
	}
	*w = savedWave{}
}

// Cache a small number of completed waveforms, never an open reader.
type peakEntry struct {
	file   os.FileInfo
	length int64
	peaks  []uint16
}
type peakCache struct {
	mu    sync.Mutex
	slots [8]peakEntry
	next  int
}

func (c *peakCache) load(ctx context.Context, path string, length int64) []uint16 {
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	same := func(other os.FileInfo) bool {
		return other != nil && os.SameFile(info, other) && info.ModTime() == other.ModTime() && info.Size() == other.Size()
	}
	c.mu.Lock()
	for _, slot := range c.slots {
		if slot.length == length && same(slot.file) {
			c.mu.Unlock()
			return slot.peaks
		}
	}
	c.mu.Unlock()
	peaks := savedPeaks(ctx, path, length)
	after, err := os.Stat(path)
	if ctx.Err() != nil || err != nil || !same(after) || len(peaks) == 0 {
		return nil
	}
	c.mu.Lock()
	c.slots[c.next] = peakEntry{info, length, peaks}
	c.next = (c.next + 1) % len(c.slots)
	c.mu.Unlock()
	return peaks
}
func savedPeaks(ctx context.Context, path string, length int64) []uint16 {
	f, err := engine.OpenSaved(path, length)
	if err != nil {
		return nil
	}
	defer f.Close()
	peaks := make([]uint16, 1024)
	var pcm [4096]int16
	var pos int64
	for pos < length && ctx.Err() == nil {
		index := int(pos * int64(len(peaks)) / length)
		limit := (int64(index+1)*length + int64(len(peaks)) - 1) / int64(len(peaks))
		n, err := f.ReadPCM(pcm[:2*min(limit-pos, int64(len(pcm)/2))])
		peaks[index] = max(peaks[index], engine.Peak(pcm[:2*n]))
		pos += int64(n)
		if err == io.EOF && pos == length {
			break
		}
		if err != nil || n == 0 {
			return nil
		}
	}
	return peaks
}
func (p *panel) plot(g C, v view, h engine.Playhead) {
	n := width(g) / 4
	if n == 0 {
		return
	}
	peaks := make([]uint16, n)
	w := &p.wave
	if w.id != h.ID {
		p.pendingSeek = false
		w.stop()
		w.id = h.ID
		if h.ID != "" {
			worker := listener{backend: p.l.backend, clip: p.l.clip}
			ctx, cancel := context.WithCancel(p.ctx)
			out := make(chan []uint16, 1)
			w.cancel, w.result = cancel, out
			go func() {
				path, err := worker.path(h.ID, worker.clip)
				if err != nil {
					out <- nil
					return
				}
				out <- p.peakCache.load(ctx, path, h.Length)
			}()
		}
	}
	if h.ID != "" {
		select {
		case w.peaks = <-w.result:
			w.result = nil
		default:
		}
		for i, a := range w.peaks {
			idx := i * n / len(w.peaks)
			peaks[idx] = max(peaks[idx], a)
		}
	} else if p.active() {
		if !p.liveOnly {
			if p.remote != nil {
				for i, a := range p.state.Peaks {
					idx := i * n / len(p.state.Peaks)
					peaks[idx] = max(peaks[idx], a)
				}
			} else {
				p.p.WaveformFrom(peaks, p.historyFloor)
			}
		}
	}
	seekable := h.ID != ""
	if !seekable && p.active() && !p.liveOnly {
		end, _, _ := p.stats()
		seekable = p.available(end) > 0
	}
	if seekable {
		p.timelineFocus(g, h)
	}
	if p.timeline.Update(g) {
		if seekable {
			g.Execute(key.FocusCmd{Tag: &p.timeline})
		}
		if h.ID == "" || !p.timeline.Dragging() {
			p.check(p.seek(float64(p.timeline.Value)))
		} else {
			p.pendingSeek = true
		}
	} else if !p.timeline.Dragging() {
		if p.pendingSeek {
			p.pendingSeek = false
			p.check(p.seek(float64(p.timeline.Value)))
		} else {
			p.timeline.Value = float32(v.fraction)
		}
	}
	pos := int(p.timeline.Value * float32(width(g)))
	high := uint16(4000)
	for _, a := range peaks {
		high = max(high, a)
	}
	for i, a := range peaks {
		size := 2 + int(math.Pow(float64(a)/float64(high), .7)*float64(height(g)-6))
		x := i * width(g) / n
		c := blend(p.bg, p.fg, 28)
		if x < pos {
			c = p.accent
		}
		box(g, x, (height(g)-size)/2, 2, size, 0, c)
	}
	if p.active() {
		box(g, min(width(g)-2, pos), 0, 2, height(g), 1, p.fg)
	}
	if seekable {
		pointer.CursorPointer.Add(g.Ops)
		p.timeline.Layout(g, layout.Horizontal, 0)
		if g.Focused(&p.timeline) {
			widget.Border{Width: 2, Color: p.accent, CornerRadius: 4}.Layout(g, func(g C) D { return D{Size: g.Constraints.Max} })
		}
	}
}

func (p *panel) timelineFocus(g C, h engine.Playhead) {
	tag := &p.timeline
	event.Op(g.Ops, tag)
	for {
		ev, ok := g.Event(key.FocusFilter{Target: tag}, key.Filter{Focus: tag, Name: key.NameHome}, key.Filter{Focus: tag, Name: key.NameEnd})
		if !ok {
			break
		}
		if k, ok := ev.(key.Event); ok && k.State == key.Press {
			if k.Name == key.NameHome {
				p.check(p.seek(0))
			} else {
				p.check(p.seek(1))
			}
		}
	}
	semantic.DescriptionOp("Timeline. Left and right seek 30 seconds. Home and End seek to the limits.").Add(g.Ops)
	if h.ID != "" {
		semantic.LabelOp(clock(h.Frame) + " of " + clock(h.Length)).Add(g.Ops)
	} else {
		end, pos, _ := p.stats()
		semantic.LabelOp(clock(max(0, end-pos)) + " behind live, " + clock(p.available(end)) + " buffered").Add(g.Ops)
	}
}
