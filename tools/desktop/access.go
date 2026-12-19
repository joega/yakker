//go:build gio

package main

import (
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

// The clip editor owns preview playback. Other auxiliary views can control
// the current station or recording without losing the editor's draft.
func (p *panel) auxiliaryTransport(g C, v view) {
	x := width(g) - 370
	data := icons.AVPlayArrow
	if v.play == "Pause" {
		data = icons.AVPause
	}
	p.label(g, 248, 10, x-260, 34, 13, p.sub, false, v.title)
	p.symbol(g, "auxBack", "Rewind 30 seconds", x, 9, 36, 19, p.sub, icons.AVReplay30, func() { p.skip("back") })
	p.symbol(g, "auxPlay", v.play+" "+v.title, x+40, 9, 36, 23, p.accent, data, func() { p.check(p.toggle()) })
	p.symbol(g, "auxForward", "Forward 30 seconds", x+80, 9, 36, 19, p.sub, icons.AVForward30, func() { p.skip("forward") })
	data = icons.AVVolumeUp
	if p.muted || p.volume == 0 {
		data = icons.AVVolumeOff
	}
	p.symbol(g, "auxMute", v.mute, x+120, 9, 36, 19, p.sub, data, p.mute)
}

// Only truncated titles need an extra keyboard stop. Hover registers no
// press handler, preserving the compact player's station picker shortcut.
func (p *panel) titleFocus(g C, title, subtitle string) bool {
	tag := &p.titleHover
	defer pointer.PassOp{}.Push(g.Ops).Pop()
	tag.Add(g.Ops)
	semantic.LabelOp(title + " · " + subtitle).Add(g.Ops)
	for {
		_, ok := g.Event(key.FocusFilter{Target: tag})
		if !ok {
			break
		}
	}
	return tag.Update(g.Source) || g.Focused(tag)
}

func (p *panel) textTip(g C, x, y, w int, value string) {
	at(g, x, y, w, height(g)-y-4, func(g C) {
		p.fonts.check(p.th, strings.ReplaceAll(value, "\n", " "))
		l := material.Label(p.th, unit.Sp(14), value)
		l.Color = p.fg
		m := op.Record(g.Ops)
		g.Constraints.Min.Y = 0
		d := layout.UniformInset(10).Layout(g, l.Layout)
		call := m.Stop()
		widget.Border{Width: 1, Color: p.accent, CornerRadius: 8}.Layout(g, func(g C) D {
			box(g, 0, 0, w, int(float32(d.Size.Y)/g.Metric.PxPerDp+.5), 8, p.bg)
			call.Add(g.Ops)
			return d
		})
	})
}
