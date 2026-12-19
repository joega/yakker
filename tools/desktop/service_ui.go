//go:build gio

package main

import (
	"errors"
	"path/filepath"

	"github.com/joega/yakker/internal/recording"
)

func (p *panel) watchOwner() {
	if p.endNotices != nil {
		p.endNotices()
		p.endNotices = nil
	}
	if p.r.manager != nil && !*bench && watchNotices != nil {
		p.endNotices = watchNotices(p.ctx, p.r.manager, p.dataDir)
	}
}

func (p *panel) manage(action string) {
	if p.quick.Busy {
		p.liveNotice("Wait for Quick Save to finish")
		return
	}
	if p.changing {
		return
	}
	p.changing = true
	p.status = "Checking the recorder and upcoming schedules…"
	// The worker uses an immutable copy of the ownership information. Playback
	// and UI changes remain on the serialized desktop loop.
	owner := &session{ctx: p.ctx, dataDir: p.dataDir, r: p.r, managed: p.managed}
	p.handoff.Add(1)
	go func() {
		defer p.handoff.Done()
		if p.remote != nil {
			_, err := p.remote.Control("service", action)
			p.post(func() { p.changing = false; p.check(errors.Join(err, p.control("state"), p.refresh())) })
			return
		}
		err := owner.manageService(action)
		p.post(func() {
			p.changing = false
			p.check(errors.Join(err, p.reconnect()))
		})
	}()
}

func (p *panel) reconnect() error {
	b := recording.StandaloneBackground(p.dataDir)
	enabled, err := b.Enabled()
	if err != nil {
		return err
	}
	if enabled != p.managed {
		old := p.r
		next, err := openDesktopRecorder(p.ctx, filepath.Dir(p.dataDir), old.stations, old.current, enabled)
		if err != nil {
			return err
		}
		p.r = next
		p.l.replaceBackend(next.backend)
		p.managed = enabled
		p.watchOwner()
		if err := old.close(); err != nil {
			return err
		}
	}
	return p.refresh()
}

func (p *panel) serviceControls(g C) {
	if !recording.BackgroundSupported() || p.changing {
		return
	}
	if p.managed {
		p.chip(g, "disableService", "Disable login", 24, 505, 142, false, func() { p.manage("disable") })
		p.chip(g, "retryService", "Retry", 177, 505, 88, false, func() { p.manage("retry") })
		pending := p.snapshot.RecorderUpdate
		if pending != "busy" || p.serviceDown {
			p.chip(g, "updateService", "Update recorder", 276, 505, 161, pending == "ready", func() { p.manage("update") })
		}
	} else if p.r.manager != nil || p.remote != nil {
		p.chip(g, "enableService", "Run at login", 24, 505, 144, false, func() { p.manage("enable") })
		p.label(g, 180, 505, width(g)-200, 34, 13, p.sub, false, "Keep recording after the window closes")
	}
}
