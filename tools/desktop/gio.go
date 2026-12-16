//go:build gio

package main

import (
	"fmt"
	"image/color"
	"os"
	"time"

	"gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type panel struct {
	*session
	w                        *app.Window
	th                       *material.Theme
	buttons                  map[string]*widget.Clickable
	date, startTime, endTime widget.Editor
	volumeSlider, timeline   widget.Float
	list                     widget.List
	expanded, light          bool
	exercise
}
type C = layout.Context
type D = layout.Dimensions

func runUI(s *session) {
	go func() {
		p := &panel{session: s, w: new(app.Window), th: material.NewTheme(), buttons: make(map[string]*widget.Clickable)}
		p.list.Axis = layout.Vertical
		p.date.SingleLine = true
		p.startTime.SingleLine = true
		p.endTime.SingleLine = true
		p.date.SetText(time.Now().AddDate(0, 0, 1).Format(time.DateOnly))
		p.startTime.SetText("09:00")
		p.endTime.SetText("10:00")
		p.w.Option(app.Title("Yakker · Gio"), app.Size(480, 310), app.MinSize(460, 300))
		var ops op.Ops
		for {
			switch e := p.w.Event().(type) {
			case app.DestroyEvent:
				s.close()
				if e.Err != nil {
					fmt.Fprintln(os.Stderr, e.Err)
					os.Exit(1)
				}
				os.Exit(0)
			case app.FrameEvent:
				g := app.NewContext(&ops, e)
				p.tick(s, p.expand, func() { p.w.Perform(system.ActionClose) })
				p.frame(g)
				g.Execute(op.InvalidateCmd{At: g.Now.Add(500 * time.Millisecond)})
				e.Frame(g.Ops)
			}
		}
	}()
	app.Main()
}
func (p *panel) expand() {
	p.expanded = !p.expanded
	if p.expanded {
		p.w.Option(app.MinSize(620, 520), app.Size(720, 640))
	} else {
		p.w.Option(app.MinSize(460, 300), app.Size(480, 310))
	}
}
func (p *panel) button(id, label string, fn func()) layout.FlexChild {
	return layout.Rigid(func(g C) D {
		b := p.buttons[id]
		if b == nil {
			b = new(widget.Clickable)
			p.buttons[id] = b
		}
		if b.Clicked(g) {
			fn()
		}
		style := material.Button(p.th, b, label)
		style.TextSize = 14
		style.Inset = layout.Inset{Top: 8, Bottom: 8, Left: 13, Right: 13}
		return layout.Inset{Right: 6, Top: 3, Bottom: 3}.Layout(g, style.Layout)
	})
}
func row(items ...layout.FlexChild) layout.FlexChild {
	return layout.Rigid(func(g C) D { return layout.Flex{Alignment: layout.Middle}.Layout(g, items...) })
}
func (p *panel) label(size unit.Sp, label string) layout.FlexChild {
	return layout.Rigid(func(g C) D {
		l := material.Label(p.th, size, label)
		l.MaxLines = 1
		return layout.Inset{Top: 4, Bottom: 4}.Layout(g, l.Layout)
	})
}
func (p *panel) field(e *widget.Editor, hint string) layout.FlexChild {
	return layout.Flexed(1, func(g C) D {
		return layout.Inset{Right: 6}.Layout(g, func(g C) D {
			return widget.Border{Color: p.th.ContrastBg, Width: 1, CornerRadius: 5}.Layout(g, func(g C) D {
				return layout.UniformInset(8).Layout(g, material.Editor(p.th, e, hint).Layout)
			})
		})
	})
}
func (p *panel) frame(g C) {
	s := p.session
	for {
		ev, ok := g.Event(key.Filter{Name: "P", Required: key.ModCtrl}, key.Filter{Name: "E", Required: key.ModCtrl}, key.Filter{Name: "M", Required: key.ModCtrl})
		if !ok {
			break
		}
		if k, ok := ev.(key.Event); ok && k.State == key.Press {
			switch k.Name {
			case "P":
				s.check(s.toggle())
			case "E":
				p.expand()
			case "M":
				s.mute()
			}
		}
	}
	th := p.th
	th.Bg = color.NRGBA{19, 26, 36, 255}
	th.Fg = color.NRGBA{230, 239, 246, 255}
	th.ContrastBg = color.NRGBA{110, 225, 196, 255}
	th.ContrastFg = th.Bg
	if p.light {
		th.Bg, th.Fg = th.Fg, th.Bg
		th.ContrastBg = color.NRGBA{0, 105, 94, 255}
		th.ContrastFg = th.Bg
	}
	paint.Fill(g.Ops, th.Bg)
	v := s.read()
	mode := "Expand"
	if p.expanded {
		mode = "Compact"
	}
	step := func(d int) { s.check(s.tune((s.index + d + len(s.r.stations)) % len(s.r.stations))) }
	if p.timeline.Update(g) {
		s.check(s.seek(float64(p.timeline.Value)))
	} else if !p.timeline.Dragging() {
		p.timeline.Value = float32(v.fraction)
	}
	if p.volumeSlider.Update(g) {
		s.gain(int(p.volumeSlider.Value*100 + .5))
	} else {
		p.volumeSlider.Value = float32(s.volume) / 100
	}
	controls := []layout.FlexChild{
		row(p.label(15, "Y A K K E R"), layout.Flexed(1, layout.Spacer{}.Layout), p.button("theme", "Theme", func() { p.light = !p.light }), p.button("mode", mode, p.expand)),
		p.label(24, v.title), p.label(14, v.detail),
		layout.Rigid(material.Slider(th, &p.timeline).Layout),
		row(p.button("prev", "Prev", func() { step(-1) }), p.button("play", v.play, func() { s.check(s.toggle()) }), p.button("next", "Next", func() { step(1) }), p.button("live", "Live", func() { s.check(s.live()) }), p.button("record", v.rec, func() { s.check(s.record()) })),
		row(p.button("mute", v.mute, s.mute), layout.Flexed(1, material.Slider(th, &p.volumeSlider).Layout), p.label(14, fmt.Sprintf("%d%%", s.volume))),
	}
	if p.expanded {
		controls = append(controls, p.label(16, "Schedule once   ·   "+s.snapshot.LocalTimezone+"   ·   Date / start / end"),
			row(p.field(&p.date, "YYYY-MM-DD"), p.field(&p.startTime, "Start"), p.field(&p.endTime, "End"), p.button("add", "Schedule", func() { s.check(s.schedule(p.date.Text(), p.startTime.Text(), p.endTime.Text())) })),
			p.label(16, "Upcoming & recordings"), layout.Flexed(1, p.library))
	}
	layout.UniformInset(16).Layout(g, func(g C) D { return layout.Flex{Axis: layout.Vertical}.Layout(g, controls...) })
}
func (p *panel) library(g C) D {
	s := p.session
	state := s.snapshot
	n := len(state.Schedules) + len(state.Recordings)
	if n == 0 {
		return material.Body2(p.th, "No schedules or recordings yet").Layout(g)
	}
	return material.List(p.th, &p.list).Layout(g, n, func(g C, i int) D {
		var text string
		var action layout.FlexChild
		if i < len(state.Schedules) {
			r := state.Schedules[i]
			text = r.Label + "   " + r.Date + "   " + r.StartTime
			action = p.button(r.ID, "Cancel", func() { s.check(s.change("unschedule", r.ID)) })
		} else {
			r := state.Recordings[i-len(state.Schedules)]
			text = r.Label + "   " + r.Status + "   " + clock(frames(r.DurationSeconds))
			action = layout.Rigid(layout.Spacer{}.Layout)
			if r.Playable {
				action = p.button(r.ID, "Listen", func() { s.check(s.play(r.ID)) })
			} else if r.Status == "recording" {
				action = p.button(r.ID, "Stop", func() { s.check(s.change("stop", r.ID)) })
			}
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(g, layout.Flexed(1, material.Body1(p.th, text).Layout), action)
	})
}
