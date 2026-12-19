//go:build gio

package main

import "slices"

type listeningPreferences struct {
	Station string
	Volume  int
	Muted   bool
	Theme   int
}

func (p *panel) currentListening() listeningPreferences {
	return listeningPreferences{Station: p.r.current.ID, Volume: p.volume, Muted: p.muted, Theme: p.mode}
}

func (p *panel) listeningState() platformPreferences {
	v := p.currentListening()
	next := p.platformPreferences
	next.Listening = &v
	return next
}

// Restore after custom stations have joined the catalog. Selecting by ID
// survives reordering and never starts playback during application launch.
func (p *panel) restoreListening() {
	if v := p.Listening; v != nil {
		if v.Volume >= 0 && v.Volume <= 100 {
			p.volume = v.Volume
		}
		p.muted = v.Muted
		if v.Theme >= 0 && v.Theme <= 2 {
			p.mode = v.Theme
		}
		if i := slices.IndexFunc(p.r.stations, func(s station) bool { return s.ID == v.Station }); i >= 0 {
			p.index = i
			p.r.current = p.r.stations[i]
		}
	}
	p.platformPreferences = p.listeningState()
}

// Coalesce slider events on the existing desktop tick and flush once on
// exit. A failed preferences read must never cause an automatic overwrite.
func (p *panel) flushListening() error {
	if p.remote != nil || p.Listening == nil || p.currentListening() == *p.Listening {
		return nil
	}
	return p.savePreferences()
}

// Persist the fallback selection with the edit. Only the owner knows which
// stream is playing. A split window receives an index into the new catalog.
func (p *panel) saveCatalog(oldCustomCount int) error {
	previous := p.r.current
	stations := slices.Concat(p.r.stations[:len(p.r.stations)-oldCustomCount], p.Custom)
	index := slices.IndexFunc(stations, func(s station) bool { return s.ID == previous.ID })
	if err := p.savePreferencesFor(stations[max(index, 0)].ID); err != nil {
		return err
	}
	p.nextBuffer, p.recordMinutes = p.Buffer, p.Minutes
	p.r.stations = stations
	if p.remote != nil {
		p.r.current = stations[p.index]
		p.Listening.Station = p.r.current.ID
		return nil
	}
	live := p.active() && p.head().ID == ""
	if live && index < 0 {
		p.stopAudio()
	}
	p.index = max(index, 0)
	p.r.current = stations[p.index]
	if live && index >= 0 && previous.StreamURL != p.r.current.StreamURL {
		paused := p.paused
		if err := p.session.start(true); err != nil {
			// The catalog is already committed. Report playback failure
			// without rolling back the station edit.
			p.check(err)
		} else if paused {
			p.check(p.toggle())
		}
	}
	return nil
}
