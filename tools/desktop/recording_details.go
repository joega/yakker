//go:build gio

package main

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/joega/yakker/internal/recording"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

func localStamp(raw string) string {
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return "—"
	}
	return t.Local().Format("Jan 2, 15:04:05 MST")
}

func recordingWindow(start, end string) string {
	if start == "" {
		return "—"
	}
	return localStamp(start) + "  –  " + localStamp(end)
}

// Only report a measured wall-clock gap. Missing timestamps, buffering and
// variable bit rates make audio length an unreliable estimate of lost time.
func captureGap(parts []recording.Recording, i int) string {
	if i == 0 {
		return ""
	}
	previous, err := time.Parse(time.RFC3339Nano, parts[i-1].EndedAt)
	next, nextErr := time.Parse(time.RFC3339Nano, parts[i].StartedAt)
	if err != nil || nextErr != nil || !next.After(previous) {
		return ""
	}
	d := next.Sub(previous).Round(time.Second)
	if d == 0 {
		return "Gap under 1s"
	}
	return "Gap " + d.String()
}

// This is time left in the capture window, including padding, not an
// estimate of decoded audio. Recovered parts may start late.
func captureRemaining(r recording.Recording, now time.Time) (string, float64) {
	start, err := time.Parse(time.RFC3339Nano, r.StartedAt)
	end, endErr := time.Parse(time.RFC3339Nano, cmp.Or(r.CaptureEnd, r.PlannedEnd))
	if err != nil || endErr != nil || !end.After(start) {
		return "", 0
	}
	if !now.Before(end) {
		return "Finishing…", 1
	}
	remaining := end.Sub(now).Round(time.Second)
	if remaining < time.Second {
		remaining = time.Second
	}
	return clock(frames(remaining.Seconds())) + " remaining", max(0, float64(now.Sub(start))/float64(end.Sub(start)))
}

func (p *panel) recordingDetails(g C) {
	w := width(g)
	back := func() { p.recordDetail, p.confirm, p.status = "", "", "" }
	p.chip(g, "closeRecording", "Back", w-106, 18, 80, false, back)
	p.label(g, 26, 15, w-144, 36, 22, p.fg, true, "Recording details")
	// Always use the latest snapshot. Jobs can finish or disappear while
	// this page is open, including in the separate login recorder.
	idx := &p.libraryRows
	idx.filter(p.snapshot, idx.query, p.parts, idx.status)
	var parts []recording.Recording
	at := -1
	for _, group := range idx.groups {
		at = slices.IndexFunc(group.parts, func(r recording.Recording) bool { return r.ID == p.recordDetail })
		if at >= 0 {
			parts = group.parts
			break
		}
	}
	if at < 0 {
		p.label(g, 26, 65, w-52, 28, 14, p.sub, false, "This recording is no longer in the library.")
		return
	}
	r := parts[at]
	state := r.Status
	for _, item := range recordingStatuses[1:] {
		if r.Status == item.value {
			state = item.label
			break
		}
	}
	title := cmp.Or(r.Label, r.StationName)
	subtitle := state
	if title != r.StationName && r.StationName != "" {
		subtitle += "   ·   " + r.StationName
	}
	p.captureStation(g, 64, 68, r.StationID, title, subtitle)
	y := 148
	if len(parts) > 1 {
		info := fmt.Sprintf("Part %d of %d", at+1, len(parts))
		if gap := captureGap(parts, at); gap != "" {
			info += "   ·   " + gap + " before this part"
		}
		p.label(g, 26, 141, w-248, 34, 14, p.accent, true, info)
		move := func(i int) { p.recordDetail, p.confirm, p.status = parts[i].ID, "", "" }
		if at > 0 {
			p.chip(g, "prevPart", "Previous", w-212, 141, 90, false, func() { move(at - 1) })
		}
		if at+1 < len(parts) {
			p.chip(g, "nextPart", "Next", w-116, 141, 90, false, func() { move(at + 1) })
		}
		y += 40
	}
	actual := recordingWindow(r.StartedAt, r.EndedAt)
	if r.Status == "recording" {
		actual = localStamp(r.StartedAt) + "  –  in progress"
	}
	box(g, 26, y, w-52, 118, 11, p.surface)
	for i, field := range [][2]string{
		{"Planned show", recordingWindow(r.PlannedStart, r.PlannedEnd)},
		{"With padding", recordingWindow(cmp.Or(r.CaptureStart, r.PlannedStart), cmp.Or(r.CaptureEnd, r.PlannedEnd))},
		{"Actual capture", actual},
	} {
		top := y + 8 + 34*i
		if i > 0 {
			box(g, 40, top, w-80, 1, 0, p.line)
		}
		p.label(g, 40, top, 116, 34, 13, p.sub, false, field[0])
		p.label(g, 156, top, w-196, 34, 14, p.fg, i == 2, field[1])
	}
	y += 130
	bookmarks := fmt.Sprintf("%d bookmarks", len(r.Bookmarks))
	if len(r.Bookmarks) == 1 {
		bookmarks = "1 bookmark"
	}
	duration := clock(frames(r.DurationSeconds))
	if r.Status == "recording" {
		if started, err := time.Parse(time.RFC3339Nano, r.StartedAt); err == nil {
			duration = clock(frames(max(0, time.Since(started).Seconds()))) + " elapsed"
		}
		box(g, 26, y+9, 8, 8, 4, p.red)
	}
	p.label(g, 40, y, w-80, 26, 14, p.fg, true, fmt.Sprintf("%s   ·   %.2f MiB   ·   %s", duration, float64(r.Bytes)/(1<<20), bookmarks))
	if r.Status == "recording" {
		if text, fraction := captureRemaining(r, time.Now()); text != "" {
			p.detailProgress(g, y, w, text, fraction)
			y += 28
		}
	} else if r.Playable && r.DurationSeconds > 0 {
		pos := min(r.DurationSeconds, max(0, r.ResumePosition))
		p.detailProgress(g, y, w, "Last position   "+clock(frames(pos)), pos/r.DurationSeconds)
		y += 28
	}
	y += 32
	if r.Status != "recording" && r.Filename != "" {
		p.label(g, 40, y, w-80, 24, 13, p.sub, false, r.Filename)
		y += 25
	}
	if r.Reason != "" {
		p.label(g, 40, y, w-80, 24, 14, p.accent, true, r.Reason)
		y += 25
	}
	p.label(g, 26, y, w-52, 24, 13, p.red, false, p.status)
	// Keep the action row stable as a background recording finishes.
	y = 465
	if r.Status == "recording" {
		p.captureAction(g, "stopCapture", "Stop recording", 26, y, 166, icons.AVStop, func() { p.check(p.change("stop", r.ID)) })
		return
	}
	if r.Playable {
		play := func(err error) {
			if err == nil {
				back()
			}
			p.check(err)
		}
		caption := "Listen"
		if r.ResumePosition > 0 {
			caption = "Resume"
		}
		p.captureAction(g, "playCapture", caption, 26, y, 112, icons.AVPlayArrow, func() { play(p.play(r.ID)) })
		p.chip(g, "restartCapture", "Restart", 146, y+2, 94, false, func() { play(p.restartSaved(r.ID, false)) })
		if nativeFiles {
			p.chip(g, "showCapture", "Show", 248, y+2, 80, false, func() {
				path, err := p.l.path(r.ID, false)
				if err != nil {
					p.check(err)
					return
				}
				p.reveal(path)
			})
		}
	}
	if p.head().ID != r.ID {
		del := p.destructive(r.ID, "Delete", func() {
			if err := p.change("delete-recording", r.ID, "confirm"); err != nil {
				p.check(err)
				return
			}
			back()
		})
		p.chip(g, "deleteCapture", del.label, w-136, y+2, 110, false, del.run)
		if p.confirm == r.ID {
			p.label(g, 26, y+46, w-52, 28, 13, p.red, false, "Deletes this audio file permanently, including for any 1.11 library sharing it.")
		}
	}
}

func (p *panel) detailProgress(g C, y, w int, label string, fraction float64) {
	p.label(g, 40, y+28, 178, 26, 13, p.sub, false, label)
	track := w - 266
	box(g, 226, y+39, track, 4, 2, p.line)
	if fraction > 0 {
		box(g, 226, y+39, max(3, int(float64(track)*fraction)), 4, 2, p.accent)
	}
}
