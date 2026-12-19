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

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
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
	overview, zoom        widget.Float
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

func (p *panel) prepareCut() error {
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
	limit := min(last, base+120*sampleRate)
	c := &cutEditor{base: base, cursor: pos - base}
	c.out = max(sampleRate/2, c.cursor)
	c.in = max(0, c.out-30*sampleRate)
	ctx, cancel := context.WithCancel(p.ctx)
	p.cutCancel = cancel
	c.ctx = ctx
	player, owner, remote, generation := p.p, p.r, p.remote, p.generation
	l := listener{backend: p.l.backend, clip: p.l.clip, items: p.l.items}
	name := p.r.current.Name
	c.path = input(filepath.Join(p.snapshot.Settings.Folder, time.Now().Format("Yakker-20060102-150405.opus")))
	return p.cutWork(func() error {
		err := c.freeze(ctx, player, remote, &l, name, h, base, limit)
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
		p.status = ""
		if !p.expanded && p.w != nil {
			p.expandForEditor()
		}
	})
}

// Both editors capture an immutable source before decoding or exporting.
func (c *cutEditor) freeze(ctx context.Context, player *player, remote remotePlayer, l *listener, name string, h engine.Playhead, base, limit int64) error {
	var err error
	if h.ID == "" {
		if remote != nil {
			c.audio, err = remote.Freeze(base, limit)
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
		bins = c.bins(start, span, width(g)/3)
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
	if nativeFiles {
		p.chip(g, "pickcut", "Save as…", w-120, 452, 96, false, func() { p.browse("save", "Export Opus clip", &c.path) })
	}
	if c.saving {
		p.label(g, 24, 508, 115, 34, 13, p.sub, false, "Saving…")
	} else {
		p.chip(g, "saveClip", "Save clip", 24, 508, 115, true, func() { p.check(p.saveCut()) })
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
	var matches []int
	for i, c := range clips {
		if i != edited && (q == "" || strings.Contains(strings.ToLower(c.Title+" "+c.StationName+" "+c.SourceTitle), q)) {
			matches = append(matches, i)
		}
	}
	if len(matches) > 0 || edited < 0 {
		p.lazyRows(g, y, len(matches), "No matching clips. Choose Clip while listening.", func(i int) entry {
			return p.clipRow(clips[matches[i]])
		})
	}
}
