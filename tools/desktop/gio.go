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
	releases                    releaseChecks
	glow                        paint.ImageOp
	glowColor                   ink
	skyline                     cityCache
	librarySearch, compactTools bool
	liveHeld                    [2]bool
	quickMenu                   *quickMenu
	clipStart                   *livePoint
	renameMark                  int64
	markDraft                   widget.Editor
	liveRows                    []liveMark
	bookmarkEnds                bookmarkIndex
	clipMatches                 []int
	stationMatches              []int
	otherStations               []int
	widgetClients               int
	widgetRevision              uint64
	fonts                       windowFonts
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
	icons                     map[iconKey]*widget.Icon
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
		p := &panel{events: make(chan func(), 32), session: s, buttons: make(map[string]*widget.Clickable), ids: identities(), icons: make(map[iconKey]*widget.Icon), expanded: true}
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
		p.w.Option(app.MinSize(450, 260), app.Size(510, 268))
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
	p.compactTools = false
	p.expanded = !p.expanded
	if !*bench && p.Listening != nil {
		p.Compact = !p.expanded
		p.check(p.savePreferences())
	}
	p.resize()
}
func (p *panel) frame(g C) {
	p.updateTick(g.Now)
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
	if p.expanded {
		p.masthead(g)
	}
	p.checkSleep()
	v := p.read()
	p.sidebarTip = ""
	if p.expanded && p.cut == nil && (p.settings != nil || p.rule != nil || p.recordDetail != "") {
		p.auxiliaryTransport(g, v)
	}
	if p.expanded {
		side := min(334, max(276, w*30/100))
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
		p.playerView(g, v, false)
	}
}
func (p *panel) playerView(g C, v view, big bool) {
	w := width(g)
	margin, size, top, title, plot, plotHeight, ctrl := 18, 72, 16, 19, 97, 82, 194
	if big {
		margin, size, top, title, plot, plotHeight, ctrl = 24, 114, 15, 29, 139, 110, 267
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
	cityWidth := min(332, w*45/100)
	if big {
		p.cityscape(g, id, w-cityWidth, 13, cityWidth, 116)
	} else {
		cityWidth = min(220, w*40/100)
		p.cityscape(g, id, w-cityWidth, 29, cityWidth, 65)
		p.modeButton(g, w-121, 3, false)
		if p.releases.alert() {
			box(g, w-18, 5, 7, 7, 4, p.accent)
		}
		p.symbol(g, "compactTools", "More player controls", w-155, 4, 32, 22, p.sub, icons.NavigationMoreHoriz, func() { p.compactTools = !p.compactTools })
		if h.ID == "" {
			p.hit(g, "chooseStation", "Change station", margin-5, top-4, w-2*margin-144, size+8, 10, p.openBrowser, func(g C) {
				p.icon(g, width(g)-23, 17, 22, p.accent, icons.NavigationArrowDropDown)
			})
		}
	}
	p.halo(g, margin, top, size)
	box(g, margin-1, top-1, size+2, size+2, (size+2)/7, blend(p.bg, p.accent, 18))
	p.art(g, id, margin, top, size)
	if !big && p.snapshot.ActiveCount > 0 {
		box(g, margin+size-10, top-3, 14, 14, 7, p.bg)
		box(g, margin+size-7, top, 8, 8, 4, p.red)
	}
	x := margin + size + 14
	if big {
		x += 6
	}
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
		p.label(g, x, top+6, w-x-margin, 21, 12, p.accent, true, label)
	}
	middle := top + size/2
	textWidth := w - x - margin - 148
	if big {
		middle += 8
		textWidth = w - x - margin - 42
	} else if h.ID != "" {
		textWidth += 16
	} else {
		// Keep long live titles clear of the station picker chevron.
		textWidth -= 22
	}
	if !big && w < 490 {
		title = 16
	}
	used, titleCut := p.measuredLabel(g, x, middle-29, textWidth, 36, title, p.fg, true, v.title)
	if big && h.ID == "" && !p.playbackOnly() {
		p.favoriteButton(g, id, v.title, x+used+6, middle-29)
	}
	subSize := 14
	if big {
		subSize = 16
	}
	subCut := p.label(g, x, middle+9, textWidth, 24, subSize, p.sub, false, subtitle)
	showTip := false
	if titleCut || subCut {
		at(g, x, middle-29, textWidth, 56, func(g C) {
			showTip = p.titleFocus(g, v.title, subtitle)
		})
	}
	if !big && p.compactTools {
		p.toolsRow(g, v, id, plot)
	} else {
		at(g, margin, plot, w-2*margin, plotHeight, func(g C) { p.plot(g, v, h) })
	}
	p.transport(g, v, ctrl, big)
	if showTip {
		p.textTip(g, margin, plot, w-2*margin, v.title+"\n"+subtitle)
	}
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
	if p.quickMenu != nil && (p.settings != nil || p.rule != nil || p.cut != nil || !p.active() || p.head().ID != "" || p.quickMenu.generation != p.generation || p.liveOnly) {
		p.quickMenu = nil
	}
	if p.quickMenu != nil || g.Focused(&p.markDraft) {
		p.liveHeld = [2]bool{}
		return
	}
	if p.settings != nil || p.rule != nil || p.cut != nil || g.Focused(&p.search) || g.Focused(&p.filter) || g.Focused(&p.markName) || g.Focused(&p.clipPath) || g.Focused(&p.clipTitle) {
		p.liveHeld = [2]bool{}
		return
	}
	p.liveShortcuts(g)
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
