//go:build gio

package main

import "slices"

type platformPreferences struct {
	CloseToTray bool                  `json:",omitempty"`
	Listening   *listeningPreferences `json:",omitempty"`
}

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
	return platformPreferences{Listening: &v, CloseToTray: p.CloseToTray}
}

// Restore after custom stations have joined the catalog. Selecting by ID
// survives reordering and never starts playback during application launch.
func (p *panel) restoreListening() {
	if v := p.Listening; v != nil {
		if v.Volume >= 0 && v.Volume <= 100 {
			p.volume = v.Volume
		}
		p.muted = v.Muted
		if v.Theme == 0 || v.Theme == 2 {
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
