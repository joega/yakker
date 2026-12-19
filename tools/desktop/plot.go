//go:build gio

package main

import (
	"context"
	"fmt"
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
	"gioui.org/widget/material"
	"github.com/joega/yakker/tools/go-player/engine"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

// Decode once on a separate reader. An abandoned seek or part never owns
// the audio device or publishes a result into a newer recording.
type savedWave struct {
	id           string
	cancel       context.CancelFunc
	result       chan []uint16
	peaks        []uint16
	bins, detail []uint16
	over         bool
	hoverX       float32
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
	if p.quickMenu != nil {
		if p.active() && h.ID == "" && !p.liveOnly && p.quickMenu.generation == p.generation && !p.quick.Busy {
			p.quickOptions(g)
			return
		}
		p.quickMenu = nil
	}
	n := width(g) / 4
	if n == 0 {
		return
	}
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
	// Reuse the downsample buffers while the window is visible. History
	// supplies four measurements per bar to retain gaps between phrases.
	if cap(w.bins) < n {
		w.bins = make([]uint16, n)
	}
	peaks := w.bins[:n]
	clear(peaks)
	var available, behind, edge int64
	if h.ID != "" {
		select {
		case w.peaks = <-w.result:
			w.result = nil
		default:
		}
		waveBins(peaks, w.peaks)
		available = h.Length
	} else if p.active() {
		end, pos, _ := p.stats()
		edge, available, behind = end, p.available(end), max(0, end-pos)
		if !p.liveOnly {
			if p.remote != nil {
				waveBins(peaks, p.state.Peaks)
			} else {
				if cap(w.detail) < n*4 {
					w.detail = make([]uint16, n*4)
				}
				p.p.WaveformFrom(w.detail[:n*4], p.historyFloor)
				waveBins(peaks, w.detail[:n*4])
			}
		}
	}
	// Keep the caption buttons outside the drag target, including at the
	// live edge. A short, waveform-only strip can still receive keyboard input.
	hh := height(g)
	captions := hh >= 64
	if captions {
		hh -= 27
	}
	at(g, 0, 0, width(g), hh, func(g C) {
		p.waveStrip(g, v, h, peaks, available, behind, edge)
	})
	if captions {
		p.waveCaption(g, v, h, hh, available, behind)
	}
}

// Blend the peak and mean of each bin. A single loud instant should
// remain visible without making every spoken syllable look equally loud.
func waveBins(dst, src []uint16) {
	if len(src) == 0 {
		return
	}
	for i := range dst {
		start := i * len(src) / len(dst)
		end := max(start+1, (i+1)*len(src)/len(dst))
		var peak, total int
		for _, a := range src[start:end] {
			peak = max(peak, int(a))
			total += int(a)
		}
		dst[i] = uint16((peak + 2*total/(end-start)) / 3)
	}
}

func (p *panel) waveStrip(g C, v view, h engine.Playhead, peaks []uint16, available, behind, edge int64) {
	w, hh := width(g), height(g)
	seekable := available > 0
	if seekable {
		p.timelineFocus(g, h)
		p.wave.pointer(g)
	} else {
		p.wave.over = false
	}
	changed := p.timeline.Update(g)
	if changed && seekable {
		g.Execute(key.FocusCmd{Tag: &p.timeline})
		if h.ID == "" || !p.timeline.Dragging() {
			p.check(p.seek(float64(p.timeline.Value)))
		} else {
			p.pendingSeek = true
		}
	} else if !p.timeline.Dragging() {
		if p.pendingSeek && seekable {
			p.check(p.seek(float64(p.timeline.Value)))
		} else {
			p.timeline.Value = float32(min(1, max(0, v.fraction)))
		}
		p.pendingSeek = false
	}
	pos := min(w-2, int(p.timeline.Value*float32(w)))
	top := 2
	if hh >= 70 {
		top = 23
	}
	center := (hh + top) / 2
	maxHeight := hh - top - 8
	high := uint16(4000)
	for _, a := range peaks {
		high = max(high, a)
	}
	dim := blend(p.bg, p.fg, 33)
	if !seekable {
		dim = blend(p.bg, p.fg, 17)
	}
	if m := p.clipStart; m != nil {
		if !seekable || h.ID != "" || m.generation != p.generation || m.frame < edge-available || m.frame > edge {
			p.clipStart = nil
		} else {
			x := min(w-2, int((m.frame-(edge-available))*int64(w)/available))
			if pos > x {
				box(g, x, top, pos-x, hh-top, 0, blend(p.bg, p.bookmarkColor(), 18))
			}
			box(g, x, top, 2, hh-top, 0, p.bookmarkColor())
		}
	}
	for i, a := range peaks {
		x := i * w / len(peaks)
		c := dim
		if x < pos && seekable {
			c = p.accent
		}
		// Distribute the crest across neighbours but leave actual silence
		// untouched. Linear scaling keeps dynamic range on loud streams.
		level := int(a)
		if level > 0 && i > 0 && i < len(peaks)-1 {
			level = (int(peaks[i-1]) + 4*level + int(peaks[i+1])) / 6
		}
		size := 2 + maxHeight*level/int(high)
		box(g, x, center-size/2, 2, size, 0, c)
	}
	if !seekable {
		return
	}
	if h.ID == "" {
		for _, m := range p.liveMarks() {
			if m.Frame >= edge-available && m.Frame <= edge {
				x := int((m.Frame - (edge - available)) * int64(w) / available)
				p.icon(g, max(0, min(w-14, x-7)), 0, 14, p.bookmarkColor(), icons.ActionBookmark)
			}
		}
	} else if !p.l.clip && p.snapshot != nil {
		for i := range p.snapshot.Recordings {
			r := &p.snapshot.Recordings[i]
			if r.ID != h.ID {
				continue
			}
			c := p.bookmarkColor()
			for _, m := range r.Bookmarks {
				x := int(float64(w) * m.Position / seconds(h.Length))
				p.icon(g, max(0, min(w-14, x-7)), 0, 14, c, icons.ActionBookmark)
			}
			break
		}
	}
	box(g, pos, top, 2, hh-top-1, 0, p.fg)
	if p.th != nil {
		f := p.timeline.Value
		x := pos
		preview := p.wave.over || p.timeline.Dragging()
		if p.wave.over && !p.timeline.Dragging() {
			f = p.wave.hoverX
			x = min(w-1, int(float32(w)*f))
			box(g, x, top, 1, hh-top, 0, p.sub)
		}
		if preview || (h.ID == "" && behind > sampleRate && p.status == "" && !v.reconnecting) {
			value := timelineTime(available, f, h.ID == "", preview)
			p.waveTip(g, x, value)
		}
	}
	pointer.CursorPointer.Add(g.Ops)
	p.timeline.Layout(g, layout.Horizontal, 0)
	if g.Focused(&p.timeline) {
		widget.Border{Width: 2, Color: p.accent, CornerRadius: 4}.Layout(g, func(g C) D { return D{Size: g.Constraints.Max} })
	}
}

func (p *panel) bookmarkColor() ink {
	if on(p.bg).R < 100 {
		return hex("#8e5100")
	}
	return hex("#f3c66b")
}

func (w *savedWave) pointer(g C) {
	// Observe movement without stealing the slider's press or drag.
	defer pointer.PassOp{}.Push(g.Ops).Pop()
	event.Op(g.Ops, &w.over)
	for {
		ev, ok := g.Event(pointer.Filter{Target: &w.over, Kinds: pointer.Enter | pointer.Move | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		e := ev.(pointer.Event)
		w.over = (e.Kind == pointer.Enter || e.Kind == pointer.Move) && e.Source == pointer.Mouse
		if w.over {
			w.hoverX = min(1, max(0, e.Position.X/float32(g.Constraints.Max.X)))
		}
	}
}

func timelineTime(length int64, f float32, live, precise bool) string {
	frac := float64(f)
	if live {
		frac = 1 - frac
	}
	n := int64(math.Round(frac * float64(length)))
	if precise {
		tenths := (n + sampleRate/20) / (sampleRate / 10)
		s := fmt.Sprintf("%d:%02d.%d", tenths/600, tenths/10%60, tenths%10)
		if live {
			return "−" + s
		}
		return s
	}
	return fmt.Sprintf("%d:%02d behind", n/sampleRate/60, n/sampleRate%60)
}

func (p *panel) waveTip(g C, x int, value string) {
	l := material.Label(p.th, 12, value)
	l.Color = p.fg
	w := min(width(g), len([]rune(value))*7+18)
	left := max(0, min(width(g)-w, x-w/2))
	fill := blend(p.bg, p.fg, 13)
	box(g, left, 0, w, 21, 6, fill)
	at(g, left, 0, w, 21, func(g C) { layout.Center.Layout(g, l.Layout) })
	for i := range 4 {
		box(g, min(width(g)-8, max(x-4, 0))+i, 21+i, 8-i*2, 1, 0, fill)
	}
}

func (p *panel) waveCaption(g C, v view, h engine.Playhead, y int, available, behind int64) {
	w := width(g)
	box(g, 0, y, w, 1, 0, p.line)
	label := v.detail
	active := p.active() && h.ID == "" && v.play == "Pause" && (p.liveOnly && v.played > 0 || available > 0 && behind <= sampleRate)
	if h.ID == "" && !v.reconnecting && available > 0 && w >= 410 {
		if p.historyExpired() && p.status == "" {
			label = "Earlier audio expired · At oldest available audio"
		} else {
			label = "−" + clock(available)
			p.liveControls(g, y+1)
		}
	}
	p.label(g, 0, y+1, w-94, 26, 13, p.sub, false, label)
	if v.reconnecting {
		p.hit(g, "retryStream", "Retry now", w-88, y+1, 88, 26, 7, func() { p.check(p.retryStream()) }, func(g C) {
			box(g, 0, 0, 88, 26, 7, blend(p.bg, p.accent, 14))
			p.label(g, 12, 0, 76, 26, 13, p.accent, true, "Retry now")
		})
		return
	}
	p.hit(g, "live", "Go live", w-82, y+1, 82, 26, 7, func() { p.check(p.live()) }, func(g C) {
		if active {
			box(g, 33, 10, 6, 6, 3, p.accent)
			p.label(g, 45, 0, 36, 26, 13, p.accent, true, "LIVE")
		} else {
			p.label(g, 17, 0, 48, 26, 13, p.accent, true, "Go live")
			p.icon(g, 65, 5, 16, p.accent, icons.CommunicationCallMade)
		}
	})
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
