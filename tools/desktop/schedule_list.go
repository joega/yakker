//go:build gio

package main

import (
	"image"
	"strings"
	"time"

	"gioui.org/widget/material"
	"github.com/joega/yakker/internal/recording"
)

// The action is either a settings page or a recorder/library operation.
func scheduleReadiness(code string) (message, action string) {
	switch code {
	case "idle":
		return "No enabled captures due", ""
	case "ready":
		return "Ready for scheduled recordings", ""
	case "history":
		return "Recording history is full", "Recordings"
	case "cap":
		return "Library size limit reached", "Storage"
	case "space":
		return "Drive is low on space", "Storage"
	case "folder":
		return "Check your recording folder", "Storage"
	case "busy":
		return "All recording slots are in use", "Recordings"
	case "index":
		return "Library index needs repair", "Backups"
	case "updating":
		return "Recorder update in progress", ""
	case "tools":
		return "Recording tools unavailable", "Support"
	case "attention":
		return "Recorder needs attention", "Support"
	default:
		return "Recorder unavailable", "Retry"
	}
}

func missedGuidance(reason string) (message, action string) {
	switch reason {
	case "library storage cap reached":
		return "Library size limit reached", "Storage"
	case "free-space reserve reached":
		return "Drive was low on space", "Storage"
	case "recording folder is unavailable or unwritable", "cannot inspect recording free space":
		return "Check the recording drive and folder", "Storage"
	case "simultaneous recording limit reached":
		return "All recording slots were busy", "Edit rule"
	case "start time does not exist because of a timezone transition", "end time does not exist or is not after start":
		return "Check the time zone and clock change", "Edit rule"
	case "":
		return "No reason recorded", "Details"
	}
	if strings.Contains(reason, "plugin unavailable") || strings.Contains(reason, "plugin was unavailable") {
		return "Recorder was offline", "Storage"
	}
	return reason, "Details"
}

func (p *panel) recordingAction(action string) {
	switch action {
	case "Retry":
		if p.managed && recording.BackgroundSupported() {
			p.manage("retry")
		} else {
			p.check(p.refresh())
		}
	case "Recordings":
		p.switchTab(action)
	default:
		p.openSettings()
		p.settings.page = action
	}
}

// Snapshots are ordered newest first by actual or planned start. A later
// successful capture must suppress an older failure for the same schedule.
func latestAttempts(rows []recording.Recording) map[string]*recording.Recording {
	latest := make(map[string]*recording.Recording)
	for i := range rows {
		id := rows[i].ScheduleID
		if id != "" && latest[id] == nil {
			latest[id] = &rows[i]
		}
	}
	return latest
}

func (p *panel) schedules(g C, y int) {
	w := width(g)
	p.chip(g, "newRule", "+ Schedule", 24, y, 113, true, func() { p.editRule(recording.Schedule{}) })
	code := p.snapshot.SchedulerReadiness
	if p.serviceDown {
		code = "unavailable"
	}
	text, action := scheduleReadiness(code)
	color := p.sub
	if action != "" {
		p.chip(g, "readinessAction", action, w-126, y, 102, false, func() { p.recordingAction(action) })
		color = p.red
		w -= 112
	}
	p.label(g, 150, y, w-174, 34, 13, color, false, text)
	if len(p.snapshot.Schedules) == 0 {
		p.label(g, 26, y+44, width(g)-52, 38, 14, p.sub, false, "No scheduled recordings.")
		return
	}
	latest := latestAttempts(p.snapshot.Recordings)
	at(g, 22, y+44, width(g)-39, height(g)-y-50, func(g C) {
		material.List(p.th, &p.list).Layout(g, len(p.snapshot.Schedules), func(g C, i int) D {
			r := p.snapshot.Schedules[i]
			return p.scheduleRow(g, r, latest[r.ID])
		})
	})
}

func (p *panel) scheduleRow(g C, r recording.Schedule, last *recording.Recording) D {
	w := width(g) - 10
	when := r.Date
	if r.Kind != "once" {
		var days []string
		for _, d := range r.Weekdays {
			days = append(days, time.Weekday(d).String()[:3])
		}
		when = strings.Join(days, " ")
	}
	action, command := "Pause", "disable"
	next := "No upcoming capture"
	if !r.Enabled {
		action, command, next = "Enable", "enable", "Paused"
	} else if r.NextCaptureStart != "" {
		next = "Capture   ·   " + recordingWindow(r.NextCaptureStart, r.NextCaptureEnd)
	}
	p.listArt(g, r.StationID, 4, 8, 38)
	p.label(g, 53, 4, w-285, 23, 14, p.fg, true, r.Label)
	p.label(g, 53, 27, w-285, 22, 13, p.sub, false, r.StationName)
	p.chip(g, r.ID+"edit", "Edit", w-220, 10, 70, true, func() { p.editRule(r) })
	p.chip(g, r.ID+"toggle", action, w-145, 10, 70, false, func() { p.check(p.change(command, r.ID)) })
	del := p.destructive(r.ID, "Delete", func() { p.check(p.change("unschedule", r.ID)) })
	p.chip(g, r.ID+"delete", del.label, w-70, 10, 70, false, del.run)
	p.label(g, 53, 49, w-53, 21, 13, p.sub, false, when+"   ·   "+r.StartTime+"–"+r.EndTime+"   ·   "+r.Timezone)
	p.label(g, 53, 70, w-53, 21, 13, p.accent, false, next)
	h := 98
	if last != nil && last.Status == "missed" {
		reason, fix := missedGuidance(last.Reason)
		missed := "Missed " + localStamp(last.PlannedStart) + "   ·   " + reason
		p.label(g, 4, 93, w-116, 34, 13, p.red, false, missed)
		p.chip(g, r.ID+"missed", fix, w-102, 93, 102, false, func() {
			switch fix {
			case "Edit rule":
				p.editRule(r)
			case "Details":
				p.recordDetail = last.ID
				p.confirm, p.status = "", ""
			default:
				p.recordingAction(fix)
			}
		})
		h = 132
	}
	box(g, 4, h-1, w-4, 1, 0, p.line)
	return D{Size: image.Pt(g.Constraints.Max.X, px(g, h))}
}
