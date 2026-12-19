//go:build gio

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/gesture"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

// Freeze a bounded window so the incoming stream cannot move either marker.
// Frame offsets are relative to this immutable snapshot until export.
type cutEditor struct {
	ctx                   context.Context
	audio                 *engine.FrozenAudio
	detail                []uint16
	saving                bool
	previewID             int
	previewActive         bool
	source                recording.Clip
	base, in, out, cursor int64
	end                   bool
	loop                  bool
	path                  widget.Editor
	overview              gesture.Drag
	trimHandle            bool
	trimOffset            int64
	zoom                  widget.Float
	zoomBars              []uint16
	zoomStart             int64
	bars                  []uint16
}

func (p *panel) beginCut()        { p.check(p.prepareCut()) }
func (p *panel) expandForEditor() { p.expanded = true; p.resize() }

// UI state is captured before dispatch. Only the desktop loop can publish a
// result. Tests without an event loop run the same work synchronously.
func (p *panel) cutWork(work func() error, finish func(error)) error {
	if p.events == nil {
		err := work()
		finish(err)
		return err
	}
	p.handoff.Add(1)
	go func() {
		defer p.handoff.Done()
		err := work()
		p.post(func() { finish(err) })
	}()
	return nil
}

type livePoint struct {
	generation uint64
	frame      int64
}

func (p *panel) markClip(keyName key.Name) {
	if keyName == key.NameEscape {
		if p.clipStart != nil {
			p.clipStart = nil
			p.liveNotice("Clip start cleared")
		}
		return
	}
	end, pos, _ := p.stats()
	if keyName == "I" {
		if pos < end-p.available(end) || p.available(end) == 0 {
			p.liveNotice("Wait for rewind audio")
			return
		}
		p.clipStart = &livePoint{p.generation, pos}
		p.liveNotice("Clip start marked · O to finish · Esc to clear")
		return
	}
	if p.clipStart == nil || p.clipStart.generation != p.generation {
		p.liveNotice("Press I to mark the clip start first")
		return
	}
	if err := p.prepareCutRange(p.clipStart); err != nil {
		p.liveNotice(err.Error())
	}
}

func (p *panel) prepareCut() error { return p.prepareCutRange(nil) }
func (p *panel) prepareCutRange(start *livePoint) error {
	if p.playbackOnly() {
		return errors.ErrUnsupported
	}
	if p.cutCancel != nil {
		return nil
	}
	if !p.active() {
		return errors.New("start playback before making a clip")
	}
	h := p.head()
	var first, last, pos int64
	if h.ID == "" {
		last, pos, _ = p.stats()
		first = last - p.available(last)
	} else {
		last, pos = h.Length, h.Frame
	}
	if last-first < sampleRate/2 {
		return errors.New("wait for at least half a second of audio")
	}
	// Retain context after the out point for adjustments.
	base := max(first, min(pos-90*sampleRate, last-120*sampleRate))
	if start != nil {
		if h.ID != "" || start.generation != p.generation || start.frame < first {
			return errors.New("Clip start expired · Press I to mark again")
		}
		if pos-start.frame < sampleRate/2 {
			return errors.New("Choose an end at least 0.5s after the start")
		}
		if pos-start.frame > 120*sampleRate {
			return errors.New("Use Quick save or a bookmark for clips over 2 minutes")
		}
		base = min(base, start.frame)
	}
	limit := min(last, base+120*sampleRate)
	c := &cutEditor{base: base, cursor: pos - base}
	c.out = max(sampleRate/2, c.cursor)
	c.in = max(0, c.out-30*sampleRate)
	if start != nil {
		c.in = start.frame - base
	}
	ctx, cancel := context.WithCancel(p.ctx)
	p.cutCancel = cancel
	c.ctx = ctx
	player, owner, remote, generation := p.p, p.r, p.remote, p.generation
	l := listener{backend: p.l.backend, clip: p.l.clip, items: p.l.items}
	name := p.r.current.Name
	c.path = input(filepath.Join(p.snapshot.Settings.Folder, time.Now().Format("Yakker-20060102-150405.opus")))
	return p.cutWork(func() error {
		err := c.freeze(ctx, player, remote, generation, &l, name, h, base, limit)
		if err != nil {
			return err
		}
		return c.analyze(ctx)
	}, func(err error) {
		if ctx.Err() != nil {
			return
		}
		if err != nil || !p.active() || p.generation != generation || p.p != player || p.r != owner || p.head().ID != h.ID || p.settings != nil || p.rule != nil {
			cancel()
			p.cutCancel = nil
			p.check(err)
			return
		}
		p.cut = c
		p.clipStart = nil
		p.status = ""
		if !p.expanded && p.w != nil {
			p.expandForEditor()
		}
	})
}

// Both editors capture an immutable source before decoding or exporting.
func (c *cutEditor) freeze(ctx context.Context, player *player, remote remotePlayer, generation uint64, l *listener, name string, h engine.Playhead, base, limit int64) error {
	var err error
	if h.ID == "" {
		if remote != nil {
			c.audio, err = remote.Freeze(base, limit, generation)
		} else {
			c.audio, err = player.Freeze(base, limit)
		}
		c.source.StationName = name
	} else {
		path, e := l.path(h.ID, l.clip)
		if e != nil {
			return e
		}
		file, e := engine.OpenSaved(path, h.Length)
		if e != nil {
			return e
		}
		defer file.Close()
		c.audio, err = file.Freeze(ctx, base, limit)
		if l.clip {
			reply, e := l.backend.Request(recording.Request{Action: "clipPath", ID: h.ID})
			if e != nil {
				return e
			}
			original := reply.Clip
			c.source = recording.Clip{StationName: original.StationName, SourceRecordingID: original.SourceRecordingID, SourceTitle: original.SourceTitle, SourceStart: original.SourceStart}
		} else {
			c.source.SourceRecordingID = h.ID
			for _, item := range l.items {
				if item.ID == h.ID {
					c.source.StationName = item.StationName
					c.source.SourceTitle = item.Label
				}
			}
		}
	}
	return err
}

const binFrames = sampleRate / 200

func (c *cutEditor) analyze(ctx context.Context) error {
	c.detail = make([]uint16, (c.length()+binFrames-1)/binFrames)
	var pos int
	err := c.audio.Walk(ctx, 0, c.length(), func(samples []int16) {
		for len(samples) > 0 {
			i := pos / binFrames
			n := min(len(samples)/2, binFrames-pos%binFrames)
			c.detail[i] = max(c.detail[i], engine.Peak(samples[:2*n]))
			pos += n
			samples = samples[2*n:]
		}
	})
	c.bars = c.bins(0, c.length(), 600)
	return err
}
func (c *cutEditor) bins(start, span int64, n int) []uint16 {
	bins := make([]uint16, max(1, n))
	for i := range bins {
		a := (start + int64(i)*span/int64(len(bins))) / binFrames
		b := (start + int64(i+1)*span/int64(len(bins)) + binFrames - 1) / binFrames
		for _, x := range c.detail[a:b] {
			bins[i] = max(bins[i], x)
		}
	}
	return bins
}
func (c *cutEditor) length() int64 { return c.audio.Frames() }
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

// The process that owns the audio device also owns preview playback.
func (p *panel) setPreview(samples []int16, loop bool) error {
	if p.remote != nil {
		return p.remote.Preview(samples, loop)
	}
	if loop || len(samples) == 0 {
		p.l.preview.set(samples)
	} else {
		p.l.preview.playOnce(samples)
	}
	return nil
}

func (p *panel) closeCut() {
	if p.cutCancel != nil {
		p.cutCancel()
		p.cutCancel = nil
	}
	if p.cut != nil {
		p.check(p.setPreview(nil, false))
		p.cut = nil
	}
}
func (p *panel) previewCut(which string) {
	c := p.cut
	c.previewID++
	if which == "Loop" && c.loop {
		if err := p.setPreview(nil, false); err != nil {
			p.check(err)
			return
		}
		c.loop, c.previewActive = false, false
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
	id := c.previewID
	var samples []int16
	p.cutWork(func() error {
		var err error
		samples, err = c.audio.Samples(c.ctx, a, b)
		return err
	}, func(err error) {
		if p.cut != c || c.previewID != id {
			return
		}
		if err != nil {
			c.loop = false
			p.check(err)
			return
		}
		if err := p.setPreview(samples, c.loop); err != nil {
			c.loop = false
			p.check(err)
			return
		}
		c.previewActive = true
	})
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
	if c.saving {
		return nil
	}
	c.saving = true
	first, last := c.in, c.out
	folder := p.snapshot.Settings.Folder
	l := listener{backend: p.l.backend}
	return p.cutWork(func() error {
		return c.export(&l, folder, path, source, first, last)
	}, func(err error) {
		if p.cut != c {
			return
		}
		c.saving = false
		if err != nil {
			p.check(err)
			return
		}
		p.closeCut()
		p.switchTab("Clips")
		if p.events == nil {
			p.check(p.refresh())
		} else {
			p.lastRead = time.Time{}
		}
	})
}
func (c *cutEditor) export(l *listener, folder, path string, source recording.Clip, first, last int64) error {
	// A first clip can precede the first recording. Only create the
	// configured audio folder, never arbitrary mistyped parent paths.
	if filepath.Dir(path) == folder {
		if err := os.MkdirAll(folder, 0700); err != nil {
			return err
		}
	}
	return l.publishClip(path, last-first, source, func(abs string) error { return c.audio.Export(c.ctx, abs, first, last) })
}

// Pressing the overview away from a handle still positions the I/O cursor.
// Once grabbed, a handle keeps its offset even when dragged past the other
// end. moveCut clamps the range and cancels any stale preview.
func (p *panel) trimOverview(g C) {
	c := p.cut
	w := int64(g.Constraints.Max.X)
	for {
		e, ok := c.overview.Update(g.Metric, g.Source, gesture.Horizontal)
		if !ok {
			break
		}
		pos := int64(float64(e.Position.X) * float64(c.length()) / float64(w))
		switch e.Kind {
		case pointer.Press:
			left, right := pos-c.in, c.out-pos
			d1, d2 := max(left, -left), max(right, -right)
			radius := int64(px(g, 11)) * c.length()
			c.trimHandle = min(d1, d2)*w <= radius
			if c.trimHandle {
				c.end = d2 < d1
				if max(d1, d2)*w <= radius {
					// Overlapping targets share the same upper/lower split as the grips.
					c.end = e.Position.Y >= float32(g.Constraints.Max.Y)/2
				}
				c.trimOffset = c.marker() - pos
			} else {
				c.cursor = min(c.length(), max(0, pos))
			}
		case pointer.Drag:
			if c.trimHandle {
				p.moveCut(pos + c.trimOffset)
			} else {
				c.cursor = min(c.length(), max(0, pos))
			}
		case pointer.Release, pointer.Cancel:
			c.trimHandle = false
		}
	}
	c.overview.Add(g.Ops)
}

func (p *panel) cutPlot(g C, zoom bool) {
	c := p.cut
	span, start := c.length(), int64(0)
	w, h := width(g), height(g)
	bins := c.bars
	if zoom {
		span = min(span, 6*sampleRate)
		start = c.zoomStart
		if !c.zoom.Dragging() {
			start = max(0, min(c.marker()-span/2, c.length()-span))
		}
		if c.zoom.Update(g) {
			p.moveCut(start + int64(float64(c.zoom.Value)*float64(span)))
		}
		if start != c.zoomStart || len(c.zoomBars) != w/3 {
			c.zoomStart = start
			c.zoomBars = c.bins(start, span, w/3)
		}
		bins = c.zoomBars
		pointer.CursorColResize.Add(g.Ops)
		c.zoom.Layout(g, layout.Horizontal, 0)
	} else {
		p.trimOverview(g)
	}
	xFor := func(pos int64) int { return min(w-2, max(0, int((pos-start)*int64(w)/span))) }
	a, b := xFor(c.in), xFor(c.out)
	box(g, 0, 0, w, h, 8, blend(p.bg, p.fg, 3))
	box(g, a, 0, b-a, h, 0, blend(p.bg, p.accent, 10))
	muted := blend(p.bg, p.fg, 34)
	for x := 0; x < w; x += 3 {
		frame := start + int64(x)*span/int64(w)
		col := muted
		if frame >= c.in && frame < c.out {
			col = p.accent
		}
		size := 2 + int(bins[x*len(bins)/w])*(h-12)/32768
		box(g, x, (h-size)/2, 2, size, 1, col)
	}
	if zoom {
		box(g, xFor(c.marker()), 0, 2, h, 1, p.fg)
		return
	}
	box(g, xFor(c.cursor), 0, 2, h, 1, p.fg)
	for i, x := range []int{a, b} {
		col := blend(p.bg, p.accent, 70)
		if (i == 1) == c.end {
			col = p.accent
		}
		// Offset the grips vertically so very short cuts show both ends.
		y := 0
		if i == 1 {
			y = h - 22
		}
		box(g, x, 0, 2, h, 1, col)
		grip := min(w-12, max(0, x-5))
		box(g, grip, y, 12, 22, 4, col)
		box(g, grip+5, y+5, 2, 12, 1, on(col))
		at(g, x-10, 0, 22, h, func(g C) { pointer.CursorColResize.Add(g.Ops) })
	}
}

func (p *panel) moveCut(pos int64) {
	// A continuous marker drag needs at most one stop request to the owner.
	if p.cut.previewActive {
		if err := p.setPreview(nil, false); err != nil {
			p.check(err)
		} else {
			p.cut.previewActive = false
		}
	}
	p.cut.previewID++
	p.cut.loop = false
	p.cut.move(pos)
}
func (p *panel) cutView(g C) {
	c := p.cut
	w := width(g)
	if !g.Focused(&c.path) && !g.Focused(&p.search) {
		for {
			ev, ok := g.Event(key.Filter{Name: key.NameEscape}, key.Filter{Name: "I"}, key.Filter{Name: "O"}, key.Filter{Name: key.NameLeftArrow}, key.Filter{Name: key.NameRightArrow})
			if !ok {
				break
			}
			k, ok := ev.(key.Event)
			if !ok || k.State != key.Press {
				continue
			}
			switch k.Name {
			case key.NameEscape:
				if !c.saving {
					p.closeCut()
					return
				}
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
	p.label(g, 24, 52, w-226, 27, 15, p.fg, true, c.source.StationName)
	p.label(g, w-187, 52, 168, 27, 14, p.accent, true, fmt.Sprintf("%.2f seconds selected", seconds(c.out-c.in)))
	at(g, 25, 90, w-50, 68, func(g C) { p.cutPlot(g, false) })
	p.label(g, 25, 164, w-50, 24, 13, p.sub, false, fmt.Sprintf("Cursor  %.2fs    ·    Drag a handle or click and set start (I) or end (O)", seconds(c.base+c.cursor)))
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
		id := "preview" + name
		p.hit(g, id, label, 24+i*150, 374, 142, 38, 9, func() { p.previewCut(name) }, func(g C) {
			glyph := icons.AVPlayArrow
			color := p.fg
			if name == "Loop" {
				glyph = icons.AVLoop
			}
			if name == "Loop" && c.loop {
				glyph = icons.AVStop
				color = p.accent
				box(g, 0, 0, 142, 38, 9, blend(p.bg, p.accent, 14))
			} else if !p.buttons[id].Hovered() {
				box(g, 0, 0, 142, 38, 9, p.surface)
			}
			p.icon(g, 10, 9, 20, color, glyph)
			p.label(g, 36, 0, 104, 38, 14, color, false, label)
		})
	}
	p.label(g, 24, 423, w-48, 22, 13, p.sub, false, "Save as  ·  Opus audio")
	p.field(g, &c.path, 24, 450, w-156, "Absolute path ending in .opus")
	if nativeFiles {
		p.chip(g, "pickcut", "Save as…", w-120, 452, 96, false, func() { p.browse("save", "Export Opus clip", &c.path) })
	}
	if c.saving {
		p.label(g, 24, 508, 115, 34, 13, p.sub, false, "Saving…")
	} else {
		p.hit(g, "saveClip", "Save clip", 24, 508, 115, 38, 9, func() { p.check(p.saveCut()) }, func(g C) {
			fill := p.accent
			if p.buttons["saveClip"].Hovered() {
				fill = blend(fill, p.fg, 15)
			}
			box(g, 0, 0, 115, 38, 9, fill)
			p.label(g, 26, 0, 86, 38, 14, on(fill), true, "Save clip")
		})
	}
	p.label(g, 151, 508, w-175, 34, 13, p.red, false, p.status)
}

func (p *panel) editClip(c recording.Clip) {
	if p.locate != "" {
		p.status = "Save or cancel the current clip edit first."
		return
	}
	p.confirm, p.status = "", ""
	p.locate = c.ID
	p.clipRevision, p.clipVersion = p.snapshot.Revision, p.snapshot.ClipVersion
	p.clipTitle = input(c.Title)
	p.clipPath = input("")
}

func (p *panel) saveClipEdit() error {
	if p.clipVersion == "" {
		return errors.New("Update the recorder before editing clips.")
	}
	_, err := p.l.backend.Request(recording.Request{
		Action: "editClip", Revision: p.clipRevision, ID: p.locate, Token: p.clipVersion,
		Clip: &recording.Clip{Title: p.clipTitle.Text()}, Path: strings.TrimSpace(p.clipPath.Text()),
	})
	if err != nil {
		return err
	}
	p.locate = ""
	// A renamed clip may no longer match the current filter.
	if p.filter.Text() != "" {
		p.filter.SetText("")
		p.list.Position = layout.Position{}
	}
	return p.refresh()
}

func (p *panel) clipEditView(g C, y int, c recording.Clip) {
	w := width(g)
	p.label(g, 24, y, w-48, 22, 13, p.sub, false, "Library title   ·   The exported filename stays the same")
	p.field(g, &p.clipTitle, 24, y+26, w-224, "Clip title")
	p.chip(g, "saveClipEdit", "Save", w-190, y+28, 78, true, func() { p.check(p.saveClipEdit()) })
	p.chip(g, "cancelClipEdit", "Cancel", w-104, y+28, 80, false, func() { p.locate, p.status = "", "" })
	if c.CanLocate {
		span := w - 48
		if nativeFiles {
			span -= 130
			p.chip(g, "pickclip", "Find moved file", w-146, y+78, 122, false, func() {
				p.browse("open", "Find the original Opus export", &p.clipPath)
			})
		}
		p.field(g, &p.clipPath, 24, y+76, span, "Optional new location of the same .opus file")
	}
	if c.SourceRecordingID != "" {
		p.chip(g, "clipOriginal", "Play original", 24, y+126, 116, false, func() {
			p.check(p.jumpSaved(c.SourceRecordingID, c.SourceStart))
		})
		p.label(g, 152, y+126, w-176, 34, 13, p.sub, false, c.SourceTitle+"   ·   "+clock(frames(c.SourceStart)))
	}
}

func (p *panel) clipRow(c recording.Clip) entry {
	if p.confirm == c.ID {
		return entry{id: c.ID, title: c.Title, detail: "Remove from Library? Audio stays on disk.", actions: []option{
			{"Remove", func() {
				p.confirm = ""
				if p.head().ID == c.ID {
					p.status = "Stop clip playback before removing it."
					return
				}
				p.check(p.libraryAction("remove-clip", c.ID))
			}},
			{"Cancel", func() { p.confirm = "" }},
		}}
	}
	detail := fmt.Sprintf("%s   ·   %.2fs   ·   %.10s", c.StationName, c.DurationSeconds, c.CreatedAt)
	var actions []option
	if c.Playable {
		actions = append(actions, option{"Play", func() { p.check(p.restartSaved(c.ID, true)) }})
	} else {
		detail = "File missing or changed   ·   " + detail
	}
	actions = append(actions, option{"Edit", func() { p.editClip(c) }})
	if c.Playable && nativeFiles {
		actions = append(actions, option{"Show", func() {
			// Snapshot paths are intentionally redacted. Resolve and verify
			// the export with its owner before opening the file manager.
			path, err := p.l.path(c.ID, true)
			if err != nil {
				p.check(err)
				return
			}
			p.reveal(path)
		}})
	}
	actions = append(actions, option{"Remove", func() { p.confirm = c.ID }})
	return entry{id: c.ID, title: c.Title, detail: detail, actions: actions}
}

func (p *panel) clips(g C, y int) {
	// Pin the edit fields above the rows so they stay reachable even
	// when editing the last result in a long, scrolled list.
	clips := p.snapshot.Clips
	var q string
	edited := -1
	if p.locate != "" {
		edited = slices.IndexFunc(clips, func(c recording.Clip) bool { return c.ID == p.locate })
	}
	if edited >= 0 {
		c := clips[edited]
		p.clipEditView(g, y, c)
		y += 124
		if c.SourceRecordingID != "" {
			y += 46
		}
		q = strings.ToLower(strings.TrimSpace(p.filter.Text()))
	} else {
		p.locate = ""
		q = p.filterRows(g, y, "Search clips by title, station or source")
		y += 48
	}
	if height(g)-y < 56 {
		return
	}
	const empty = "No matching clips. Choose Clip while listening."
	if q == "" && edited < 0 {
		p.lazyRows(g, y, len(clips), empty, func(i int) entry { return p.clipRow(clips[i]) })
		return
	}
	p.clipMatches = p.clipMatches[:0]
	for i := range clips {
		c := &clips[i]
		if i != edited && (q == "" || strings.Contains(strings.ToLower(c.Title+" "+c.StationName+" "+c.SourceTitle), q)) {
			p.clipMatches = append(p.clipMatches, i)
		}
	}
	if len(p.clipMatches) > 0 || edited < 0 {
		p.lazyRows(g, y, len(p.clipMatches), empty, func(i int) entry { return p.clipRow(clips[p.clipMatches[i]]) })
	}
}
