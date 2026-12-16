//go:build gio

package main

import (
	"fmt"
	"github.com/joega/yakker/internal/recording"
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
	if p.tab == "" {
		p.tab = "Recordings"
	}
	x := 20
	for _, tab := range []string{"Recordings", "Bookmarks", "Schedule"} {
		p.chip(g, "tab"+tab, tab, x, y+8, 108, p.tab == tab, func() { p.switchTab(tab) })
		x += 112
	}
	y += 54
	if p.tab == "Bookmarks" {
		p.bookmarks(g, y)
		return
	}
	if p.tab == "Recordings" {
		p.recordings(g, y)
		return
	}
	state := p.snapshot
	{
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

	}

	var rows []entry
	for _, r := range state.Schedules {
		rows = append(rows, entry{r.ID, r.Label, r.Date + "   " + r.StartTime + " – " + r.EndTime, r.StationID, []option{{"Cancel", func() { p.check(p.change("unschedule", r.ID)) }}}})
	}
	p.rows(g, y, rows, "No scheduled recordings.")
}

type option struct {
	label string
	run   func()
}
type entry struct {
	id, title, detail, station string
	actions                    []option
}

func (p *panel) switchTab(tab string) {
	p.tab = tab
	p.confirm = ""
	p.parts = ""
	p.filter.SetText("")
	p.list.Position = layout.Position{}
}
func (p *panel) chip(g C, id, label string, x, y, w int, selected bool, fn func()) {
	p.hit(g, id, label, x, y, w, 34, 9, fn, func(g C) {
		c := p.sub
		if selected {
			c = p.accent
			box(g, 0, 0, w, 34, 9, blend(p.bg, p.accent, 14))
		} else if !p.buttons[id].Hovered() {
			box(g, 0, 0, w, 34, 9, p.surface)
		}
		l := material.Label(p.th, 13, label)
		l.Color = c
		l.MaxLines = 1
		layout.Center.Layout(g, l.Layout)
	})
}
func (p *panel) rows(g C, y int, entries []entry, empty string) {
	if len(entries) == 0 {
		p.label(g, 26, y, width(g)-52, 38, 14, p.sub, false, empty)
		return
	}
	at(g, 22, y, width(g)-39, height(g)-y-6, func(g C) {
		material.List(p.th, &p.list).Layout(g, len(entries), func(g C, i int) D {
			r := entries[i]
			x := width(g) - 10
			for j := len(r.actions) - 1; j >= 0; j-- {
				a := r.actions[j]
				x -= 75
				p.chip(g, r.id+fmt.Sprint(j), a.label, x, 10, 70, j == 0, a.run)
			}
			left := 4
			if r.station != "" {
				p.art(g, r.station, 4, 8, 38)
				left = 53
			}
			p.label(g, left, 4, x-left-6, 23, 14, p.fg, true, r.title)
			p.label(g, left, 27, x-left-6, 20, 12, p.sub, false, r.detail)
			return D{Size: image.Pt(g.Constraints.Max.X, px(g, 56))}
		})
	})
}
func (p *panel) destructive(id, name string, run func()) option {
	if p.confirm == id {
		return option{"Confirm", func() { p.confirm = ""; run() }}
	}
	return option{name, func() { p.confirm = id }}
}
func (p *panel) stopAudio() {
	if p.halt != nil {
		p.halt()
		p.halt = nil
		p.p = nil
	}
	p.check(p.l.stop())
	p.sleepUntil = time.Time{}
}
func (p *panel) bookmarks(g C, y int) {
	h := p.l.deck.Head()
	if h.ID != "" && !p.l.clip {
		p.field(g, &p.markName, 24, y, width(g)-174, "Name this position")
		p.chip(g, "addMark", "Mark "+clock(h.Frame), width(g)-141, y+2, 117, true, func() {
			name := strings.TrimSpace(p.markName.Text())
			if name == "" {
				name = clock(h.Frame)
			}
			m := recording.Bookmark{Name: name, Position: seconds(h.Frame)}
			_, err := p.r.backend.Request(recording.Request{Action: "addBookmark", ID: h.ID, Bookmark: &m})
			if err == nil {
				p.markName.SetText("")
				err = p.refresh()
			}
			p.check(err)
		})
		y += 46
	}
	var rows []entry
	for _, r := range p.snapshot.Recordings {
		for _, m := range r.Bookmarks {
			rows = append(rows, entry{m.ID, m.Name, clock(frames(m.Position)) + "   ·   " + r.Label, r.StationID, []option{
				{"Jump", func() { p.check(p.openSaved(func() error { return p.l.jump(r.ID, m.Position) })) }},
				p.destructive(m.ID, "Remove", func() { p.check(p.libraryAction("unmark", m.ID)) }),
			}})
		}
	}
	p.rows(g, y, rows, "Play a recording to save your first bookmark.")
}
func (p *panel) libraryAction(args ...string) error {
	_, err := p.l.command(args)
	if err != nil {
		return err
	}
	return p.refresh()
}
func (p *panel) openSaved(load func() error) error {
	if err := load(); err != nil {
		return err
	}
	return p.session.start(false)
}
func (p *panel) filterRows(g C, y int, hint string) string {
	p.field(g, &p.filter, 24, y, width(g)-48, hint)
	return strings.ToLower(strings.TrimSpace(p.filter.Text()))
}
func (p *panel) recordings(g C, y int) {
	q := p.filterRows(g, y, "Search recordings by show or station")
	groups := map[string][]recording.Recording{}
	var order []string
	for _, r := range p.snapshot.Recordings {
		key := r.ShowID
		if key == "" {
			key = r.ID
		}
		if groups[key] == nil {
			order = append(order, key)
		}
		groups[key] = append(groups[key], r)
	}
	var rows []entry
	for _, key := range order {
		parts := groups[key]
		sortParts(parts)
		first := parts[0]
		if !strings.Contains(strings.ToLower(first.Label+" "+first.StationName), q) {
			continue
		}
		if len(parts) > 1 {
			actions := []option{{"Parts", func() {
				if p.parts == key {
					p.parts = ""
				} else {
					p.parts = key
				}
			}}}
			for _, part := range parts {
				if part.Playable {
					actions = append([]option{{"Resume", func() { p.check(p.play(key)) }}}, actions...)
					break
				}
			}
			rows = append(rows, entry{key, first.Label, fmt.Sprintf("%d parts   ·   %s", len(parts), first.StationName), first.StationID, actions})
			if p.parts != key {
				continue
			}
		}
		for i, r := range parts {
			name := r.Label
			if len(parts) > 1 {
				name = fmt.Sprintf("Part %d   ·   %s", i+1, name)
			}
			meta := r.Status + "   ·   " + clock(frames(r.DurationSeconds))
			if start, err := time.Parse(time.RFC3339Nano, r.StartedAt); err == nil {
				if r.Status == "recording" {
					meta = "Recording   ·   " + clock(frames(max(0, time.Since(start).Seconds())))
				}
				meta = start.Local().Format("Jan 2  15:04") + "   ·   " + meta
			}
			if r.Reason != "" {
				meta += "   ·   " + r.Reason
			}
			var actions []option
			if r.Status == "recording" {
				actions = append(actions, option{"Stop", func() { p.check(p.change("stop", r.ID)) }})
			} else {
				if r.Playable {
					caption := "Listen"
					if r.ResumePosition > 0 {
						caption = "Resume"
					}
					actions = append(actions, option{caption, func() { p.check(p.play(r.ID)) }}, option{"Restart", func() { p.check(p.openSaved(func() error { return p.l.play(r.ID, true, false) })) }})
				}
				if p.l.deck.Head().ID != r.ID {
					actions = append(actions, p.destructive(r.ID, "Delete", func() { p.check(p.change("delete-recording", r.ID, "confirm")) }))
				}
			}
			rows = append(rows, entry{r.ID, name, meta, r.StationID, actions})
		}
	}
	p.rows(g, y+47, rows, "No matching recordings. Record a station or schedule a show.")
}
