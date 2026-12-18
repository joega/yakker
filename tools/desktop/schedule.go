//go:build gio

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gioui.org/widget"
	"github.com/joega/yakker/internal/recording"
)

type scheduleForm struct {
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
	f := &scheduleForm{station: station{r.StationID, r.StationName, r.StreamURL}, id: r.ID, weekly: r.Kind != "once", enabled: r.Enabled,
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
		if c.LibraryBytes < c.EstimatedBytes || c.DiskChecked && c.DiskBytes < c.EstimatedBytes {
			f.warning += "  Insufficient free space"
		}
	}
	f.revision = p.snapshot.Revision
	f.reviewed = signature(r)
	return nil
}
func (p *panel) scheduleEditor(g C) {
	if p.rule.manual {
		p.captureEditor(g)
		return
	}
	f := p.rule
	w := width(g)
	title := "New schedule"
	if f.id != "" {
		title = "Edit schedule"
	}
	p.label(g, 26, 15, w-150, 36, 22, p.fg, true, title)
	p.chip(g, "closeRule", "Cancel", w-112, 18, 86, false, func() { p.rule = nil; p.status = "" })
	p.label(g, 26, 59, w-54, 28, 14, p.accent, true, f.station.Name+"    ·    Choose a station on the left")
	p.field(g, &f.label, 26, 93, w-52, "Show title")
	p.chip(g, "once", "Once", 26, 145, 84, !f.weekly, func() { f.weekly = false })
	p.chip(g, "weekly", "Weekly", 118, 145, 90, f.weekly, func() { f.weekly = true })
	state := "Paused"
	if f.enabled {
		state = "Enabled"
	}
	p.chip(g, "enabled", state, w-124, 145, 98, f.enabled, func() { f.enabled = !f.enabled })
	if f.weekly {
		span := (w - 46) / 7
		for i := range 7 {
			d := (i + 1) % 7
			p.chip(g, "day"+fmt.Sprint(d), time.Weekday(d).String()[:3], 26+i*span, 193, span-6, f.days[d], func() { f.days[d] = !f.days[d] })
		}
	} else {
		p.field(g, &f.date, 26, 193, w-52, "YYYY-MM-DD")
	}
	for _, field := range []struct {
		name       string
		e          *widget.Editor
		x, y, span int
	}{
		{"Start", &f.start, 26, 246, 94}, {"End", &f.end, 130, 246, 94}, {"Time zone", &f.zone, 234, 246, w - 260},
		{"Start early (seconds)", &f.early, 26, 319, (w - 64) / 2}, {"End late (seconds)", &f.late, 32 + (w-52)/2, 319, (w - 64) / 2},
	} {
		p.label(g, field.x, field.y, field.span, 22, 13, p.sub, false, field.name)
		p.field(g, field.e, field.x, field.y+24, field.span, field.name)
	}
	r, err := f.draft()
	save := "Review capture"
	if err == nil && f.reviewed == signature(r) {
		save = "Save schedule"
		p.label(g, 26, 394, w-52, 24, 14, p.fg, true, f.summary)
		p.label(g, 26, 420, w-52, 24, 13, p.red, false, f.warning)
	} else {
		p.label(g, 26, 394, w-52, 24, 13, p.sub, false, "Earlier end times finish the next day. Padding can be 0–600 seconds.")
	}
	p.label(g, 26, 450, w-52, 28, 13, p.red, false, p.status)
	p.chip(g, "saveRule", save, 26, 491, 162, true, func() { p.check(p.reviewRule()) })
}
func (p *panel) schedules(g C, y int) {
	p.chip(g, "newRule", "+ Schedule", 24, y, 113, true, func() { p.editRule(recording.Schedule{}) })
	p.label(g, 150, y, width(g)-174, 34, 13, p.sub, false, p.snapshot.SchedulerReadiness)
	var rows []entry
	for _, r := range p.snapshot.Schedules {
		when := r.Date
		if r.Kind != "once" {
			var days []string
			for _, d := range r.Weekdays {
				days = append(days, time.Weekday(d).String()[:3])
			}
			when = strings.Join(days, " ")
		}
		action, command := "Pause", "disable"
		if !r.Enabled {
			action, command = "Enable", "enable"
			when = "Paused  ·  " + when
		}
		rows = append(rows, entry{r.ID, r.Label, when + "   " + r.StartTime + "–" + r.EndTime + "   " + r.Timezone, r.StationID, []option{
			{"Edit", func() { p.editRule(r) }}, {action, func() { p.check(p.change(command, r.ID)) }}, p.destructive(r.ID, "Delete", func() { p.check(p.change("unschedule", r.ID)) }),
		}})
	}
	p.rows(g, y+44, rows, "No scheduled recordings.")
}
