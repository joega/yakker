//go:build gio

package main

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget/material"
	"github.com/joega/yakker/internal/recording"
)

func (p *panel) library(g C, y int) {
	w := width(g)
	box(g, 0, y, w, 1, 0, p.line)
	if p.playbackOnly() {
		p.chip(g, "tabSettings", "Settings", 20, y+8, 108, false, p.openSettings)
		p.label(g, 20, y+58, w-40, 34, 14, p.sub, false, "Playback only · Recordings and clips are unavailable on this platform.")
		return
	}
	if p.tab == "" {
		p.tab = "Recordings"
	}
	x := 20
	for _, tab := range []string{"Recordings", "Bookmarks", "Clips", "Schedule", "Settings"} {
		p.chip(g, "tab"+tab, tab, x, y+8, (w-40)/5-4, p.tab == tab, func() {
			if tab == "Settings" {
				p.openSettings()
				return
			}
			p.switchTab(tab)
		})
		x += (w - 40) / 5
	}
	y += 54
	if p.tab == "Clips" {
		p.clips(g, y)
		return
	}
	if p.tab == "Bookmarks" {
		p.bookmarks(g, y)
		return
	}
	if p.tab == "Recordings" {
		p.recordings(g, y)
		return
	}
	p.schedules(g, y)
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
	p.locate = ""
	p.tab = tab
	p.confirm = ""
	p.parts = ""
	p.filter.SetText("")
	p.recordingStatus = 0
	p.list.Position = layout.Position{}
}
func (p *panel) chip(g C, id, label string, x, y, w int, selected bool, fn func()) {
	p.chipContent(g, id, label, x, y, w, selected, nil, fn)
}
func (p *panel) chipContent(g C, id, label string, x, y, w int, selected bool, icon []byte, fn func()) {
	p.hit(g, id, label, x, y, w, 34, 9, fn, func(g C) {
		c := p.sub
		if selected {
			c = p.accent
			box(g, 0, 0, w, 34, 9, blend(p.bg, p.accent, 14))
		} else if !p.buttons[id].Hovered() {
			box(g, 0, 0, w, 34, 9, p.surface)
		}
		if icon != nil {
			p.icon(g, (w-16)/2, 9, 16, c, icon)
			return
		}
		p.fonts.check(p.th, label)
		l := material.Label(p.th, 13, label)
		l.Color = c
		l.MaxLines = 1
		layout.Center.Layout(g, l.Layout)
	})
}
func (p *panel) rows(g C, y int, entries []entry, empty string) {
	p.lazyRows(g, y, len(entries), empty, func(i int) entry { return entries[i] })
}
func (p *panel) lazyRows(g C, y, count int, empty string, row func(int) entry) {
	if count == 0 {
		p.label(g, 26, y, width(g)-52, 38, 14, p.sub, false, empty)
		return
	}
	at(g, 22, y, width(g)-39, height(g)-y-6, func(g C) {
		material.List(p.th, &p.list).Layout(g, count, func(g C, i int) D {
			r := row(i)
			x := width(g) - 10
			for j := len(r.actions) - 1; j >= 0; j-- {
				a := r.actions[j]
				x -= 75
				p.chip(g, r.id+fmt.Sprint(j), a.label, x, 10, 70, j == 0, a.run)
			}
			left := 4
			if r.station != "" {
				p.listArt(g, r.station, 4, 8, 38)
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
	p.closeCut()
	if p.remote != nil {
		p.check(p.control("stop"))
		return
	}
	if p.halt != nil {
		p.halt()
		p.halt = nil
		p.p = nil
	}
	p.check(p.l.stop())
	p.setTimer(0)
}
func (p *panel) bookmarks(g C, y int) {
	h := p.head()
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
				{"Jump", func() { p.check(p.jumpSaved(r.ID, m.Position)) }},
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

// Snapshot rows are immutable. Keep singletons as subslices and copy only
// multipart groups before sorting them in playback order.
type recordingGroup struct {
	key   string
	parts []recording.Recording
}
type recordingRow struct{ group, part int }
type recordingIndex struct {
	snapshot                *recording.Snapshot
	groups                  []recordingGroup
	query, expanded, status string
	rows                    []recordingRow
}

func (idx *recordingIndex) filter(snapshot *recording.Snapshot, q, expanded, status string) {
	if idx.snapshot != snapshot {
		*idx = recordingIndex{snapshot: snapshot, groups: make([]recordingGroup, 0, len(snapshot.Recordings))}
		lookup := make(map[string]int, len(snapshot.Recordings))
		for i, r := range snapshot.Recordings {
			key := r.ShowID
			if key == "" {
				key = r.ID
			}
			if j, ok := lookup[key]; ok {
				g := &idx.groups[j]
				g.parts = append(g.parts, r)
			} else {
				lookup[key] = len(idx.groups)
				idx.groups = append(idx.groups, recordingGroup{key, snapshot.Recordings[i : i+1 : i+1]})
			}
		}
		for _, g := range idx.groups {
			if len(g.parts) > 1 {
				sortParts(g.parts)
			}
		}
		idx.rows = make([]recordingRow, 0, len(idx.groups))
	} else if idx.query == q && idx.expanded == expanded && idx.status == status {
		return
	}
	idx.query, idx.expanded, idx.status = q, expanded, status
	idx.rows = idx.rows[:0]
	for j, g := range idx.groups {
		first := g.parts[0]
		if q != "" && !strings.Contains(strings.ToLower(first.Label+" "+first.StationName), q) {
			continue
		}
		// Keep the whole show when any recovered part matches. Filtering
		// individual parts would hide gaps and renumber the remaining rows.
		if status != "" && !slices.ContainsFunc(g.parts, func(r recording.Recording) bool { return r.Status == status }) {
			continue
		}
		if len(g.parts) > 1 {
			idx.rows = append(idx.rows, recordingRow{j, -1})
			if expanded != g.key {
				continue
			}
		}
		for i := range g.parts {
			idx.rows = append(idx.rows, recordingRow{j, i})
		}
	}
}
func (p *panel) recordings(g C, y int) {
	statuses := [...]struct{ value, label string }{
		{"", "All statuses"}, {"recording", "Recording"}, {"complete", "Saved"}, {"partial", "Partial"}, {"error", "Failed"}, {"missing", "Missing"}, {"missed", "Missed"},
	}
	status := statuses[p.recordingStatus]
	p.field(g, &p.filter, 24, y, width(g)-302, "Show or station")
	p.chip(g, "filterStatus", status.label+"  ›", width(g)-268, y+2, 121, p.recordingStatus != 0, func() {
		p.recordingStatus = (p.recordingStatus + 1) % len(statuses)
		p.list.Position = layout.Position{}
		p.parts = ""
	})
	p.chip(g, "manualCapture", "Record now…", width(g)-137, y+2, 113, true, p.openCapture)
	q := strings.ToLower(strings.TrimSpace(p.filter.Text()))
	idx := &p.libraryRows
	idx.filter(p.snapshot, q, p.parts, status.value)
	p.lazyRows(g, y+47, len(idx.rows), "No matching recordings. Record a station or schedule a show.", func(n int) entry {
		row := idx.rows[n]
		group := idx.groups[row.group]
		key, parts, i := group.key, group.parts, row.part
		if i < 0 {
			first := parts[0]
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
			return entry{key, first.Label, fmt.Sprintf("%d parts   ·   %s", len(parts), first.StationName), first.StationID, actions}
		}
		r := parts[i]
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
		if gap := captureGap(parts, i); gap != "" {
			meta = gap + "   ·   " + meta
		}
		var actions []option
		if r.Status == "recording" {
			actions = append(actions, option{"Stop", func() { p.check(p.change("stop", r.ID)) }})
		} else if r.Playable {
			caption := "Listen"
			if r.ResumePosition > 0 {
				caption = "Resume"
			}
			actions = append(actions, option{caption, func() { p.check(p.play(r.ID)) }})
		}
		actions = append(actions, option{"Details", func() {
			p.recordDetail = r.ID
			p.confirm, p.status = "", ""
		}})
		return entry{r.ID, name, meta, r.StationID, actions}
	})
}

func (p *panel) jumpSaved(id string, pos float64) error {
	if p.remote != nil {
		return p.control("jump", id, fmt.Sprint(pos))
	}
	return p.openSaved(func() error { return p.l.jump(id, pos) })
}
func (p *panel) restartSaved(id string, clip bool) error {
	if p.remote != nil {
		return p.control("restart", id, fmt.Sprint(clip))
	}
	return p.openSaved(func() error { return p.l.play(id, true, clip) })
}
