//go:build gio

package main

import (
	"fmt"
	"gioui.org/widget"
	"strconv"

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
			key.Filter{Name: "S", Required: key.ModCtrl, Optional: key.ModShift},
			key.Filter{Name: "I"}, key.Filter{Name: "O"}, key.Filter{Name: key.NameEscape},
			key.Filter{Name: "B", Required: key.ModCtrl},
			key.Filter{Name: "J", Required: key.ModCtrl},
			key.Filter{Name: key.NameCtrl, Optional: key.ModCtrl | key.ModShift},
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
				duration := p.quickSeconds()
				if k.Modifiers.Contain(key.ModShift) {
					duration = 60
				}
				p.runLiveAction("quickSave", int64(duration))
			}
		case "I", "O", key.NameEscape:
			if !p.playbackOnly() {
				p.markClip(k.Name)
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
	step, save, arrow, mark, count := 29, 73, 21, 28, 27
	if wide {
		step, save, arrow, mark, count = 38, 94, 22, 98, 34
	}
	if p.playbackOnly() {
		save, arrow = 0, 0
	}
	span := 20 + 3*step + 8 + save + arrow + mark + count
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
		secs := p.quickSeconds()
		label := fmt.Sprintf("Save %ds", secs)
		if secs%60 == 0 {
			label = fmt.Sprintf("Save %dm", secs/60)
		}
		icon := icons.FileFileDownload
		if !wide {
			icon = nil
		}
		run := func() { p.runLiveAction("quickSave", int64(secs)) }
		choose := func() { p.quickMenu = &quickMenu{generation: p.generation, seconds: input(strconv.Itoa(secs))} }
		if p.quick.Busy {
			label, run, choose = "Saving…", nil, nil
		}
		button("quickSave", fmt.Sprintf("Save up to %d seconds · Ctrl+S", secs), label, save, icon, run)
		button("quickOptions", "Choose clip length · Ctrl+Shift+S saves 60s", "", arrow, icons.NavigationArrowDropDown, choose)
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

// Keep the chooser within the waveform footprint in both window sizes.
type quickMenu struct {
	generation uint64
	seconds    widget.Editor
	invalid    bool
}

func (p *panel) quickOptions(g C) {
	m := p.quickMenu
	for {
		ev, ok := g.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if k, ok := ev.(key.Event); ok && k.State == key.Press {
			p.quickMenu = nil
			return
		}
	}
	save := func(n int64) {
		p.quickMenu = nil
		if m.generation == p.generation && !p.quick.Busy {
			p.runLiveAction("quickSave", n)
		}
	}
	w := min(width(g), 490)
	x := (width(g) - w) / 2
	y := max(0, (height(g)-80)/2)
	step := (w - 76) / 4
	for i, n := range []int64{15, 30, 60, -1} {
		label := fmt.Sprintf("%ds", n)
		if n == -1 {
			label = "All"
		}
		p.chip(g, "quick"+label, label, x+i*step, y, step-6, false, func() { save(n) })
	}
	p.chip(g, "quickCancel", "Cancel", x+4*step, y, 76, false, func() { p.quickMenu = nil })
	hint := "Custom · seconds"
	tint := p.sub
	if m.invalid {
		hint = "Enter 1–1800 seconds"
		tint = p.red
	}
	p.label(g, x+4, y+40, w-212, 38, 13, tint, true, hint)
	p.field(g, &m.seconds, x+w-202, y+40, 110, "1–1800")
	p.chip(g, "quickCustom", "Save", x+w-86, y+42, 86, true, func() {
		n, err := quickDuration(m.seconds.Text())
		if err != nil {
			m.invalid = true
			return
		}
		save(int64(n))
	})
}
