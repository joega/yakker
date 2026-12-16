//go:build gio

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

// Freeze a bounded window so the incoming stream cannot move either marker.
// Frame offsets are relative to this immutable snapshot until export.
type cutEditor struct {
	pcm                   []int16
	source                recording.Clip
	base, in, out, cursor int64
	end                   bool
	loop                  bool
	path                  widget.Editor
	overview, zoom        widget.Float
	zoomStart             int64
	bars                  []uint16
}

func (p *panel) beginCut() {
	if err := p.prepareCut(); err != nil {
		p.check(err)
		return
	}
	if !p.expanded {
		p.expandForEditor()
	}
	p.status = ""
}
func (p *panel) expandForEditor() { p.expanded = true; p.resize() }
func (p *panel) prepareCut() error {
	if p.p == nil {
		return errors.New("start playback before making a clip")
	}
	h := p.l.deck.Head()
	var first, last, pos int64
	if h.ID == "" {
		last, pos, _ = p.p.Stats()
		first = last - p.available(last)
	} else {
		last, pos = h.Length, h.Frame
	}
	if last-first < sampleRate/2 {
		return errors.New("wait for at least half a second of audio")
	}
	// Retain context after the out point for adjustments.
	base := max(first, min(pos-90*sampleRate, last-120*sampleRate))
	limit := min(last, base+120*sampleRate)
	c := &cutEditor{base: base, cursor: pos - base}
	c.out = max(sampleRate/2, c.cursor)
	c.in = max(0, c.out-30*sampleRate)
	if h.ID == "" {
		pcm, err := p.p.ClipRange(base, limit)
		if err != nil {
			return err
		}
		c.pcm = pcm
		c.source.StationName = p.r.current.Name
	} else {
		path, err := p.l.path(h.ID, p.l.clip)
		if err != nil {
			return err
		}
		file, err := engine.OpenSaved(path, h.Length)
		if err != nil {
			return err
		}
		defer file.Close()
		if err = file.SeekFrames(base); err != nil {
			return err
		}
		c.pcm = make([]int16, (limit-base)*2)
		if _, err = file.ReadPCM(c.pcm); err != nil {
			return err
		}
		if p.l.clip {
			reply, err := p.r.backend.Request(recording.Request{Action: "clipPath", ID: h.ID})
			if err != nil {
				return err
			}
			original := reply.Clip
			c.source = recording.Clip{StationName: original.StationName, SourceRecordingID: original.SourceRecordingID, SourceTitle: original.SourceTitle, SourceStart: original.SourceStart}
		} else {
			c.source.SourceRecordingID = h.ID
			for _, item := range p.l.items {
				if item.ID == h.ID {
					c.source.StationName = item.StationName
					c.source.SourceTitle = item.Label
				}
			}
		}
	}
	c.path = input(filepath.Join(p.snapshot.Settings.Folder, time.Now().Format("Yakker-20060102-150405.opus")))
	c.bars = waveBins(c.pcm, 600)
	p.cut = c
	return nil
}
func waveBins(samples []int16, n int) []uint16 {
	bins := make([]uint16, n)
	for i := range bins {
		bins[i] = engine.Peak(samples[i*len(samples)/n : (i+1)*len(samples)/n])
	}
	return bins
}
func (c *cutEditor) length() int64 { return int64(len(c.pcm) / 2) }
func (c *cutEditor) marker() int64 {
	if c.end {
		return c.out
	}
	return c.in
}
func (c *cutEditor) move(pos int64) {
	if c.end {
		c.out = max(c.in+sampleRate/2, min(pos, c.length()))
	} else {
		c.in = max(0, min(pos, c.out-sampleRate/2))
	}
}
func (p *panel) closeCut() {
	if p.cut != nil {
		p.l.preview.set(nil)
		p.cut = nil
		p.status = ""
	}
}
func (p *panel) previewCut(which string) {
	c := p.cut
	if which == "Loop" && c.loop {
		p.l.preview.set(nil)
		c.loop = false
		return
	}
	a, b := c.in, c.out
	c.loop = which == "Loop"
	switch which {
	case "Start":
		b = min(b, a+3*sampleRate)
	case "End":
		a = max(a, b-3*sampleRate)
	}
	samples := c.pcm[2*a : 2*b]
	if c.loop {
		p.l.preview.set(samples)
	} else {
		p.l.preview.playOnce(samples)
	}
}
func (p *panel) saveCut() error {
	c := p.cut
	source := c.source
	if source.SourceRecordingID != "" {
		source.SourceStart += seconds(c.base + c.in)
	}
	path := strings.TrimSpace(c.path.Text())
	if !filepath.IsAbs(path) {
		return errors.New("enter an absolute .opus file path")
	}
	if err := p.l.export(path, c.pcm[2*c.in:2*c.out], source); err != nil {
		return err
	}
	p.closeCut()
	p.switchTab("Clips")
	return p.refresh()
}
func (p *panel) cutPlot(g C, zoom bool) {
	c := p.cut
	span := c.length()
	start := int64(0)
	marker := c.cursor
	slider := &c.overview
	bins := c.bars
	if zoom {
		slider = &c.zoom
		marker = c.marker()
		span = min(span, 6*sampleRate)
		if !slider.Dragging() {
			c.zoomStart = max(0, min(marker-span/2, c.length()-span))
		}
		start = c.zoomStart
		bins = waveBins(c.pcm[2*start:2*(start+span)], width(g)/3)
	}
	if slider.Update(g) {
		marker = start + int64(float64(slider.Value)*float64(span))
		if zoom {
			p.moveCut(marker)
			marker = c.marker()
		} else {
			c.cursor = marker
		}
	} else {
		slider.Value = float32(marker-start) / float32(span)
	}
	w, h := width(g), height(g)
	for x := 0; x < w; x += 3 {
		frame := start + int64(x)*span/int64(w)
		col := blend(p.bg, p.fg, 28)
		if frame >= c.in && frame < c.out {
			col = p.accent
		}
		size := 2 + int(bins[x*len(bins)/w])*(h-4)/32768
		box(g, x, (h-size)/2, 2, size, 1, col)
	}
	box(g, min(w-2, int((marker-start)*int64(w)/span)), 0, 2, h, 1, p.fg)
	slider.Layout(g, layout.Horizontal, 0)
}
func (p *panel) moveCut(pos int64) {
	p.l.preview.set(nil)
	p.cut.loop = false
	p.cut.move(pos)
}
func (p *panel) cutView(g C) {
	c := p.cut
	w := width(g)
	if !g.Focused(&c.path) && !g.Focused(&p.search) {
		for {
			ev, ok := g.Event(key.Filter{Name: "I"}, key.Filter{Name: "O"}, key.Filter{Name: key.NameLeftArrow}, key.Filter{Name: key.NameRightArrow})
			if !ok {
				break
			}
			k, ok := ev.(key.Event)
			if !ok || k.State != key.Press {
				continue
			}
			switch k.Name {
			case "I", "O":
				c.end = k.Name == "O"
				p.moveCut(c.cursor)
			case key.NameLeftArrow:
				p.moveCut(c.marker() - sampleRate/20)
			case key.NameRightArrow:
				p.moveCut(c.marker() + sampleRate/20)
			}
		}
	}
	p.label(g, 24, 13, w-145, 36, 22, p.fg, true, "Edit clip")
	p.chip(g, "cutCancel", "Cancel", w-111, 15, 86, false, p.closeCut)
	p.label(g, 24, 56, w-48, 24, 14, p.sub, false, fmt.Sprintf("%s   ·   %.2f seconds selected", c.source.StationName, seconds(c.out-c.in)))
	at(g, 25, 90, w-50, 68, func(g C) { p.cutPlot(g, false) })
	p.label(g, 25, 164, w-50, 24, 13, p.sub, false, fmt.Sprintf("Cursor  %.2fs    ·    Click above, then set start (I) or end (O)", seconds(c.base+c.cursor)))
	for i, name := range []string{"Start", "End"} {
		end := i == 1
		pos := c.in
		if end {
			pos = c.out
		}
		x := 24 + i*((w-42)/2)
		p.chip(g, name+"marker", fmt.Sprintf("%s   %.2fs", name, seconds(c.base+pos)), x, 201, (w-42)/2-77, c.end == end, func() { c.end = end })
		p.chip(g, name+"set", "Set", x+(w-42)/2-71, 201, 64, false, func() { c.end = end; p.moveCut(c.cursor) })
	}
	at(g, 25, 251, w-50, 60, func(g C) { p.cutPlot(g, true) })
	p.chip(g, "earlier", "−0.05 s", 24, 321, 86, false, func() { p.moveCut(c.marker() - sampleRate/20) })
	p.chip(g, "later", "+0.05 s", 118, 321, 86, false, func() { p.moveCut(c.marker() + sampleRate/20) })
	p.label(g, 218, 321, w-240, 34, 13, p.sub, false, "Drag the zoomed waveform to trim")
	for i, name := range []string{"Start", "End", "Loop"} {
		label := "Preview " + strings.ToLower(name)
		if i == 2 && c.loop {
			label = "Stop loop"
		}
		p.chip(g, "preview"+name, label, 24+i*135, 375, 128, i == 2 && c.loop, func() { p.previewCut(name) })
	}
	p.label(g, 24, 423, w-48, 22, 13, p.sub, false, "Save as  ·  Opus audio")
	p.field(g, &c.path, 24, 450, w-156, "Absolute path ending in .opus")
	p.chip(g, "pickcut", "Save as…", w-120, 452, 96, false, func() { p.browse("save", "Export Opus clip", &c.path) })
	p.chip(g, "saveClip", "Save clip", 24, 508, 115, true, func() { p.check(p.saveCut()) })
	p.label(g, 151, 508, w-175, 34, 13, p.red, false, p.status)
}
func (p *panel) clips(g C, y int) {
	if p.locate != "" {
		p.field(g, &p.clipPath, 24, y, width(g)-156, "New path to the same .opus file")
		p.chip(g, "pickclip", "Browse", width(g)-120, y+2, 96, false, func() { p.browse("open", "Locate clip", &p.clipPath) })
		p.chip(g, "relink", "Locate file", 24, y+52, 110, true, func() {
			err := p.libraryAction("locate-clip", p.locate, p.clipPath.Text())
			if err == nil {
				p.locate = ""
			}
			p.check(err)
		})
		p.chip(g, "locateCancel", "Cancel", 144, y+52, 96, false, func() { p.locate = "" })
		return
	}
	q := p.filterRows(g, y, "Search clips by title, station or source")
	var rows []entry
	for _, c := range p.snapshot.Clips {
		if !strings.Contains(strings.ToLower(c.Title+" "+c.StationName+" "+c.SourceTitle), q) {
			continue
		}
		var actions []option
		if c.Playable {
			actions = append(actions, option{"Play", func() { p.check(p.openSaved(func() error { return p.l.play(c.ID, true, true) })) }})
		}
		if c.Playable {
			actions = append(actions, option{"Show", func() { p.reveal(c.Path) }})
		}
		if c.SourceRecordingID != "" {
			actions = append(actions, option{"Original", func() { p.check(p.openSaved(func() error { return p.l.jump(c.SourceRecordingID, c.SourceStart) })) }})
		}
		actions = append(actions, option{"Locate", func() { p.locate = c.ID; p.clipPath = input(c.Path) }}, p.destructive(c.ID, "Unlist", func() { p.check(p.libraryAction("remove-clip", c.ID)) }))
		rows = append(rows, entry{c.ID, c.Title, fmt.Sprintf("%s   ·   %.2fs   ·   %.10s", c.StationName, c.DurationSeconds, c.CreatedAt), "", actions})
	}
	p.rows(g, y+48, rows, "No matching clips. Choose Clip while listening.")
}
