//go:build gio

package main

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/joega/yakker/internal/recording"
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
	p.listArt(g, r.StationID, 26, 65, 48)
	p.label(g, 88, 60, w-114, 30, 17, p.fg, true, r.Label)
	p.label(g, 88, 89, w-114, 24, 14, p.sub, false, r.StationName+"   ·   "+r.Status)
	if len(parts) > 1 {
		info := fmt.Sprintf("Part %d of %d", at+1, len(parts))
		if gap := captureGap(parts, at); gap != "" {
			info += "   ·   " + gap + " before this part"
		}
		p.label(g, 26, 127, w-248, 34, 14, p.accent, true, info)
		move := func(i int) { p.recordDetail, p.confirm, p.status = parts[i].ID, "", "" }
		if at > 0 {
			p.chip(g, "prevPart", "Previous", w-212, 127, 90, false, func() { move(at - 1) })
		}
		if at+1 < len(parts) {
			p.chip(g, "nextPart", "Next", w-116, 127, 90, false, func() { move(at + 1) })
		}
	}
	actual := recordingWindow(r.StartedAt, r.EndedAt)
	if r.Status == "recording" {
		actual = localStamp(r.StartedAt) + "  –  in progress"
	}
	for i, field := range [][2]string{
		{"Planned show", recordingWindow(r.PlannedStart, r.PlannedEnd)},
		{"With padding", recordingWindow(cmp.Or(r.CaptureStart, r.PlannedStart), cmp.Or(r.CaptureEnd, r.PlannedEnd))},
		{"Actual capture", actual},
		{"Audio", fmt.Sprintf("%s   ·   %.2f MiB   ·   %d bookmarks", clock(frames(r.DurationSeconds)), float64(r.Bytes)/(1<<20), len(r.Bookmarks))},
		{"Last position", clock(frames(r.ResumePosition))},
	} {
		y := 174 + 34*i
		p.label(g, 26, y, 120, 28, 13, p.sub, false, field[0])
		p.label(g, 146, y, w-172, 28, 14, p.fg, false, field[1])
	}
	p.label(g, 26, 348, w-52, 26, 14, p.accent, true, r.Reason)
	p.label(g, 26, 377, w-52, 26, 13, p.sub, false, r.Filename)
	p.label(g, 26, 412, w-52, 26, 13, p.red, false, p.status)
	if r.Status == "recording" {
		p.chip(g, "stopCapture", "Stop recording", 26, 455, 148, true, func() { p.check(p.change("stop", r.ID)) })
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
		p.chip(g, "playCapture", caption, 26, 455, 94, true, func() { play(p.play(r.ID)) })
		p.chip(g, "restartCapture", "Restart", 128, 455, 94, false, func() { play(p.restartSaved(r.ID, false)) })
		if nativeFiles {
			p.chip(g, "showCapture", "Show", 230, 455, 80, false, func() {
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
		p.chip(g, "deleteCapture", del.label, w-136, 455, 110, false, del.run)
		if p.confirm == r.ID {
			p.label(g, 26, 500, w-52, 28, 13, p.red, false, "Deletes this audio file permanently, including for any 1.11 library sharing it.")
		}
	}
}
