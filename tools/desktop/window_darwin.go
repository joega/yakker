//go:build gio && !ios && !yakker_portable

package main

import (
	"os"
	"strconv"
	"sync/atomic"

	"gioui.org/app"
	"github.com/joega/yakker/internal/recording"
)

type hostWindow struct {
	mac                                           *macMedia
	menuReady, hidden, quitting                   bool
	qaStarted, appHidden                          bool
	alertsPending                                 bool
	windowPipe                                    *os.File
	wake                                          chan struct{}
	guiPID                                        uint32
	guiClosed, pendingClose, editingCut, watching bool
}

var macReady = make(chan bool, 1)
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
		p.w.Run(func() { bindMacWindow(e.View) })
		p.ui.Lock()
		if !p.watching {
			p.watching = true
			go p.readOwner()
		}
		p.ui.Unlock()
	case app.FrameEvent:
		p.ui.Lock()
		if p.guiPID == 0 {
			p.guiPID = uint32(os.Getpid())
			p.check(p.control("attached"))
		}
		if editing := p.cut != nil; editing != p.editingCut {
			p.editingCut = editing
			p.check(p.control("editor", strconv.FormatBool(editing)))
		}
		p.ui.Unlock()
	case *app.ClosingEvent:
		p.ui.Lock()
		defer p.ui.Unlock()
		if (p.cut != nil && !p.cut.saving) || p.rule != nil {
			var discard bool
			p.w.Run(func() { discard = confirmMacDiscard() })
			if !discard {
				e.Abort()
				p.quitting = false
				p.check(p.control("cancelClose"))
				return
			}
		}
		p.reportClose()
	}
}

func init() {
	desktopMain = func() {
		if *guiChild {
			app.Main()
			return
		}
		runMacOwner()
	}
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
func (*panel) awaitWindow() bool { return true }
func (p *panel) inTray() bool    { return p.hidden }
func (*panel) engineOnly() bool  { return false }
