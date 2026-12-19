//go:build gio

package main

import (
	"context"
	"flag"
	"fmt"
	"image"
	"os"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/gesture"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

var expanded = flag.Bool("expanded", false, "open station browser and recording workspace")

var compact = flag.Bool("compact", false, "open the compact player")

var benchmarkQuit = func(w *app.Window) { w.Perform(system.ActionClose) }

func (p *panel) post(fn func()) {
	select {
	case p.events <- fn:
	case <-p.ctx.Done():
	}
}

var startWidget = func(*panel) func() { return func() {} }

type panel struct {
	widgetClients  int
	widgetRevision uint64
	fonts          windowFonts
	hostWindow
	surfaceSize     image.Point
	reclaimAfter    time.Time
	peakCache       peakCache
	cutCancel       context.CancelFunc
	libraryRows     recordingIndex
	recordingStatus int
	lastFrame       time.Time
	endNotices      func()
	changing        bool
	handoff         sync.WaitGroup
	ui              sync.Mutex
	events          chan func()
	choosing        bool
	*session
	preferences
	settings  *settingsForm
	category  string
	starsOnly bool
	skin
	exercise
	w                         *app.Window
	th                        *material.Theme
	buttons                   map[string]*widget.Clickable
	ids                       map[string]*identity
	icons                     map[*byte]*widget.Icon
	search                    widget.Editor
	rule                      *scheduleForm
	cut                       *cutEditor
	locate                    string
	clipPath, clipTitle       widget.Editor
	clipRevision              int64
	clipVersion               string
	recordDetail              string
	volumeSlider, timeline    widget.Float
	list, stations            widget.List
	expanded                  bool
	tab, confirm, parts       string
	markName, filter          widget.Editor
	sleepUntil                time.Time
	sub, surface, hover, line ink
	action                    func()
	query                     string
	stationCursor             int
	focusSearch               bool
	wave                      savedWave
	pendingSeek               bool
	titleHover                gesture.Hover
	sidebarTip                string
}

var desktopMain = app.Main

var prepareGraphics = func() func() { return nil }

func runUI(s *session) {
	restoreGraphics := prepareGraphics()
	s.waveform = true
	s.desktopPolling = true
	s.l.asyncProgress = true
	go func() {
		p := &panel{events: make(chan func(), 32), session: s, buttons: make(map[string]*widget.Clickable), ids: identities(), icons: make(map[*byte]*widget.Icon), expanded: true}
		p.check(p.loadPreferences())
		p.expanded = initialView(p.Compact, p.remote != nil, *expanded, *compact, *bench)
		p.watchOwner()
		p.list.Axis = layout.Vertical
		p.stations.Axis = layout.Vertical
		for _, e := range []*widget.Editor{&p.markName, &p.filter, &p.search} {
			e.SingleLine = true
		}
		p.skin.source = platformTheme()
		done, stopped := make(chan struct{}), make(chan struct{})
		media := startMedia(p)
		stopWidget := startWidget(p)
		go func() { defer close(stopped); p.desktopLoop(done, media) }()
		var err error
		if !p.superviseGUI() && p.awaitWindow() {
			err = p.runWindow(restoreGraphics)
		}
		stopWidget()
		p.handoff.Wait()
		close(done)
		<-stopped
		if err := p.flushListening(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if p.endNotices != nil {
			p.endNotices()
		}
		p.wave.stop()
		s.close()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	desktopMain()
}

// Delay graphics initialization until a tray session actually needs a window.
func (p *panel) runWindow(restoreGraphics func()) error {
	p.ui.Lock()
	p.w = new(app.Window)
	p.th = material.NewTheme()
	p.fonts.init(p.th)
	p.w.Option(app.Title("Yakker"))
	p.resize()
	p.ui.Unlock()
	var ops op.Ops
	for {
		event := p.w.Event()
		p.hostEvent(event)
		switch e := event.(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			p.ui.Lock()
			g := app.NewContext(&ops, e)
			p.lastFrame = time.Now()
			if p.surfaceSize != e.Size {
				p.surfaceSize = e.Size
				p.reclaimAfter = p.lastFrame.Add(time.Second)
			}
			p.syncTransport()
			p.tick(p.session, p.expand, func() { benchmarkQuit(p.w) })
			p.skin.update(g.Now)
			p.frame(g)
			interval := time.Second
			// Live counters use whole seconds. Input events still get an
			// immediate frame. Keep fine timing for saved playback and cuts.
			if (p.expanded && p.cut != nil) || p.head().ID != "" {
				interval = 250 * time.Millisecond
			}
			if !p.inTray() {
				g.Execute(op.InvalidateCmd{At: g.Now.Add(interval)})
			}
			p.ui.Unlock()
			e.Frame(g.Ops)
			p.exercise.frameSubmitted()
			if restoreGraphics != nil {
				restoreGraphics()
				restoreGraphics = nil
			}
			p.ui.Lock()
			if p.action != nil {
				action := p.action
				p.action = nil
				action()
				p.w.Invalidate()
			}
			p.ui.Unlock()
		}
	}
}
func (p *panel) resize() {
	if p.expanded {
		p.w.Option(app.MinSize(846, 648), app.Size(988, 726))
	} else {
		p.w.Option(app.MinSize(450, 322), app.Size(464, 330))
	}
}

// A GUI child inherits the engine's view on reopen. CLI overrides and
// benchmarks never change the saved view until the user toggles it.
func initialView(savedCompact, child, full, mini, benchmark bool) bool {
	if child {
		return full
	}
	return !benchmark && (full || (!mini && !savedCompact))
}

func (p *panel) expand() {
	if p.expanded && p.cut != nil && p.cut.previewActive {
		p.check(p.setPreview(nil, false))
		p.cut.previewID++
		p.cut.loop, p.cut.previewActive = false, false
	}
	p.expanded = !p.expanded
	if !*bench && p.Listening != nil {
		p.Compact = !p.expanded
		p.check(p.savePreferences())
	}
	p.resize()
}
func (p *panel) frame(g C) {
	for {
		ev, ok := g.Event(key.Filter{Name: "F", Required: key.ModCtrl}, key.Filter{Name: "C", Required: key.ModCtrl | key.ModShift}, key.Filter{Name: "P", Required: key.ModCtrl}, key.Filter{Name: "E", Required: key.ModCtrl}, key.Filter{Name: "M", Required: key.ModCtrl})
		if !ok {
			break
		}
		if k, ok := ev.(key.Event); ok && k.State == key.Press {
			switch k.Name {
			case "F":
				p.action = p.openBrowser
			case "C":
				if p.rule == nil && p.cut == nil && p.settings == nil {
					p.action = p.beginCut
				}
			case "P":
				if p.cut != nil {
					p.previewCut("Loop")
				} else {
					p.check(p.toggle())
				}
			case "E":
				p.action = p.expand
			case "M":
				p.mute()
			}
		}
	}
	p.shortcuts(g)
	p.sub = blend(p.bg, p.fg, 69)
	p.surface = blend(p.bg, p.fg, 6)
	p.hover = blend(p.bg, p.fg, 11)
	p.line = blend(p.bg, p.fg, 14)
	p.th.Bg = p.bg
	p.th.Fg = p.fg
	p.th.ContrastBg = p.accent
	p.th.ContrastFg = on(p.accent)
	paint.Fill(g.Ops, p.bg)
	w, h := width(g), height(g)
	for i, n := range []int{8, 17, 26, 13, 20, 9} {
		box(g, 21+i*5, 27-n/2, 3, n, 2, p.accent)
	}
	p.label(g, 61, 6, 93, 42, 19, p.fg, true, "Yakker")
	if !p.sleepUntil.IsZero() {
		p.chip(g, "timer", fmt.Sprintf("%dm ×", int(time.Until(p.sleepUntil).Minutes())+1), 132, 10, 68, true, func() { p.setTimer(0) })
	}
	if n := p.snapshot.ActiveCount; n > 0 {
		x := 130
		if !p.sleepUntil.IsZero() {
			x = 201
		}
		p.icon(g, x, 19, 16, p.red, icons.AVFiberManualRecord)
		p.label(g, x+17, 10, 36, 34, 12, p.red, true, fmt.Sprint(n))
	}
	if p.active() {
		p.symbol(g, "stop", "Stop playback", w-207, 9, 36, 20, p.sub, icons.AVStop, p.stopAudio)
	}
	p.hit(g, "theme", "Cycle theme", w-168, 10, 40, 34, 9, func() {
		p.cycle()
		if p.remote != nil {
			p.check(p.savePreferences())
		}
	}, func(g C) {
		p.icon(g, 9, 8, 18, p.sub, icons.ImagePalette)

	})
	title := "Full player"
	if p.expanded {
		title = "Compact player"
	}
	p.chip(g, "mode", title, w-130, 10, 118, true, p.expand)
	box(g, 0, 54, w, 1, 0, p.line)
	p.checkSleep()
	v := p.read()
	p.sidebarTip = ""
	if p.expanded && p.cut == nil && (p.settings != nil || p.rule != nil || p.recordDetail != "") {
		p.auxiliaryTransport(g, v)
	}
	if p.expanded {
		side := min(334, w/3)
		box(g, side, 55, 1, h-55, 0, p.line)
		at(g, 0, 55, side, h-55, p.browser)
		at(g, side+1, 55, w-side-1, h-55, func(g C) {
			if p.cut != nil {
				p.cutView(g)
				return
			}
			if p.settings != nil {
				p.settingsView(g)
				return
			}
			if p.rule != nil {
				p.scheduleEditor(g)
				return
			}
			if p.recordDetail != "" {
				p.recordingDetails(g)
				return
			}
			p.playerView(g, v, true)
			p.library(g, 355)
		})
		if p.sidebarTip != "" {
			p.textTip(g, side+10, 65, w-side-20, p.sidebarTip)
		}
	} else {
		at(g, 0, 55, w, h-55, func(g C) { p.playerView(g, v, false) })
	}
}
func (p *panel) playerView(g C, v view, big bool) {
	w := width(g)
	margin, size, top, title, plot, ctrl, bottom := 20, 66, 15, 21, 93, 165, 229
	if big {
		margin, size, top, title, plot, ctrl, bottom = 30, 106, 25, 26, 145, 238, 300
	}
	id := p.r.current.ID
	h := p.head()
	if h.ID != "" {
		for _, item := range p.l.items {
			if item.ID == h.ID {
				id = item.StationID
			}
		}
	}
	if !big && h.ID == "" {
		p.hit(g, "chooseStation", "Change station", margin-5, top-4, w-2*margin-28, size+8, 10, p.openBrowser, func(g C) {
			p.icon(g, width(g)-24, size/2-6, 20, p.accent, icons.NavigationArrowDropDown)
		})
	}
	p.art(g, id, margin, top, size)
	x := margin + size + 16
	subtitle := "Custom station"
	if detail := p.stationSubtitle(id); detail != "" {
		subtitle = detail
	}
	if title := p.program.Load(); title != nil && *title != "" && p.active() {
		subtitle = *title
	}
	if h.ID != "" {
		subtitle = "Saved recording"
		if p.l.clip {
			subtitle = "Saved clip"
		}
	}
	if big {
		label := "N O W   P L A Y I N G"
		if !p.active() {
			label = "S E L E C T E D   S T A T I O N"
		} else if v.reconnecting {
			label = "R E C O N N E C T I N G"
		} else if v.play == "Play" {
			label = "P A U S E D"
		} else if h.ID == "" && v.played == 0 {
			label = "C O N N E C T I N G"
		}
		if h.Completed {
			label = "F I N I S H E D"
		}
		p.label(g, x, top+4, w-x-margin, 21, 11, p.accent, true, label)
	}
	middle := top + size/2
	if big {
		middle += 8
	}
	textWidth := w - x - margin
	if h.ID == "" && !p.playbackOnly() {
		star, c := icons.ActionFavoriteBorder, p.sub
		if p.Favorites[id] {
			star, c = icons.ActionFavorite, p.accent
		}
		p.symbol(g, "playerFavorite", "Favorite "+v.title, w-margin-32, middle-18, 36, 20, c, star, func() { p.toggleFavorite(id) })
		textWidth -= 38
	}
	if !big && h.ID == "" {
		textWidth -= 24
	}
	titleCut := p.label(g, x, middle-29, textWidth, 34, title, p.fg, true, v.title)
	subCut := p.label(g, x, middle+5, textWidth, 22, 14, p.sub, false, subtitle)
	showTip := false
	if titleCut || subCut {
		at(g, x, middle-29, textWidth, 56, func(g C) {
			showTip = p.titleFocus(g, v.title, subtitle)
		})
	}
	plotHeight := 42
	if big {
		plotHeight = 60
	}
	at(g, margin, plot, w-2*margin, plotHeight, func(g C) { p.plot(g, v, h) })
	text := v.detail
	if h.ID == "" && p.active() && p.status == "" && !v.reconnecting {
		end, pos, _ := p.stats()
		if end > 0 && !p.liveOnly {
			text = clock(p.available(end)) + " buffered"
			if end-pos > sampleRate {
				text += "    /    −" + clock(end-pos)
			}
		}
	}
	if h.ID == "" && p.historyExpired() && !v.reconnecting && p.status == "" {
		text = "Earlier audio expired · At oldest available audio"
	}
	p.label(g, margin, plot+plotHeight+1, w-2*margin-84, 23, 12, p.sub, false, text)
	if v.reconnecting {
		p.chip(g, "retryStream", "Retry now", w-margin-82, plot+plotHeight, 82, true, func() { p.check(p.retryStream()) })
	} else {
		p.hit(g, "live", "Go live", w-margin-70, plot+plotHeight, 70, 25, 8, func() { p.check(p.live()) }, func(g C) {
			active := false
			if p.active() && h.ID == "" && v.play == "Pause" {
				end, pos, _ := p.stats()
				active = !v.reconnecting && end > 0 && (p.liveOnly || end-pos <= sampleRate)
			}
			c := p.sub
			caption := "Go live"
			if active {
				c = p.accent
				caption = "LIVE"
				box(g, 20, 10, 6, 6, 3, c)
			}
			start := 19
			if active {
				start = 32
			}
			p.label(g, start, 0, 51, 25, 12, c, true, caption)
		})
	}
	if h.ID != "" {

		p.chip(g, "speed", fmt.Sprintf("%g×", h.Speed), margin, ctrl+8, 61, true, func() {
			next := h.Speed + .25
			if next > 2 {
				next = .75
			}
			p.check(p.adjust("speed", fmt.Sprint(next)))
		})

	}
	if !p.playbackOnly() && p.active() && !p.liveOnly {
		p.chip(g, "cut", "Clip", w-margin-56, ctrl+8, 56, false, p.beginCut)
	}
	p.transport(g, v, ctrl)
	p.levels(g, v, margin, bottom)
	if showTip {
		p.textTip(g, margin, plot, w-2*margin, v.title+"\n"+subtitle)
	}
}
func (p *panel) transport(g C, v view, y int) {
	center := width(g) / 2
	spacing := min(62, (width(g)-184)/4)
	inner := spacing
	step := func(d int) { p.selectStation((p.index + d + len(p.r.stations)) % len(p.r.stations)) }
	p.symbol(g, "prev", "Previous station", center-spacing*2-22, y+4, 44, 26, p.sub, icons.AVSkipPrevious, func() { step(-1) })
	p.symbol(g, "back", "Rewind 30 seconds", center-inner-22, y+4, 44, 26, p.fg, icons.AVReplay30, func() { p.skip("back") })
	p.symbol(g, "forward", "Forward 30 seconds", center+inner-22, y+4, 44, 26, p.fg, icons.AVForward30, func() { p.skip("forward") })
	p.symbol(g, "next", "Next station", center+spacing*2-22, y+4, 44, 26, p.sub, icons.AVSkipNext, func() { step(1) })
	p.hit(g, "play", v.play, center-26, y, 52, 52, 26, func() { p.check(p.toggle()) }, func(g C) {
		c := p.accent
		if p.buttons["play"].Hovered() {
			c = blend(c, p.fg, 20)
		}
		box(g, 0, 0, 52, 52, 26, c)
		icon := icons.AVPlayArrow
		if v.play == "Pause" {
			icon = icons.AVPause
		}
		p.icon(g, 10, 10, 32, on(c), icon)
	})
}
func (p *panel) levels(g C, v view, m, y int) {
	w := width(g)
	data := icons.AVVolumeUp
	if p.muted || p.volume == 0 {
		data = icons.AVVolumeOff
	}
	p.symbol(g, "mute", v.mute, m-6, y, 34, 20, p.sub, data, p.mute)
	at(g, m+30, y, 121, 34, func(g C) {
		if p.volumeSlider.Update(g) {
			p.gain(int(p.volumeSlider.Value*100 + .5))
		} else {
			p.volumeSlider.Value = float32(p.volume) / 100
		}
		slider := material.Slider(p.th, &p.volumeSlider)
		slider.Color = p.sub
		slider.Layout(g)
	})
	p.label(g, m+159, y, 48, 34, 12, p.sub, false, fmt.Sprintf("%d%%", p.volume))
	if p.playbackOnly() {
		return
	}
	if v.rec != "Stop rec" {
		v.rec = "Record…"
	}
	p.hit(g, "record", v.rec+" · "+p.r.current.Name, w-m-115, y, 115, 34, 10, p.recordNow, func(g C) {
		c := p.red
		box(g, 0, 0, 115, 34, 10, blend(p.bg, c, 12))
		dot := icons.AVFiberManualRecord
		if v.rec == "Stop rec" {
			dot = icons.AVStop
		}
		p.icon(g, 10, 8, 18, c, dot)
		p.label(g, 33, 0, 82, 34, 13, c, true, v.rec)
	})
}

func (p *panel) skip(direction string) {
	if p.head().ID != "" {
		p.check(p.adjust(direction, "30"))
		return
	}
	if !p.active() || p.liveOnly {
		return
	}
	end, pos, _ := p.stats()
	delta := int64(30 * sampleRate)
	if direction == "back" {
		delta = max(-delta, end-p.available(end)-pos)
	}
	if p.remote != nil {
		p.check(p.control("skip", direction))
		return
	}
	p.p.SeekFrames(delta)
}

func (p *panel) shortcuts(g C) {
	if p.settings != nil || p.rule != nil || p.cut != nil || g.Focused(&p.search) || g.Focused(&p.filter) || g.Focused(&p.markName) || g.Focused(&p.clipPath) || g.Focused(&p.clipTitle) {
		return
	}
	for {
		ev, ok := g.Event(key.Filter{Name: "P"}, key.Filter{Name: "M"}, key.Filter{Name: "C"}, key.Filter{Name: "R"}, key.Filter{Name: "G"}, key.Filter{Name: "["}, key.Filter{Name: "]"}, key.Filter{Name: key.NameLeftArrow}, key.Filter{Name: key.NameRightArrow})
		if !ok {
			break
		}
		k, ok := ev.(key.Event)
		if !ok || k.State != key.Press {
			continue
		}
		switch k.Name {
		case "P":
			p.check(p.toggle())
		case "M":
			p.mute()
		case "G":
			p.check(p.live())
		case "R":
			p.check(p.retryStream())
		case "C":
			p.action = p.beginCut
		case "[":
			p.skip("back")
		case "]":
			p.skip("forward")
		case key.NameLeftArrow:
			if g.Focused(&p.timeline) {
				p.skip("back")
			} else {
				p.gain(max(0, p.volume-5))
			}
		case key.NameRightArrow:
			if g.Focused(&p.timeline) {
				p.skip("forward")
			} else {
				p.gain(min(100, p.volume+5))
			}
		}
	}
}

func (p *panel) setTimer(minutes int) {
	if p.remote != nil {
		p.check(p.control("timer", fmt.Sprint(minutes)))
		return
	}
	p.sleepUntil = time.Time{}
	var deadline int64
	if minutes > 0 {
		p.sleepUntil = time.Now().Add(time.Duration(minutes) * time.Minute)
		deadline = p.sleepUntil.UnixNano()
	}
	p.sleepDeadline.Store(deadline)
}

func (p *panel) checkSleep() {
	if p.remote != nil {
		return
	}
	if !p.sleepUntil.IsZero() && !time.Now().Before(p.sleepUntil) {
		p.stopAudio()
	}
}

func (p *panel) syncTransport() {
	if p.remote == nil {
		return
	}
	if err := p.control("state"); err != nil {
		p.check(err)
		return
	}
	if p.widgetRevision != p.state.WidgetRevision {
		p.check(p.reloadWidgetPreferences())
	}
	p.sleepUntil = time.Time{}
	if deadline := p.sleepDeadline.Load(); deadline != 0 {
		p.sleepUntil = time.Unix(0, deadline)
	}
}
