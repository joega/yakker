//go:build gio

package main

import (
	"cmp"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/joega/yakker/internal/recording"
)

type notice struct{ title, body string }

// Reserve room for duration and failure details even with long custom names.
// The whole body fits Windows' 255 UTF-16 units, including supplementary runes.
func noticeText(s string, limit int) string {
	s = strings.Join(strings.Fields(strings.ReplaceAll(s, "\x00", " ")), " ")
	if utf8.RuneCountInString(s) > limit {
		return strings.TrimSpace(string([]rune(s)[:limit-1])) + "…"
	}
	return s
}

func noticeLength(seconds float64) string {
	if seconds < 1 {
		return "under 1s"
	}
	if seconds >= 100*3600 {
		return "100h+"
	}
	n := int(math.Round(seconds))
	if n >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", n/3600, n/60%60, n%60)
	}
	return fmt.Sprintf("%d:%02d", n/60, n%60)
}

func noticeHeading(r recording.Recording) (title, reason string) {
	reason = r.Reason
	// A linked part starts after the original window by design.
	latePart := r.ParentID != "" && (reason == "started after scheduled beginning" || reason == "started after capture window began")
	if latePart {
		reason = ""
	}
	switch r.Status {
	case "recording":
		title = "Recording started"
		if r.ParentID != "" {
			title = "Recording resumed"
		}
	case "complete", "partial":
		title = "Recording saved"
		if r.ParentID != "" {
			// A resumed segment's duration describes only this part.
			title = "Recording part saved"
		}
		if r.Status == "partial" && reason != "stopped by user" && !latePart {
			title = "Partial recording saved"
		}
	case "missed":
		title = "Recording missed"
	case "error":
		title = "Recording failed"
	}
	// A deliberate stop is an ordinary save. Keep any extra encoder warning.
	if r.Status == "partial" {
		if reason == "stopped by user" {
			reason = ""
		}
		reason = strings.TrimPrefix(reason, "stopped by user; ")
	}
	return title, reason
}

func noticeBody(r recording.Recording, reason string) string {
	label, station := noticeText(r.Label, 30), noticeText(r.StationName, 30)
	parts := []string{cmp.Or(label, station, noticeText(r.StationID, 30), "Untitled recording")}
	if label != "" && station != "" && !strings.EqualFold(label, station) {
		parts = append(parts, station)
	}
	if (r.Status == "complete" || r.Status == "partial") && r.DurationSeconds > 0 {
		parts = append(parts, noticeLength(r.DurationSeconds))
	}
	if detail := noticeText(reason, 52); detail != "" {
		parts = append(parts, detail)
	}
	return strings.Join(parts, " · ")
}

func updates(last, next recording.Snapshot, prefs preferences) []notice {
	if prefs.Quiet {
		return nil
	}
	old := make(map[string]string, len(last.Recordings))
	for _, r := range last.Recordings {
		old[r.ID] = r.Status
	}
	var msgs []notice
	// A wake from sleep can produce many missed rows. Format at most five.
	count := 0
	for _, r := range next.Recordings {
		if old[r.ID] == r.Status || (r.Status == "recording" && !prefs.AnnounceStarts) ||
			(r.Status == "partial" && old[r.ID] == "missing") {
			continue
		}
		if title, reason := noticeHeading(r); title != "" {
			count++
			if count <= 5 {
				msgs = append(msgs, notice{title, noticeBody(r, reason)})
			}
		}
	}
	if next.Error != "" && last.Error != next.Error {
		count++
		if count <= 5 {
			msgs = append(msgs, notice{"Recordings need attention", noticeText(next.Error, 110)})
		}
	}
	if count > 5 {
		msgs = append(msgs[:4], notice{"More recording updates", fmt.Sprintf("Open Recordings for %d more updates", count-4)})
	}
	return msgs
}
