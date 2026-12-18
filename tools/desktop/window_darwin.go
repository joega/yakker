//go:build gio && !ios && !yakker_portable

package main

import (
	"os"
	"sync/atomic"

	"gioui.org/app"
	"github.com/joega/yakker/internal/recording"
)

type hostWindow struct {
	mac                         *macMedia
	menuReady, hidden, quitting bool
	qaStarted, appHidden        bool
	alertsPending               bool
}

var macOwner atomic.Pointer[macMedia]

func macKeepOpen(s recording.Snapshot) bool {
	if s.ActiveCount > 0 {
		return true
	}
	for _, rule := range s.Schedules {
		if rule.Enabled {
			return true
		}
	}
	return false
}
func (p *panel) hostEvent(event any) {
	switch e := event.(type) {
	case app.AppKitViewEvent:
		if !e.Valid() {
			return
		}
		var ready bool
		p.w.Run(func() { ready = installMacMenu(e.View) })
		p.ui.Lock()
		p.menuReady = ready
		if ready && *bench && os.Getenv("YAKKER_MAC_BACKGROUND_QA") == "1" && !p.qaStarted {
			p.qaStarted = true
			p.exercise.phase = -1
			go p.exerciseBackground()
		}
		p.ui.Unlock()
	case *app.ClosingEvent:
		p.ui.Lock()
		defer p.ui.Unlock()
		if p.menuReady && !p.quitting && (!*bench || p.qaStarted) &&
			(p.CloseToTray || p.active() || macKeepOpen(p.r.manager.Snapshot())) {
			e.Abort()
			p.setHidden(true)
		}
	}
}

func init() {
	if os.Getenv("YAKKER_MAC_BENCH_QUIT") == "1" {
		benchmarkQuit = func(*app.Window) { macExercise(-1) }
	}
}

func (p *panel) recorderOwner() string {
	if !p.menuReady {
		return "Menu bar unavailable. Keep this window open for schedules."
	}
	return "Playback and schedules continue in the menu bar. Quit stops Yakker."
}
func (p *panel) backgroundControls(g C) {
	if !p.menuReady {
		return
	}
	p.chip(g, "macClose", "Always close to menu bar", 24, 510, 246, p.CloseToTray, func() {
		p.CloseToTray = !p.CloseToTray
		if err := p.savePreferences(); err != nil {
			p.CloseToTray = !p.CloseToTray
			p.check(err)
		}
	})
}
func (*panel) awaitWindow() bool  { return true }
func (p *panel) inTray() bool     { return p.hidden }
func (*panel) superviseGUI() bool { return false }
func (*panel) engineOnly() bool   { return false }
