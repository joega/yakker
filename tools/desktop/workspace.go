//go:build gio

package main

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget/material"
	"github.com/joega/yakker/internal/recording"
	"golang.org/x/exp/shiny/materialdesign/icons"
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
	box(g, 24, y+46, w-48, 1, 0, p.line)
	x := 24
	for i, tab := range []string{"Recordings", "Clips", "Bookmarks", "Schedule"} {
		// Text tabs keep the primary action distinct from navigation.
		span := [...]int{79, 36, 79, 65}[i]
		p.hit(g, "tab"+tab, tab, x-6, y+5, span+12, 38, 7, func() {
			p.switchTab(tab)
		}, func(g C) {
			color := p.sub
			if p.tab == tab {
				color = p.accent
			}
			p.label(g, 6, 0, span, 38, 14, color, true, tab)
		})
		if p.tab == tab {
			box(g, x, y+44, span, 3, 1, p.accent)
		}
		x += span + min(20, max(15, (w-548)/5))
	}
	if p.tab == "Recordings" {
		p.recordingTools(g, y, x)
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
	live                       *liveMark
	id, title, detail, station string
	actions                    []option
	recording, active          bool
	progress                   float64
}

func (p *panel) switchTab(tab string) {
	p.locate = ""
	p.tab = tab
	p.renameMark = 0
	p.confirm = ""
	p.parts = ""
	p.filter.SetText("")
	p.recordingStatus = 0
	p.librarySearch = false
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
func (p *panel) lazyRows(g C, y, count int, empty string, row func(int) entry) {
	if count == 0 {
		p.label(g, 26, y, width(g)-52, 38, 14, p.sub, false, empty)
		return
	}
	at(g, 22, y, width(g)-39, height(g)-y-6, func(g C) {
		material.List(p.th, &p.list).Layout(g, count, func(g C, i int) D {
			r := row(i)
			if r.live != nil {
				return p.liveBookmarkLine(g, *r.live, r.id)
			}
			if r.recording {
				return p.recordingLine(g, r)
			}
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

// Keep click targets stable across list reordering, and release the buttons
// when a temporary bookmark leaves the rolling history.
func (p *panel) syncLiveRows(marks []liveMark) {
	if slices.Equal(p.liveRows, marks) {
		return
	}
	for _, old := range p.liveRows {
		if !slices.ContainsFunc(marks, func(m liveMark) bool { return old.ID == m.ID }) {
			id := fmt.Sprintf("liveMark%d:", old.ID)
			for _, suffix := range []string{"0", "1", "2", "3", "4", "apply", "cancel"} {
				delete(p.buttons, id+suffix)
			}
			if p.renameMark == old.ID {
				p.renameMark = 0
			}
		}
	}
	p.liveRows = append(p.liveRows[:0], marks...)
}

// Each entry is the number of saved bookmarks through that recording.
// Refresh the prefix counts from the current snapshot without retaining
// old recordings or creating labels and callbacks for offscreen rows.
type bookmarkIndex []int

func (idx *bookmarkIndex) rebuild(recordings []recording.Recording) int {
	ends := (*idx)[:0]
	total := 0
	for i := range recordings {
		total += len(recordings[i].Bookmarks)
		ends = append(ends, total)
	}
	*idx = ends
	return total
}

// The first prefix containing the requested row skips empty recordings.
func (idx bookmarkIndex) at(row int) (recordingIndex, markIndex int) {
	i, _ := slices.BinarySearch(idx, row+1)
	if i > 0 {
		row -= idx[i-1]
	}
	return i, row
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
	marks := p.liveMarks()
	p.syncLiveRows(marks)
	recordings := p.snapshot.Recordings
	count := p.bookmarkEnds.rebuild(recordings)
	empty := "Play a recording to save your first bookmark."
	if h.ID == "" && p.active() && !p.liveOnly {
		empty = "Press Ctrl+B to bookmark live audio while it stays in rewind."
	}
	p.lazyRows(g, y, len(marks)+count, empty, func(n int) entry {
		if n < len(marks) {
			m := &marks[len(marks)-1-n]
			return entry{id: fmt.Sprintf("liveMark%d:", m.ID), live: m}
		}
		i, j := p.bookmarkEnds.at(n - len(marks))
		r := &recordings[i]
		m := r.Bookmarks[j]
		return entry{id: m.ID, title: m.Name, detail: clock(frames(m.Position)) + "   ·   " + r.Label, station: r.StationID, actions: []option{
			{"Jump", func() { p.check(p.jumpSaved(r.ID, m.Position)) }},
			p.destructive(m.ID, "Remove", func() { p.check(p.libraryAction("unmark", m.ID)) }),
		}}
	})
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

var recordingStatuses = [...]struct{ value, label string }{
	{"", "All statuses"}, {"recording", "Recording"}, {"complete", "Saved"}, {"partial", "Partial"}, {"error", "Failed"}, {"missing", "Missing"}, {"missed", "Missed"},
}

func (p *panel) recordingTools(g C, y, left int) {
	w := width(g)
	status := recordingStatuses[p.recordingStatus]
	label, addWidth := "New recording", 134
	if w-left < 295 {
		label, addWidth = "Record", 82
	}
	addX := w - 18 - addWidth
	p.hit(g, "manualCapture", "New recording", addX, y+5, addWidth, 38, 7, p.openCapture, func(g C) {
		p.icon(g, 4, 10, 18, p.accent, icons.ContentAdd)
		p.label(g, 25, 0, addWidth-25, 38, 14, p.accent, true, label)
	})
	color := p.sub
	if p.librarySearch {
		color = p.accent
	}
	p.symbol(g, "findRecording", "Search recordings", addX-40, y+6, 36, 19, color, icons.ActionSearch, func() {
		p.librarySearch = !p.librarySearch
		p.list.Position = layout.Position{}
		if p.librarySearch {
			g.Execute(key.FocusCmd{Tag: &p.filter})
		} else {
			p.filter.SetText("")
		}
	})
	statusWidth := min(110, addX-42-left)
	p.hit(g, "filterStatus", "Filter recordings by status: "+status.label, addX-42-statusWidth, y+6, statusWidth, 36, 7, func() {
		p.recordingStatus = (p.recordingStatus + 1) % len(recordingStatuses)
		p.list.Position = layout.Position{}
		p.parts = ""
	}, func(g C) {
		color := p.sub
		if p.recordingStatus != 0 {
			color = p.accent
		}
		if statusWidth < 100 && p.recordingStatus != 0 {
			p.label(g, 4, 0, statusWidth-4, 36, 13, color, false, status.label)
			return
		}
		p.icon(g, 5, 10, 16, color, icons.ContentFilterList)
		text := status.label
		if statusWidth < 100 && p.recordingStatus == 0 {
			text = "All"
		}
		p.label(g, 26, 0, statusWidth-26, 36, 13, color, false, text)
	})
}

// Keep only visible rows in the Gio operation list. Active captures use a
// tinted surface, while saved rows get a resume track beneath the metadata.
func (p *panel) recordingLine(g C, r entry) D {
	w := width(g) - 10
	if r.active {
		box(g, 0, 3, w, 60, 10, blend(p.bg, p.accent, 9))
	} else {
		box(g, 8, 65, w-16, 1, 0, p.line)
	}
	right := w - 6
	for i, a := range r.actions {
		id := r.id + fmt.Sprint(i)
		switch a.label {
		case "Listen", "Resume", "Stop":
			right -= 46
			p.hit(g, id, a.label+" "+r.title, right, 13, 40, 40, 10, a.run, func(g C) {
				if !p.buttons[id].Hovered() {
					box(g, 0, 0, 40, 40, 10, blend(p.bg, p.fg, 10))
				}
				data := icons.AVPlayArrow
				if r.active {
					data = icons.AVStop
				}
				p.icon(g, 9, 9, 22, p.fg, data)
			})
		default:
			right -= 65
			p.hit(g, id, a.label+" "+r.title, right, 14, 60, 38, 8, a.run, func(g C) {
				p.label(g, 8, 0, 52, 38, 13, p.sub, false, a.label)
			})
		}
	}
	p.listArt(g, r.station, 10, 12, 42)
	left := 65
	p.label(g, left, 8, right-left-6, 24, 15, p.fg, true, r.title)
	if r.active {
		box(g, left, 41, 8, 8, 4, p.red)
		left += 15
	}
	p.label(g, left, 33, right-left-6, 22, 13, p.sub, false, r.detail)
	if r.progress > 0 {
		track := min(180, right-left-8)
		box(g, left, 57, track, 3, 1, p.line)
		box(g, left, 57, max(2, int(float64(track)*r.progress)), 3, 1, p.accent)
	}
	return D{Size: image.Pt(g.Constraints.Max.X, px(g, 66))}
}

func (p *panel) emptyRecordings(g C, y int) {
	w := width(g)
	y += (height(g) - y - 108) / 2
	box(g, w/2-23, y, 46, 46, 23, blend(p.bg, p.accent, 9))
	for i, h := range [...]int{8, 15, 24, 11, 18, 8} {
		box(g, w/2-11+i*4, y+23-h/2, 2, h, 1, p.accent)
	}
	at(g, 16, y+54, w-32, 24, func(g C) {
		l := material.Label(p.th, 16, "No recordings yet")
		l.Font.Weight = font.Bold
		l.Color = p.fg
		layout.Center.Layout(g, l.Layout)
	})
	at(g, 16, y+81, w-32, 24, func(g C) {
		l := material.Label(p.th, 14, "Record a station now or schedule a show for later.")
		l.Color = p.sub
		l.MaxLines = 1
		layout.Center.Layout(g, l.Layout)
	})
}

func (p *panel) recordings(g C, y int) {
	status := recordingStatuses[p.recordingStatus]
	if p.librarySearch {
		p.field(g, &p.filter, 24, y, width(g)-48, "Search by show or station")
		y += 46
	}
	q := strings.ToLower(strings.TrimSpace(p.filter.Text()))
	idx := &p.libraryRows
	idx.filter(p.snapshot, q, p.parts, status.value)
	empty := "No matching recordings. Try a different station or filter."
	if len(p.snapshot.Recordings) == 0 && q == "" && status.value == "" {
		if height(g)-y >= 118 {
			p.emptyRecordings(g, y)
			return
		}
		empty = "Record a station now or schedule a show for later."
	}
	p.lazyRows(g, y, len(idx.rows), empty, func(n int) entry {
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
			return entry{id: key, title: first.Label, detail: fmt.Sprintf("%d parts   ·   %s", len(parts), first.StationName), station: first.StationID, actions: actions, recording: true}
		}
		r := parts[i]
		name := r.Label
		if name == "" {
			name = r.StationName
		}
		if len(parts) > 1 {
			name = fmt.Sprintf("Part %d   ·   %s", i+1, name)
		}
		state := r.Status
		for _, item := range recordingStatuses[1:] {
			if state == item.value {
				state = item.label
				break
			}
		}
		meta := state + "   ·   " + clock(frames(r.DurationSeconds))
		progress := 0.
		if r.Playable && r.ResumePosition > 0 && r.DurationSeconds > 0 {
			progress = min(1, r.ResumePosition/r.DurationSeconds)
			meta = state + "   ·   " + clock(frames(r.ResumePosition)) + " / " + clock(frames(r.DurationSeconds))
		}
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
		return entry{id: r.ID, title: name, detail: meta, station: r.StationID, actions: actions, recording: true, active: r.Status == "recording", progress: progress}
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

func (p *panel) liveBookmarkLine(g C, m liveMark, id string) D {
	w := width(g) - 12
	end, _, _ := p.stats()
	left := p.markRemaining(m)
	tint := p.sub
	if left <= 60*sampleRate {
		tint = p.red
	}
	name := m.Name
	if name == "" {
		name = "Live · " + p.r.current.Name
	}
	p.icon(g, 4, 6, 17, p.bookmarkColor(), icons.ActionBookmark)
	p.label(g, 27, 0, w-274, 28, 14, p.fg, true, name)
	p.label(g, w-240, 0, 240, 28, 12, tint, false, clock(max(0, end-m.Frame))+" behind · Expires in ~"+clock(left))
	if p.renameMark == m.ID {
		p.field(g, &p.markDraft, 4, 30, w-174, "Bookmark name")
		p.chip(g, id+"apply", "Apply", w-162, 32, 76, true, func() {
			if err := p.renameLive(m.ID, p.markDraft.Text()); err != nil {
				p.liveNotice(err.Error())
				return
			}
			p.renameMark = 0
		})
		p.chip(g, id+"cancel", "Cancel", w-80, 32, 80, false, func() { p.renameMark = 0 })
	} else {
		p.chip(g, id+"0", "Jump", 4, 32, 68, true, func() { p.runLiveAction("jumpLive", m.ID) })
		p.chip(g, id+"2", "Save clip", 79, 32, 86, false, func() { p.runLiveAction("saveMark", m.ID) })
		p.chip(g, id+"3", "Record from here", 172, 32, 136, false, func() {
			if p.rule == nil && p.cut == nil && p.settings == nil {
				p.openCapture()
				p.rule.retroMark = m.ID
			}
		})
		p.chip(g, id+"4", "Rename", 315, 32, 82, false, func() { p.renameMark = m.ID; p.markDraft = input(m.Name) })
		p.chip(g, id+"1", "Remove", 404, 32, 82, false, func() { p.runLiveAction("removeLive", m.ID) })
	}
	return D{Size: image.Pt(g.Constraints.Max.X, px(g, 78))}
}
