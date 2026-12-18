//go:build gio && !yakker_portable

package main

import (
	"unsafe"

	"github.com/joega/yakker/internal/recording"
)

const recordingAlerts = true

// The foreground recorder owns the library for the entire session. Hiding
// a window never closes the manager or hands an in-flight job to another process.
type windowsMedia struct {
	p      *panel
	keys   *windowsKeys
	tray   *windowsTray
	last   recording.Snapshot
	hidden bool
}

func startMedia(p *panel) mediaPublisher {
	p.wake = make(chan struct{}, 1)
	m := &windowsMedia{p: p}
	m.keys = newWindowsKeys(m.enqueue)
	m.last = p.r.manager.NoticeSnapshot(nil)
	m.tray = newWindowsTray(m.enqueue)
	if m.tray != nil {
		key := ownerProperty(p.dataDir)
		registered, _, _ := playerSetProp.Call(m.tray.hwnd, uintptr(unsafe.Pointer(key)), 1)
		m.hidden = registered != 0 && *backgroundStart && !*bench
	}
	p.winMedia = m
	activeHost.Store(m)
	return m
}

// Never wait for Gio in a shell callback. Dispatch through the same queue
// as editor results and other desktop actions.
func (m *windowsMedia) enqueue(command string) {
	select {
	case m.p.events <- func() { m.dispatch(command) }:
	default:
	}
}

func (m *windowsMedia) visible(show bool) bool {
	p := m.p
	if p.quitting || (!show && m.tray == nil) {
		return false
	}
	hwnd := windowsPlayerHandle()
	if hwnd == 0 {
		m.hidden = !show
		if show {
			p.wakeWindow()
		}
		return true
	}
	cmd := uintptr(0)
	if show {
		cmd = 9
	} // SW_RESTORE
	if ok, _, _ := playerShow.Call(hwnd, cmd); ok == 0 {
		return false
	}
	m.hidden = !show
	if show {
		playerForeground.Call(hwnd)
	}
	return true
}

func (m *windowsMedia) dispatch(command string) {
	p := m.p
	switch command {
	case "show":
		m.visible(true)
	case "hide":
		m.visible(false)
	case "play":
		p.check(p.toggle())
	case "prev":
		p.stepStation(-1)
	case "next":
		p.stepStation(1)
	case "stop":
		p.stopAudio()
	case "pause":
		p.setPlaying(false)
	case "resume":
		p.setPlaying(true)
	case "record":
		if err := p.record(); err != nil {
			p.check(err)
			m.visible(true)
		}
	case "quit":
		if p.r.manager.NoticeSnapshot(nil).ActiveCount > 0 && !confirmStop() {
			return
		}
		if hwnd := windowsPlayerHandle(); hwnd != 0 {
			ok, _, _ := playerPost.Call(hwnd, 0x10, 0, 0)
			p.quitting = ok != 0
		} else {
			p.quitting = true
			p.wakeWindow()
		}
	}
}

func (m *windowsMedia) update(s mediaState) {
	m.keys.update(s.playing)
	if m.tray == nil {
		return
	}
	next := m.p.r.manager.NoticeSnapshot(&m.last)
	recordingHere := false
	if next.ActiveCount > 0 && m.p.snapshot != nil {
		for _, r := range m.p.snapshot.Recordings {
			if r.Status == "recording" && r.StationID == m.p.r.current.ID {
				recordingHere = true
				break
			}
		}
	}
	m.tray.update(s.playing && !s.paused, next.ActiveCount, m.hidden, recordingHere)
	if next.Recordings != nil {
		for _, msg := range updates(m.last, next, m.p.preferences) {
			m.tray.notify(msg.title, msg.body)
		}
		m.last = next
	}
}

func (m *windowsMedia) close() {
	activeHost.CompareAndSwap(m, nil)
	m.keys.close()
	if m.tray != nil {
		m.tray.close()
	}
}
