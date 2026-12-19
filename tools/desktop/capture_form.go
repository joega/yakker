//go:build gio

package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget/material"
	"github.com/joega/yakker/internal/recording"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

// The player button stops only the capture it displayed. If that capture
// ended in the meantime, never turn a Stop click into a new recording.
func (p *panel) recordNow() {
	for _, r := range p.snapshot.Recordings {
		if r.StationID == p.r.current.ID && r.Status == "recording" {
			p.check(p.change("stop", r.ID))
			return
		}
	}
	p.openCapture()
}

func (p *panel) openCapture() {
	if !p.expanded {
		p.expandForEditor()
	}
	if p.rule != nil || p.cut != nil || p.settings != nil {
		p.status = "Finish the open editor before starting a recording."
		return
	}
	p.recordDetail = ""
	n := p.recordMinutes
	if n < 1 || n > 720 {
		n = 60
	}
	// Reuse the schedule's station picker so browsing never retunes playback.
	p.rule = &scheduleForm{manual: true, generation: p.generation, station: p.r.current, label: input(p.r.current.Name), minutes: input(strconv.Itoa(n))}
	p.status = ""
}

func (f *scheduleForm) durationMinutes() (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(f.minutes.Text()))
	if err != nil || n < 1 || n > 720 {
		return 0, errors.New("enter a duration from 1 to 720 whole minutes")
	}
	return n, nil
}

func (p *panel) startCapture() error {
	f := p.rule
	minutes, err := f.durationMinutes()
	if err != nil {
		return err
	}
	r, err := p.r.station(f.station.ID)
	if err != nil {
		return err
	}
	if title := strings.TrimSpace(f.label.Text()); title != "" {
		r.Label = title
	}
	if err := p.refresh(); err != nil {
		return err
	}
	q := recording.Request{Action: "startRecording", Schedule: &r, Minutes: minutes, Revision: p.snapshot.Revision}
	if f.retroSeconds != 0 || f.retroMark != 0 {
		if !p.canIncludeRewind(f) {
			return errors.New("Rewind changed · Choose Now or reopen Record")
		}
		_, err = p.startRetro(q, f.retroSeconds, f.retroMark)
	} else {
		_, err = p.r.backend.Request(q)
	}
	if err != nil {
		return err
	}
	// Once accepted, a failed status refresh must not invite a second submit.
	p.rule = nil
	p.switchTab("Recordings")
	return p.refresh()
}

// The same station card identifies the source for immediate and scheduled
// recordings. It never reads the player station, which may be different.
func (p *panel) captureStation(g C, y, h int, id, name, subtitle string) {
	w := width(g)
	box(g, 26, y, w-52, h, 12, blend(p.bg, p.accent, 8))
	p.listArt(g, id, 38, y+(h-44)/2, 44)
	p.label(g, 95, y+h/2-24, w-133, 25, 17, p.fg, true, name)
	p.label(g, 95, y+h/2+1, w-133, 22, 13, p.sub, false, subtitle)
}

func (p *panel) captureAction(g C, id, caption string, x, y, w int, icon []byte, fn func()) {
	p.hit(g, id, caption, x, y, w, 38, 10, fn, func(g C) {
		c := p.accent
		if p.buttons[id].Pressed() {
			c = blend(c, p.bg, 20)
		} else if p.buttons[id].Hovered() {
			c = blend(c, p.fg, 14)
		}
		// Leave a gap between the filled button and the keyboard focus ring.
		inset := 0
		if g.Focused(p.buttons[id]) {
			inset = 4
			box(g, 0, 0, w, 38, 10, p.bg)
		}
		box(g, inset, inset, w-2*inset, 38-2*inset, 10-inset, c)
		fg := on(c)
		p.fonts.check(p.th, caption)
		label := material.Label(p.th, 14, caption)
		label.Font.Weight, label.Color, label.MaxLines = font.Bold, fg, 1
		layout.Center.Layout(g, func(g C) D {
			return (layout.Flex{Alignment: layout.Middle}).Layout(g,
				layout.Rigid(func(g C) D {
					p.icon(g, 0, 0, 18, fg, icon)
					return layout.Spacer{Width: 24, Height: 18}.Layout(g)
				}),
				layout.Rigid(label.Layout))
		})
	})
}

func (p *panel) captureEditor(g C) {
	f, w := p.rule, width(g)
	p.label(g, 26, 15, w-150, 36, 22, p.fg, true, "Record now")
	p.chip(g, "cancelCapture", "Cancel", w-112, 18, 86, false, func() { p.rule = nil; p.status = "" })
	p.captureStation(g, 67, 76, f.station.ID, f.station.Name, "Choose a station on the left without changing playback.")
	p.label(g, 26, 164, w-52, 24, 14, p.fg, true, "Show title")
	p.field(g, &f.label, 26, 191, w-52, f.station.Name)
	p.label(g, 26, 251, 260, 24, 14, p.fg, true, "Duration")
	p.label(g, 298, 251, w-324, 24, 13, p.sub, false, "Custom minutes (1–720)")
	n, err := f.durationMinutes()
	for i, preset := range []int{15, 30, 60} {
		p.chip(g, "capture"+strconv.Itoa(preset), fmt.Sprintf("%d min", preset), 26+i*89, 282, 81, n == preset, func() {
			f.minutes.SetText(strconv.Itoa(preset))
			p.status = ""
		})
	}
	p.field(g, &f.minutes, 298, 280, w-324, "Minutes")
	summary := 340
	if p.canIncludeRewind(f) || f.retroSeconds != 0 || f.retroMark != 0 {
		p.captureRewind(g, f)
		summary = 409
	}
	box(g, 26, summary, w-52, 64, 11, p.surface)
	split := w/2 + 12
	box(g, split, summary+12, 1, 40, 0, p.line)
	p.label(g, 40, summary+5, split-54, 23, 13, p.sub, false, "Estimated finish")
	end := "—"
	if err == nil {
		end = time.Now().Add(time.Duration(n) * time.Minute).Format("Mon Jan 2, 15:04 MST")
	}
	p.label(g, 40, summary+28, split-54, 27, 15, p.accent, true, end)
	p.label(g, split+16, summary+5, w-split-56, 23, 13, p.sub, false, "Recording slots")
	used, total := p.snapshot.ActiveCount, p.snapshot.Settings.Concurrency
	color := p.fg
	if total > 0 && used >= total {
		color = p.red
	}
	p.label(g, split+16, summary+28, w-split-56, 27, 15, color, true, fmt.Sprintf("%d of %d in use", used, total))
	message := p.status
	if err != nil {
		message = err.Error()
	}
	p.label(g, 26, summary+72, w-52, 26, 13, p.red, false, message)
	p.captureAction(g, "startCapture", "Start recording", 26, summary+116, 166, icons.AVFiberManualRecord, func() {
		// Duration errors are shown inline as the draft changes. Do not
		// persist one as a backend error once the user fixes the field.
		if _, err := f.durationMinutes(); err == nil {
			p.check(p.startCapture())
		}
	})
}

func (p *panel) canIncludeRewind(f *scheduleForm) bool {
	return p.active() && !p.liveOnly && p.head().ID == "" && f.generation == p.generation && f.station.ID == p.r.current.ID
}

// The requested duration starts now. History is additional audio and can
// never silently fall back to a normal recording after a retune or expiry.
func (p *panel) captureRewind(g C, f *scheduleForm) {
	ok := p.canIncludeRewind(f)
	hint := "Rewind changed · Select Now to continue"
	var marks []liveMark
	if ok {
		end, _, _ := p.stats()
		available := p.available(end)
		marks = p.liveMarks()
		hint = "Include rewind · " + clock(available) + " available"
		if f.retroMark != 0 {
			hint = "Bookmark expired · Choose another start"
			for _, m := range marks {
				if m.ID == f.retroMark {
					hint = "From bookmark · " + clock(max(0, end-m.Frame)) + " ago"
					if m.Name != "" {
						hint += " · " + m.Name
					}
					break
				}
			}
		} else if f.retroSeconds != 0 {
			if f.retroSeconds > 0 {
				available = min(available, f.retroSeconds*sampleRate)
			}
			hint = "Include rewind · Adds " + clock(available) + " before the recording"
		}
	}
	p.label(g, 26, 325, width(g)-52, 24, 13, p.sub, true, hint)
	for i, d := range []int64{0, 300, 600, 900, -1} {
		if !ok && d != 0 {
			break
		}
		label := [...]string{"Now", "5 min", "10 min", "15 min", "All"}[i]
		p.chip(g, fmt.Sprint("retro", d), label, 26+77*i, 355, 70, f.retroSeconds == d && f.retroMark == 0, func() {
			f.retroSeconds, f.retroMark = d, 0
			p.status = ""
		})
	}
	if len(marks) > 0 {
		next := marks[len(marks)-1].ID
		for i, m := range marks {
			if m.ID == f.retroMark && i > 0 {
				next = marks[i-1].ID
				break
			}
		}
		label := "Bookmark"
		if f.retroMark != 0 && len(marks) > 1 {
			label = "Next mark"
		}
		p.chip(g, "retroMark", label, 411, 355, width(g)-437, f.retroMark != 0, func() {
			f.retroSeconds, f.retroMark = 0, next
			p.status = ""
		})
	}
}
