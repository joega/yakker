//go:build gio && !yakker_portable

package main

import (
	"github.com/joega/yakker/internal/recording"
)

const recordingAlerts = true

// The foreground recorder owns the library for the entire session. Hiding
// a window never closes the manager or hands an in-flight job to another process.
type windowsMedia struct {
	p                   *panel
	keys                *windowsKeys
	tray                *windowsTray
	last                recording.Snapshot
	hidden, startHidden bool
}

func startMedia(p *panel) mediaPublisher {
	m := &windowsMedia{p: p, startHidden: *backgroundStart && !*bench}
	m.keys = newWindowsKeys(m.enqueue)
	m.last = p.r.manager.NoticeSnapshot(nil)
	m.tray = newWindowsTray(m.enqueue)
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
	hwnd := windowsPlayerHandle()
	if hwnd == 0 || (!show && m.tray == nil) {
		return false
	}
	cmd := uintptr(0) // SW_HIDE
	if show {
		cmd = 9
	} // SW_RESTORE also raises a minimized player.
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
		ok, _, _ := playerPost.Call(windowsPlayerHandle(), 0x10, 0, 0)
		p.quitting = ok != 0
	}
}

func (m *windowsMedia) update(s mediaState) {
	m.keys.update(s.playing)
	if m.tray == nil {
		return
	}
	if m.startHidden && windowsPlayerHandle() != 0 {
		m.startHidden = false
		m.visible(false)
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
