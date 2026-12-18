//go:build gio

package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/joega/yakker/internal/recording"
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
	p.rule = &scheduleForm{manual: true, station: p.r.current, label: input(p.r.current.Name), minutes: input(strconv.Itoa(n))}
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
	_, err = p.r.backend.Request(recording.Request{Action: "startRecording", Schedule: &r, Minutes: minutes, Revision: p.snapshot.Revision})
	if err != nil {
		return err
	}
	// Once accepted, a failed status refresh must not invite a second submit.
	p.rule = nil
	p.switchTab("Recordings")
	return p.refresh()
}

func (p *panel) captureEditor(g C) {
	f, w := p.rule, width(g)
	p.label(g, 26, 15, w-150, 36, 22, p.fg, true, "Record now")
	p.chip(g, "cancelCapture", "Cancel", w-112, 18, 86, false, func() { p.rule = nil; p.status = "" })
	p.label(g, 26, 64, w-52, 24, 14, p.sub, false, "Choose a station on the left. Your listening position stays the same.")
	p.listArt(g, f.station.ID, 26, 99, 44)
	p.label(g, 84, 99, w-110, 44, 18, p.fg, true, f.station.Name)
	p.label(g, 26, 164, w-52, 24, 14, p.sub, false, "Show title")
	p.field(g, &f.label, 26, 191, w-52, "Show title")
	p.label(g, 26, 251, w-52, 24, 14, p.sub, false, "Record for (1–720 minutes)")
	n, err := f.durationMinutes()
	for i, preset := range []int{15, 30, 60} {
		p.chip(g, "capture"+strconv.Itoa(preset), fmt.Sprintf("%d min", preset), 26+i*89, 282, 81, n == preset, func() {
			f.minutes.SetText(strconv.Itoa(preset))
			p.status = ""
		})
	}
	p.field(g, &f.minutes, 298, 280, w-324, "Minutes")
	if err == nil {
		end := time.Now().Add(time.Duration(n) * time.Minute)
		p.label(g, 26, 337, w-52, 26, 14, p.accent, true, "Ends about "+end.Format("Mon Jan 2, 15:04 MST"))
	}
	p.label(g, 26, 370, w-52, 26, 14, p.sub, false, fmt.Sprintf("%d of %d recording slots in use", p.snapshot.ActiveCount, p.snapshot.Settings.Concurrency))
	p.label(g, 26, 408, w-52, 26, 13, p.red, false, p.status)
	p.chip(g, "startCapture", "Start recording", 26, 456, 160, true, func() { p.check(p.startCapture()) })
}
