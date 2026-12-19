//go:build gio

package main

import (
	"fmt"
	"time"

	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

func (p *panel) masthead(g C) {
	w := width(g)
	for i, n := range []int{10, 21, 32, 16, 24, 11} {
		box(g, 20+i*6, 27-n/2, 3, n, 2, p.accent)
	}
	p.label(g, 66, 6, 86, 42, 22, p.fg, true, "Yakker")
	p.indicators(g, 148, 10)
	if p.releases.alert() && p.settings == nil && p.rule == nil && p.cut == nil && p.recordDetail == "" {
		p.chip(g, "updateAlert", "Update available", 280, 10, 158, true, p.showUpdates)
	}
	if p.active() {
		p.symbol(g, "stop", "Stop playback", w-207, 9, 36, 19, p.sub, icons.AVStop, p.stopAudio)
	}
	p.themeButton(g, w-168, 9)
	p.modeButton(g, w-130, 9, true)
}
func (p *panel) indicators(g C, x, y int) {
	if !p.sleepUntil.IsZero() {
		p.chip(g, "timer", fmt.Sprintf("%dm ×", max(1, int(time.Until(p.sleepUntil).Minutes())+1)), x, y, 68, true, func() { p.setTimer(0) })
		x += 70
	}
	if n := p.snapshot.ActiveCount; n > 0 {
		p.icon(g, x, y+9, 15, p.red, icons.AVFiberManualRecord)
		p.label(g, x+17, y, 30, 34, 13, p.red, true, fmt.Sprint(n))
	}
}
func (p *panel) themeButton(g C, x, y int) {
	p.symbol(g, "theme", "Cycle theme", x, y, 36, 19, p.sub, icons.ImagePalette, func() {
		p.cycle()
		if p.remote != nil {
			p.check(p.savePreferences())
		}
	})
}
func (p *panel) modeButton(g C, x, y int, big bool) {
	label, icon := "Full player", icons.NavigationFullscreen
	if big {
		label, icon = "Compact", icons.NavigationFullscreenExit
	}
	p.hit(g, "mode", label, x, y, 118, 36, 8, p.expand, func(g C) {
		p.icon(g, 6, 6, 24, p.accent, icon)
		p.label(g, 35, 0, 83, 36, 14, p.accent, true, label)
	})
}
func (p *panel) favoriteButton(g C, id, title string, x, y int) {
	icon, c := icons.ActionFavoriteBorder, p.sub
	if p.Favorites[id] {
		icon, c = icons.ActionFavorite, p.accent
	}
	p.symbol(g, "playerFavorite", "Favorite "+title, x, y, 36, 21, c, icon, func() { p.toggleFavorite(id) })
}
func (p *panel) stationButtons(g C, center, delta, y int) {
	step := func(d int) { p.selectStation((p.index + d + len(p.r.stations)) % len(p.r.stations)) }
	p.symbol(g, "prev", "Previous station", center-delta-18, y, 36, 21, p.sub, icons.AVSkipPrevious, func() { step(-1) })
	p.symbol(g, "next", "Next station", center+delta-18, y, 36, 21, p.sub, icons.AVSkipNext, func() { step(1) })
}

// Secondary compact controls replace the waveform only while explicitly open.
func (p *panel) toolsRow(g C, v view, id string, y int) {
	w := width(g)
	box(g, 16, y+7, w-32, 66, 12, p.surface)
	p.stationButtons(g, 65, 20, y+22)
	if p.active() {
		p.symbol(g, "stop", "Stop playback", 111, y+22, 36, 21, p.fg, icons.AVStop, p.stopAudio)
	}
	p.themeButton(g, 154, y+22)
	if p.head().ID == "" && !p.playbackOnly() {
		p.favoriteButton(g, id, v.title, 197, y+22)
	}
	p.indicators(g, 240, y+23)
	p.symbol(g, "closeTools", "Return to timeline", w-64, y+22, 36, 20, p.fg, icons.NavigationClose, func() { p.compactTools = false })
}

// Preserve the transport layout when stopped or listening without history.
// Unavailable controls have no pointer or keyboard target.
func (p *panel) skipButton(g C, enabled bool, id, direction string, x, y, n, size int, c ink) {
	label, icon := "Rewind 30 seconds", icons.AVReplay30
	if direction == "forward" {
		label, icon = "Forward 30 seconds", icons.AVForward30
	}
	if !enabled {
		offset := (n - size) / 2
		p.icon(g, x+offset, y+offset, size, blend(p.bg, p.fg, 32), icon)
		return
	}
	p.symbol(g, id, label, x, y, n, size, c, icon, func() { p.skip(direction) })
}

func (p *panel) transport(g C, v view, y int, big bool) {
	w := width(g)
	center := w / 2
	size, skip, outer, margin := 56, 58, 0, 16
	if big {
		size, skip, outer, margin = 64, 68, min(119, center-157), 22
		if outer < 110 {
			skip = 59
		}
		p.stationButtons(g, center, outer, y+size/2-18)
	}
	mid := y + size/2
	p.skipButton(g, v.canSkip, "back", "back", center-skip-22, mid-22, 44, 30, p.fg)
	p.skipButton(g, v.canSkip, "forward", "forward", center+skip-22, mid-22, 44, 30, p.fg)
	p.hit(g, "play", v.play, center-size/2, y, size, size, size/2, func() { p.check(p.toggle()) }, func(g C) {
		color := p.accent
		if p.buttons["play"].Hovered() {
			color = blend(color, p.fg, 18)
		}
		if p.buttons["play"].Pressed() {
			color = blend(color, p.bg, 14)
		}
		box(g, 0, 0, size, size, size/2, color)
		icon := icons.AVPlayArrow
		if v.play == "Pause" {
			icon = icons.AVPause
		}
		p.icon(g, size/2-18, size/2-18, 36, on(color), icon)
	})
	space := center - skip - 22 - margin
	if big {
		space = center - outer - 18 - margin
	}
	p.volumeControl(g, margin, mid-17, min(169, space), v)
	if p.playbackOnly() {
		return
	}
	x := w - margin - 38
	if v.rec != "Stop rec" {
		v.rec = "Record…"
	}
	p.hit(g, "record", v.rec+" · "+p.r.current.Name, x, mid-19, 38, 38, 19, p.recordNow, func(g C) {
		box(g, 8, 8, 22, 22, 11, p.red)
		if v.rec != "Stop rec" {
			box(g, 11, 11, 16, 16, 8, p.bg)
		} else {
			box(g, 15, 15, 8, 8, 1, p.bg)
		}
	})
	if p.active() && !p.liveOnly {
		p.hit(g, "cut", "Clip", x-73, mid-19, 70, 38, 8, p.beginCut, func(g C) {
			p.icon(g, 5, 9, 20, p.fg, icons.ContentContentCut)
			p.label(g, 31, 0, 39, 38, 15, p.fg, false, "Clip")
		})
		box(g, x-2, mid-11, 1, 22, 0, p.line)
	}
	if h := p.head(); h.ID != "" {
		p.chip(g, "speed", fmt.Sprintf("%g×", h.Speed), w-margin-61, 49, 61, true, func() {
			next := h.Speed + .25
			if next > 2 {
				next = .75
			}
			p.check(p.adjust("speed", fmt.Sprint(next)))
		})
	}
}
func (p *panel) volumeControl(g C, x, y, w int, v view) {
	data := icons.AVVolumeUp
	if p.muted || p.volume == 0 {
		data = icons.AVVolumeOff
	}
	p.symbol(g, "mute", v.mute, x-5, y, 34, 22, p.fg, data, p.mute)
	at(g, x+28, y, w-68, 34, func(g C) {
		if p.volumeSlider.Update(g) {
			p.gain(int(p.volumeSlider.Value*100 + .5))
		} else {
			p.volumeSlider.Value = float32(p.volume) / 100
		}
		slider := material.Slider(p.th, &p.volumeSlider)
		slider.Color = p.sub
		slider.Layout(g)
	})
	p.label(g, x+w-39, y, 40, 34, 12, p.sub, false, fmt.Sprintf("%d%%", p.volume))
}
