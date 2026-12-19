//go:build gio

package main

import (
	"fmt"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

// Keep direct live actions separate from the existing saved-show controls.
// The owner validates the range again when the command arrives.
func (p *panel) runLiveAction(action string, value int64) {
	p.compactTools = false
	p.liveAction(action, value)
}

func (p *panel) liveShortcuts(g C) {
	if !p.active() || p.head().ID != "" || p.liveOnly || p.recordDetail != "" || p.locate != "" {
		p.liveHeld = [2]bool{}
		return
	}
	for {
		e, ok := g.Event(
			key.Filter{Name: "1", Required: key.ModCtrl},
			key.Filter{Name: "2", Required: key.ModCtrl},
			key.Filter{Name: "3", Required: key.ModCtrl},
			key.Filter{Name: "S", Required: key.ModCtrl},
			key.Filter{Name: "B", Required: key.ModCtrl},
			key.Filter{Name: "J", Required: key.ModCtrl},
			key.Filter{Name: key.NameCtrl, Optional: key.ModCtrl},
		)
		if !ok {
			return
		}
		k, ok := e.(key.Event)
		if !ok {
			continue
		}
		// Key repeat produces more Press events while held. Release the
		// latch on either key, including Ctrl released before the letter.
		if k.Name == key.NameCtrl {
			p.liveHeld = [2]bool{}
			continue
		}
		if k.Name == "S" || k.Name == "B" {
			i := 0
			if k.Name == "B" {
				i = 1
			}
			held := p.liveHeld[i]
			p.liveHeld[i] = k.State == key.Press
			if held {
				continue
			}
		}
		if k.State != key.Press {
			continue
		}
		switch k.Name {
		case "1", "2", "3":
			p.runLiveAction("replay", [...]int64{10, 30, 60}[k.Name[0]-'1'])
		case "S":
			if !p.playbackOnly() && !p.quick.Busy {
				p.runLiveAction("quickSave", 0)
			}
		case "B":
			p.runLiveAction("markLive", 0)
		case "J":
			p.runLiveAction("jumpLive", 0)
		}
	}
}

// The compact caption leaves room for the buffer length on the left and the
// existing Go live target on the right. The buttons never steal a seek drag.
func (p *panel) liveControls(g C, y int) {
	wide := width(g) >= 540
	step, save, mark, count := 32, 80, 30, 32
	if wide {
		step, save, mark, count = 40, 100, 106, 36
	}
	if p.playbackOnly() {
		save = 0
	}
	span := 20 + 3*step + 8 + save + mark + count
	x := (width(g)-span)/2 - 10
	var tip string
	button := func(id, help, text string, w int, icon []byte, action func()) {
		tint := p.sub
		if id == "quickSave" || id == "markLive" {
			tint = p.accent
		}
		if action == nil {
			tint = blend(p.bg, p.fg, 35)
		}
		draw := func(g C) {
			if id == "liveMarkList" {
				tint := p.bookmarkColor()
				box(g, 2, 3, w-4, 20, 8, blend(p.bg, tint, 17))
				l := material.Label(p.th, 12, text)
				l.Color = tint
				layout.Center.Layout(g, l.Layout)
				return
			}
			start := 6
			if icon != nil {
				p.icon(g, 6, 5, 16, tint, icon)
				start = 25
			}
			if text != "" {
				p.label(g, start, 0, w-start, 26, 12, tint, true, text)
			}
		}
		if action != nil {
			p.hit(g, id, help, x, y, w, 26, 6, action, draw)
			if b := p.buttons[id]; b.Hovered() || g.Focused(b) {
				tip = help
			}
		} else {
			at(g, x, y, w, 26, draw)
		}
		x += w
	}
	p.icon(g, x, y+5, 16, p.sub, icons.AVReplay)
	x += 20
	for _, choice := range [...]struct {
		id, help, label string
		seconds         int64
	}{
		{"replay10", "Replay 10 seconds · Ctrl+1", "10s", 10},
		{"replay30", "Replay 30 seconds · Ctrl+2", "30s", 30},
		{"replay60", "Replay 60 seconds · Ctrl+3", "60s", 60},
	} {
		button(choice.id, choice.help, choice.label, step, nil, func() { p.runLiveAction("replay", choice.seconds) })
	}
	box(g, x+2, y+6, 1, 14, 0, p.line)
	x += 8
	if save > 0 {
		label := "Save 30s"
		run := func() { p.runLiveAction("quickSave", 0) }
		if p.quick.Busy {
			label, run = "Saving…", nil
		}
		button("quickSave", "Save up to 30 seconds · Ctrl+S", label, save, icons.FileFileDownload, run)
	}
	label := ""
	if wide {
		label = "Bookmark"
	}
	button("markLive", "Bookmark this moment · Ctrl+B", label, mark, icons.ActionBookmarkBorder, func() { p.runLiveAction("markLive", 0) })
	if n := len(p.liveMarks()); n > 0 {
		button("liveMarkList", "Live bookmarks · Ctrl+J jumps to latest", fmt.Sprint(n), count, nil, func() {
			if p.rule != nil || p.settings != nil || p.cut != nil || p.recordDetail != "" || p.playbackOnly() {
				p.runLiveAction("jumpLive", 0)
				return
			}
			if !p.expanded {
				p.expand()
			}
			p.switchTab("Bookmarks")
		})
	}
	// Keep feedback visible after activation even if the pointer stays put.
	if p.status != "" {
		tip = p.status
	}
	if tip != "" {
		w := min(width(g), len([]rune(tip))*7+30)
		left := (width(g) - w) / 2
		box(g, left, 0, w, 23, 7, p.surface)
		at(g, left+5, 0, w-10, 23, func(g C) {
			p.fonts.check(p.th, tip)
			l := material.Label(p.th, 12, tip)
			l.Color = p.fg
			l.MaxLines = 1
			layout.Center.Layout(g, l.Layout)
		})
	}
}
