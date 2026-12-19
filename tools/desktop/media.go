//go:build gio

package main

import (
	"flag"
	"fmt"
	"runtime/debug"
	"time"
)

var diagnostics = flag.Bool("diagnostics", false, "write live frame counters to stdout every five seconds")

// The desktop loop serializes publication with transport actions and layout.
// Optional native controls can disappear without affecting playback.
type mediaPublisher interface {
	update(mediaState)
	close()
}

// Only expose metadata needed by desktop controls. Keep file paths, URLs
// and schedule names out of the platform adapter. Times are microseconds.
type mediaState struct {
	key, title, station               string
	position, length                  int64
	speed, volume                     float64
	saved, playing, paused, canChange bool
	countKnown                        bool
	recordings                        int
}

func (s mediaState) seekTarget(relative bool, us int64) (int64, bool) {
	if s.length <= 0 {
		return 0, false
	}
	if relative {
		us = s.position + max(-s.position, min(us, s.length-s.position))
	}
	return us, us >= 0 && us <= s.length
}

// These commands run on the serialized desktop loop. A platform event
// can arrive after playback changed or the user opened the clip editor.
func (p *panel) setPlaying(play bool) {
	state := p.read().play
	if (play && state == "Play") || (!play && state == "Pause") {
		p.check(p.toggle())
	}
}

func (p *panel) stepStation(n int) {
	if p.cut != nil {
		p.status = "Close the clip editor before tuning"
		return
	}
	count := len(p.r.stations)
	if count > 0 {
		p.check(p.tune((p.index + count + n) % count))
	}
}

func micros(n int64) int64 { return n * 1000000 / sampleRate }
func (p *panel) mediaTrack() mediaState {
	key, title := p.r.current.ID, p.r.current.Name
	var pos, length int64
	speed := 1.0
	h := p.head()
	if h.ID != "" {
		key = "saved/" + h.ID
		pos, length, speed = h.Frame, h.Length, h.Speed
		for _, r := range p.l.items {
			if r.ID == h.ID {
				title = r.Label
				break
			}
		}
		if p.l.clip {
			for _, c := range p.snapshot.Clips {
				if c.ID == h.ID {
					title = c.Title
					break
				}
			}
		}
	} else if p.active() {
		end, frame, _ := p.stats()
		length = p.available(end)
		pos = max(0, length-(end-frame))
		if program := p.program.Load(); program != nil && *program != "" {
			title = *program
		}
	}
	state := mediaState{key: key, title: title, position: micros(pos), length: micros(length), speed: speed,
		saved: h.ID != "", playing: p.active(), canChange: p.cut == nil, station: p.r.current.Name,
		paused: (h.ID == "" && p.paused) || (h.ID != "" && (h.Paused || h.Completed))}
	if !p.muted {
		state.volume = float64(p.volume) / 100
	}
	if !p.playbackOnly() && p.snapshot != nil && !p.serviceDown {
		state.countKnown = true
		state.recordings = p.snapshot.ActiveCount
	}
	return state
}

var trimGraphicsHeap = func() {}

// Coalesce resize bursts. The driver and Go heap both hold setup scratch
// space. Never trim on every frame, or while holding the UI mutex.
func (p *panel) reclaimDue(now time.Time) bool {
	hidden := !p.lastFrame.IsZero() && now.Sub(p.lastFrame) >= 5*time.Second
	if hidden {
		p.lastFrame = time.Time{}
	}
	if !hidden && (p.reclaimAfter.IsZero() || now.Before(p.reclaimAfter)) {
		return false
	}
	p.reclaimAfter = time.Time{}
	return true
}

// Wayland can block in eglSwapBuffers for the lifetime of a hidden
// workspace. Serialize commands with layout but never hold the player
// lock while waiting for a frame or presenting it.
func (p *panel) desktopLoop(done <-chan struct{}, media mediaPublisher) {
	if media != nil {
		defer media.close()
	}
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	var nextReport, nextCheckpoint time.Time
	var pending <-chan refreshResult
	defer func() {
		if pending != nil {
			<-pending
		}
	}()
	for {
		var action func()
		var result *refreshResult
		select {
		case <-done:
			return
		case action = <-p.events:
		case value := <-pending:
			result = &value
			pending = nil
		case <-tick.C:
		}
		p.ui.Lock()
		if action != nil {
			action()
		} else if result != nil {
			p.applyRefresh(*result)
		} else {
			if err := p.flushListening(); err != nil {
				p.check(err)
			}
			if p.active() {
				p.checkSleep()
			}
			if !p.playbackOnly() && pending == nil && !p.changing && time.Since(p.lastRead) >= 3*time.Second {
				// The tray tracks changes through NoticeSnapshot. Avoid scanning
				// the entire library for a hidden UI, but retain playback checkpoints.
				if p.engineOnly() || (p.inTray() && !p.managed && p.widgetClients == 0) {
					if now := time.Now(); !now.Before(nextCheckpoint) {
						p.checkpointPlayback()
						nextCheckpoint = now.Add(3 * time.Second)
					}
				} else {
					pending = p.requestRefresh()
				}
			}
		}
		if media != nil {
			media.update(p.mediaTrack())
		}
		reclaim := p.reclaimDue(time.Now())
		// The rewind ring has finished allocating its pages. Release temporary
		// decoder and layout storage once, keeping every retained packet.
		if p.active() && p.reclaimAtFrame > 0 {
			if end, _, _ := p.stats(); end >= p.reclaimAtFrame {
				p.reclaimAtFrame = 0
				reclaim = true
			}
		}
		var counters [3]int64
		report := *diagnostics && p.active() && time.Now().After(nextReport)
		if report {
			counters[0], counters[1], counters[2] = p.stats()
			nextReport = time.Now().Add(5 * time.Second)
		}
		window := p.w
		if p.inTray() {
			window = nil
		}
		p.ui.Unlock()
		if report {
			fmt.Printf("frames %d %d %d\n", counters[0], counters[1], counters[2])
		}
		if reclaim {
			debug.FreeOSMemory()
			trimGraphicsHeap()
		}
		if action != nil && window != nil {
			window.Invalidate()
		}
	}
}
