//go:build gio && !yakker_portable

package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"unsafe"

	"gioui.org/app"
	"github.com/joega/yakker/internal/recording"
	"golang.org/x/sys/windows"
)

var (
	backgroundStart  = flag.Bool("background", false, "start in the Windows notification area")
	playerHWND       atomic.Uintptr
	activeHost       atomic.Pointer[windowsMedia]
	playerUser32     = windows.NewLazySystemDLL("user32.dll")
	playerPost       = playerUser32.NewProc("PostMessageW")
	playerShow       = playerUser32.NewProc("ShowWindowAsync")
	playerForeground = playerUser32.NewProc("SetForegroundWindow")
	playerSetProp    = playerUser32.NewProc("SetPropW")
	playerGetProp    = playerUser32.NewProc("GetPropW")
	playerComctl     = windows.NewLazySystemDLL("comctl32.dll")
	playerSubclass   = playerComctl.NewProc("SetWindowSubclass")
	playerDefault    = playerComctl.NewProc("DefSubclassProc")
	playerCallback   = windows.NewCallback(playerProc)
)

const playerRestore = 0x8000 + 0x352

type hostWindow struct {
	winMedia      *windowsMedia // serialized by panel.ui
	quitting      bool
	hideRequested bool
	wake          chan struct{}
}

func windowsPlayerHandle() uintptr { return playerHWND.Load() }

// An existing owner can be hidden. Only ask it to raise its window.
// No paths, commands or credentials are accepted from a second instance.
func ownerProperty(dir string) *uint16 {
	hash := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(dir))))
	return windows.StringToUTF16Ptr(fmt.Sprintf("Yakker.Owner.%x", hash[:16]))
}
func init() { restoreOwner = raiseExistingPlayer }
func raiseExistingPlayer(dir string) bool {
	key := ownerProperty(dir)
	found := false
	cb := windows.NewCallback(func(hwnd, unused uintptr) uintptr {
		if v, _, _ := playerGetProp.Call(hwnd, uintptr(unsafe.Pointer(key))); v != 0 {
			posted, _, _ := playerPost.Call(hwnd, playerRestore, 0, 0)
			found = posted != 0
			return 0
		}
		return 1
	})
	_ = windows.EnumWindows(cb, nil)
	return found
}

func playerProc(hwnd, msg, w, l, id, data uintptr) uintptr {
	if m := activeHost.Load(); m != nil && hwnd == windowsPlayerHandle() {
		switch msg {
		case 0x319: // WM_APPCOMMAND
			if m.keys.appCommand(l) {
				return 1
			}
		case playerRestore:
			m.enqueue("show")
			return 0
		}
	}
	r, _, _ := playerDefault.Call(hwnd, msg, w, l)
	return r
}

// The tray and desktop loop stay live without a Gio window. A queued
// wake is just a hint: always check the latest request under the UI lock.
func (p *panel) awaitWindow() bool {
	if p.remote != nil {
		return true
	}
	for {
		p.ui.Lock()
		hidden, quit := p.winMedia.hidden, p.quitting
		p.ui.Unlock()
		if quit || !hidden {
			return !quit
		}
		<-p.wake
	}
}
func (p *panel) wakeWindow() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *panel) inTray() bool { return p.winMedia != nil && p.winMedia.hidden }

func (p *panel) hostEvent(event any) {
	switch e := event.(type) {
	case app.Win32ViewEvent:
		playerHWND.Store(e.HWND)
		if !e.Valid() {
			return
		}
		key := ownerProperty(p.dataDir)
		p.w.Run(func() {
			if ok, _, _ := playerSubclass.Call(e.HWND, playerCallback, 1, 0); ok != 0 && p.remote == nil {
				playerSetProp.Call(e.HWND, uintptr(unsafe.Pointer(key)), 1)
			}
		})
		p.ui.Lock()
		if p.remote != nil {
			p.check(p.control("window", fmt.Sprint(e.HWND)))
		} else if p.quitting {
			playerPost.Call(e.HWND, 0x10, 0, 0)
		} else if p.inTray() {
			playerShow.Call(e.HWND, 0)
		}
		p.ui.Unlock()
	case *app.ClosingEvent:
		p.ui.Lock()
		defer p.ui.Unlock()
		if p.remote != nil {
			// Closing now releases the entire GUI, including unsaved editors.
			if (p.cut != nil && !p.cut.saving) || p.rule != nil {
				result, _ := windows.MessageBox(windows.HWND(windowsPlayerHandle()), windows.StringToUTF16Ptr("Discard unsaved edits and close the window?"), windows.StringToUTF16Ptr("Yakker"), 0x134)
				if result != 6 {
					e.Abort()
					p.check(p.control("cancelClose"))
					return
				}
			}
			p.check(p.control("closing", fmt.Sprint(p.expanded)))
			return
		}
		if p.quitting || *bench || p.winMedia == nil {
			return
		}
		m := p.winMedia
		// Read the manager directly. The visible library snapshot may lag a start.
		now := p.r.manager.Snapshot()
		if m.tray != nil && (p.CloseToTray || keepRecorder(now)) && m.visible(false) {
			e.Abort()
			return
		}
		if now.ActiveCount > 0 && !confirmStop() {
			e.Abort()
		}
	}
}
func keepRecorder(s recording.Snapshot) bool {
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
func confirmStop() bool {
	const yesNoWarningDefaultNo = 0x134
	r, _ := windows.MessageBox(0, windows.StringToUTF16Ptr("Quit Yakker and stop active recordings?"), windows.StringToUTF16Ptr("Yakker"), yesNoWarningDefaultNo)
	return r == 6
}
func (p *panel) recorderOwner() string {
	if p.remote == nil && (p.winMedia == nil || p.winMedia.tray == nil) {
		return "Tray unavailable. Keep Yakker open for schedules."
	}
	return "Playback, recordings and schedules continue in the tray. Quit stops Yakker."
}
func (p *panel) backgroundControls(g C) {
	if p.remote == nil && (p.winMedia == nil || p.winMedia.tray == nil) {
		return
	}
	p.chip(g, "closeTray", "Always close to tray", 24, 510, 202, p.CloseToTray, func() {
		p.CloseToTray = !p.CloseToTray
		if err := p.savePreferences(); err != nil {
			p.CloseToTray = !p.CloseToTray
			p.check(err)
		}
	})
}

func (p *panel) engineOnly() bool { return p.winMedia != nil && p.winMedia.tray != nil }
