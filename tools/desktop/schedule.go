//go:build gio

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/widget"
	"github.com/joega/yakker/internal/recording"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

type scheduleForm struct {
	generation                                 uint64
	retroSeconds, retroMark                    int64
	manual                                     bool
	minutes                                    widget.Editor
	station                                    station
	id                                         string
	weekly, enabled                            bool
	days                                       [7]bool
	label, date, start, end, zone, early, late widget.Editor
	reviewed                                   string
	summary, warning                           string
	revision                                   int64
}

func input(s string) widget.Editor {
	var e widget.Editor
	e.SingleLine = true
	e.SetText(s)
	return e
}
func (p *panel) editRule(r recording.Schedule) {
	if r.ID == "" {
		r, _ = p.r.station(".")
		r.Date = time.Now().AddDate(0, 0, 1).Format(time.DateOnly)
		r.Kind = "once"
		r.Timezone = p.snapshot.LocalTimezone
		r.StartTime, r.EndTime = "09:00", "10:00"
		r.PreRollSeconds, r.PostRollSeconds = 30, 60
	}
	f := &scheduleForm{revision: p.snapshot.Revision, station: station{r.StationID, r.StationName, r.StreamURL}, id: r.ID, weekly: r.Kind != "once", enabled: r.Enabled,
		label: input(r.Label), date: input(r.Date), start: input(r.StartTime), end: input(r.EndTime), zone: input(r.Timezone), early: input(strconv.Itoa(r.PreRollSeconds)), late: input(strconv.Itoa(r.PostRollSeconds))}
	for _, day := range r.Weekdays {
		if day >= 0 && day < 7 {
			f.days[day] = true
		}
	}
	p.rule = f
	p.status = ""
}
func (f *scheduleForm) draft() (recording.Schedule, error) {
	r := recording.Schedule{ID: f.id, StationID: f.station.ID, StationName: f.station.Name, StreamURL: f.station.StreamURL, Label: strings.TrimSpace(f.label.Text()), Enabled: f.enabled, StartTime: f.start.Text(), EndTime: f.end.Text(), Timezone: strings.TrimSpace(f.zone.Text())}
	if r.Label == "" {
		r.Label = r.StationName
	}
	if r.Timezone == "" {
		return r, errors.New("enter an IANA time zone")
	}
	var e1, e2 error
	r.PreRollSeconds, e1 = strconv.Atoi(f.early.Text())
	r.PostRollSeconds, e2 = strconv.Atoi(f.late.Text())
	if e1 != nil || e2 != nil {
		return r, errors.New("padding must be whole seconds")
	}
	if f.weekly {
		r.Kind = "weekly"
		for day, on := range f.days {
			if on {
				r.Weekdays = append(r.Weekdays, day)
			}
		}
	} else {
		r.Kind = "once"
		r.Date = f.date.Text()
	}
	return r, nil
}
func signature(r recording.Schedule) string { b, _ := json.Marshal(r); return string(b) }
func (p *panel) reviewRule() error {
	f := p.rule
	r, err := f.draft()
	if err != nil {
		return err
	}
	next, err := recording.PreviewSchedule(r, time.Now())
	if err != nil {
		return err
	}
	if r.Enabled && next.NextCaptureEnd == "" {
		return errors.New("no upcoming capture for this schedule")
	}
	if f.reviewed == signature(r) {
		_, err = p.r.backend.Request(recording.Request{Action: "upsertSchedule", Schedule: &r, Revision: f.revision})
		f.reviewed = ""
		if err != nil {
			return err
		}
		p.rule = nil
		return p.refresh()
	}
	if err = p.refresh(); err != nil {
		return err
	}
	if f.id != "" {
		if !slices.ContainsFunc(p.snapshot.Schedules, func(current recording.Schedule) bool { return current.ID == f.id }) {
			return errors.New("schedule was deleted. Cancel this edit")
		}
		if f.revision != p.snapshot.Revision {
			return errors.New("recordings changed. Cancel and reopen the schedule to review it")
		}
	}
	reply, err := p.r.backend.Request(recording.Request{Action: "schedulePreflight", Schedule: &r})
	if err != nil {
		return err
	}
	f.summary = "Paused"
	f.warning = ""
	if next.NextCaptureStart != "" {
		a, _ := time.Parse(time.RFC3339, next.NextCaptureStart)
		b, _ := time.Parse(time.RFC3339, next.NextCaptureEnd)
		f.summary = a.Format("Mon Jan 2, 15:04:05") + " – " + b.Format("Mon 15:04:05")
	}
	if c := reply.Preflight; c != nil {
		f.summary += fmt.Sprintf("    ·    %.1f MiB estimated", float64(c.EstimatedBytes)/(1<<20))
		if c.Conflict != nil {
			f.warning = "Overlapping captures at " + c.Conflict.At
		}
		if !c.DiskChecked {
			f.warning += "  Disk check unavailable"
		}
		if c.LibraryBytes < c.EstimatedBytes || c.DiskChecked && c.DiskBytes < c.EstimatedBytes {
			f.warning += "  Insufficient free space"
		}
	}
	f.revision = p.snapshot.Revision
	f.reviewed = signature(r)
	return nil
}

// Weekday positions match time.Weekday and the recorder wire format. The
// editor presents Monday first, keeping Sunday at index zero in stored rules.
var repeatPresets = [...]struct {
	label string
	days  [7]bool
}{
	{"Weekdays", [7]bool{false, true, true, true, true, true, false}},
	{"Weekends", [7]bool{true, false, false, false, false, false, true}},
	{"Daily", [7]bool{true, true, true, true, true, true, true}},
}

func (p *panel) recurrence(g C) {
	f, w := p.rule, width(g)
	p.chip(g, "once", "Once", 26, 205, 80, !f.weekly, func() { f.weekly = false })
	p.chip(g, "weekly", "Weekly", 112, 205, 88, f.weekly, func() { f.weekly = true })
	if !f.weekly {
		p.icon(g, 28, 259, 20, p.sub, icons.ActionDateRange)
		p.label(g, 58, 250, 156, 38, 13, p.sub, false, "Date (YYYY-MM-DD)")
		p.field(g, &f.date, 216, 250, w-242, "YYYY-MM-DD")
		return
	}
	for i, preset := range repeatPresets {
		p.chip(g, "repeat"+preset.label, preset.label, w-284+i*88, 205, 82, f.days == preset.days, func() {
			f.days = preset.days
			p.status = ""
		})
	}
	for i := range 7 {
		d := (i + 1) % 7
		x := 26 + i*(w-46)/7
		span := 26 + (i+1)*(w-46)/7 - x - 6
		p.chip(g, "day"+strconv.Itoa(d), time.Weekday(d).String()[:3], x, 252, span, f.days[d], func() {
			f.days[d] = !f.days[d]
			p.status = ""
		})
	}
}

func (p *panel) scheduleEditor(g C) {
	if p.rule.manual {
		p.captureEditor(g)
		return
	}
	f, w := p.rule, width(g)
	title := "New schedule"
	if f.id != "" {
		title = "Edit schedule"
	}
	p.label(g, 26, 15, w-150, 36, 22, p.fg, true, title)
	p.chip(g, "closeRule", "Cancel", w-112, 18, 86, false, func() { p.rule = nil; p.status = "" })
	p.captureStation(g, 60, 60, f.station.ID, f.station.Name, "Choose a station on the left without changing playback.")
	p.label(g, 26, 128, w-170, 22, 13, p.sub, false, "Show title")
	p.field(g, &f.label, 26, 152, w-166, "Show title")
	state := "Paused"
	if f.enabled {
		state = "Enabled"
	}
	p.chip(g, "enabled", state, w-128, 154, 102, f.enabled, func() { f.enabled = !f.enabled })
	p.recurrence(g)
	for _, field := range []struct {
		name       string
		e          *widget.Editor
		x, y, span int
	}{
		{"Start", &f.start, 26, 298, 94}, {"End", &f.end, 132, 298, 94}, {"Time zone", &f.zone, 238, 298, w - 264},
		{"Start early (seconds)", &f.early, 26, 370, (w - 64) / 2}, {"End late (seconds)", &f.late, 38 + (w-64)/2, 370, w - 64 - (w-64)/2},
	} {
		p.label(g, field.x, field.y, field.span, 22, 13, p.sub, false, field.name)
		p.field(g, field.e, field.x, field.y+24, field.span, field.name)
	}
	r, err := f.draft()
	save, icon := "Review capture", icons.ActionEvent
	if err == nil && f.reviewed == signature(r) {
		save, icon = "Save schedule", icons.ActionDone
		box(g, 26, 446, w-52, 54, 9, blend(p.bg, p.accent, 9))
		p.label(g, 38, 449, w-76, 23, 14, p.fg, true, f.summary)
		if f.warning != "" {
			p.label(g, 38, 472, w-76, 23, 13, p.red, false, strings.TrimSpace(f.warning))
		} else {
			p.label(g, 38, 472, w-76, 23, 13, p.accent, false, "Review complete. Save to apply this schedule.")
		}
	} else {
		p.icon(g, 26, 455, 18, p.sub, icons.ActionSchedule)
		p.label(g, 54, 451, w-80, 26, 13, p.sub, false, "Earlier end times finish the next day. Padding can be 0–600 seconds.")
	}
	p.label(g, 26, 501, w-52, 28, 13, p.red, false, p.status)
	p.captureAction(g, "saveRule", save, 26, 535, 178, icon, func() { p.check(p.reviewRule()) })
}
