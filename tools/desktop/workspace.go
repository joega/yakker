//go:build gio

package main

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

func (p *panel) browser(g C) {
	w := width(g)
	p.label(g, 20, 12, 145, 32, 18, p.fg, true, "Stations")
	p.field(g, &p.search, 16, 55, w-32, "Search stations or cities")
	query := strings.ToLower(strings.TrimSpace(p.search.Text()))
	if query != p.query {
		p.query = query
		p.stations.Position = layout.Position{}
	}
	var matches []int
	for i, s := range p.r.stations {
		text := s.Name
		if a := p.ids[s.ID]; a != nil {
			text += " " + a.Subtitle
		}
		if strings.Contains(strings.ToLower(text), query) {
			matches = append(matches, i)
		}
	}
	p.label(g, w-51, 13, 40, 32, 14, p.sub, false, fmt.Sprint(len(matches)))
	if len(matches) == 0 {
		p.label(g, 20, 116, w-40, 30, 14, p.sub, false, "No matching stations")
		return
	}
	at(g, 10, 106, w-20, height(g)-112, func(g C) {
		material.List(p.th, &p.stations).Layout(g, len(matches), func(g C, j int) D {
			index := matches[j]
			st := p.r.stations[index]
			span := width(g) - 6
			p.hit(g, "station-"+st.ID, "Tune "+st.Name, 0, 0, span, 62, 10, func() { p.check(p.tune(index)) }, func(g C) {
				active := p.index == index
				textWidth := span - 73
				if active {
					box(g, 0, 0, span, 62, 10, blend(p.bg, p.accent, 15))
					p.icon(g, span-29, 21, 20, p.accent, icons.AVEqualizer)
					textWidth -= 22
				}
				p.art(g, st.ID, 10, 10, 42)
				p.label(g, 64, 9, textWidth, 22, 14, p.fg, true, st.Name)
				if a := p.ids[st.ID]; a != nil {
					p.label(g, 64, 32, textWidth, 20, 12, p.sub, false, a.Subtitle)
				}
			})
			return D{Size: image.Pt(g.Constraints.Max.X, px(g, 66))}
		})
	})
}
func (p *panel) library(g C, y int) {
	w := width(g)
	box(g, 0, y, w, 1, 0, p.line)
	for i, name := range []string{"Recordings", "Schedule"} {
		x := 26 + i*147
		selected := p.scheduling == (i == 1)
		p.hit(g, "tab"+name, name, x, y+6, 130, 40, 8, func() { p.scheduling = i == 1; p.list.Position = layout.Position{} }, func(g C) {
			c := p.sub
			symbol := icons.AVLibraryMusic
			if i == 1 {
				symbol = icons.ActionSchedule
			}
			if selected {
				c = p.accent
				box(g, 5, 38, 120, 2, 1, c)
			}
			p.icon(g, 6, 11, 18, c, symbol)
			p.label(g, 32, 0, 95, 40, 14, c, true, name)
		})
	}
	y += 55
	state := p.snapshot
	count := len(state.Recordings)
	if p.scheduling {
		p.label(g, 30, y, w-60, 22, 12, p.sub, false, "Once   ·   "+state.LocalTimezone+"   /   Date, start and end")
		y += 26
		p.field(g, &p.date, 30, y, 135, "YYYY-MM-DD")
		p.field(g, &p.startTime, 175, y, 82, "Start")
		p.field(g, &p.endTime, 267, y, 82, "End")
		p.hit(g, "add", "Add schedule", 359, y, w-389, 38, 9, func() { p.check(p.schedule(p.date.Text(), p.startTime.Text(), p.endTime.Text())) }, func(g C) {
			box(g, 0, 0, width(g), 38, 9, p.accent)
			p.label(g, (width(g)-48)/2, 0, 65, 38, 14, on(p.accent), true, "+  Add")
		})
		y += 47
		count = len(state.Schedules)
	}
	if count == 0 {
		if p.scheduling {
			p.label(g, 30, y, w-60, 32, 14, p.sub, false, "No scheduled recordings.")
		} else {
			top := y + max(4, (height(g)-y-82)/2)
			box(g, 30, top, w-60, 78, 12, p.surface)
			p.icon(g, 48, top+25, 28, p.sub, icons.AVLibraryMusic)
			p.label(g, 94, top+13, w-132, 24, 15, p.fg, true, "No recordings yet")
			p.label(g, 94, top+40, w-132, 22, 13, p.sub, false, "Record this station now or schedule a show.")
		}
		return
	}
	at(g, 25, y, w-46, height(g)-y-5, func(g C) {
		material.List(p.th, &p.list).Layout(g, count, func(g C, i int) D {
			var name, meta, station, id, cmd string
			if p.scheduling {
				r := state.Schedules[i]
				name, meta, station, id, cmd = r.Label, r.Date+"   "+r.StartTime+" – "+r.EndTime, r.StationID, r.ID, "Cancel"
			} else {
				r := state.Recordings[i]
				name, meta, station, id = r.Label, r.Status+"   ·   "+clock(frames(r.DurationSeconds)), r.StationID, r.ID
				if start, err := time.Parse(time.RFC3339Nano, r.StartedAt); err == nil {
					if r.Status == "recording" {
						meta = "Recording   ·   " + clock(frames(max(0, time.Since(start).Seconds())))
					}
					meta = start.Local().Format("Jan 2, 2006  15:04") + "   ·   " + meta
				}
				if r.Playable {
					cmd = "Listen"
				} else if r.Status == "recording" {
					cmd = "Stop"
				}
			}
			p.art(g, station, 5, 8, 38)
			p.label(g, 56, 5, width(g)-160, 22, 14, p.fg, true, name)
			p.label(g, 56, 27, width(g)-145, 20, 12, p.sub, false, meta)
			if cmd != "" {
				p.hit(g, "library-"+id, cmd+" "+name, width(g)-85, 9, 75, 34, 8, func() {
					switch cmd {
					case "Listen":
						p.check(p.play(id))
					case "Cancel":
						p.check(p.change("unschedule", id))
					case "Stop":
						p.check(p.change("stop", id))
					}
				}, func(g C) { p.label(g, 12, 0, 63, 34, 14, p.accent, true, cmd) })
			}
			return D{Size: image.Pt(g.Constraints.Max.X, px(g, 55))}
		})
	})
}
