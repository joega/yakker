package main

import (
	"strings"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
)

func TestScheduleDraft(t *testing.T) {
	r := recorder{stations: []station{{"wbur", "WBUR", "https://example.org/live"}}}
	s, err := r.draft(strings.Fields("weekly wbur mon,wed 23:50 00:20 America/New_York 15 90 Late show"))
	if err != nil {
		t.Fatal(err)
	}
	next, err := recording.PreviewSchedule(s, time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC))
	if err != nil || next.Label != "Late show" || next.NextCaptureStart != "2026-01-05T23:49:45-05:00" || next.NextCaptureEnd != "2026-01-06T00:21:30-05:00" {
		t.Fatal(next, err)
	}
	for _, line := range []string{"weekly wbur mon,mon 12:00 13:00 UTC", "once wbur 2026-01-01 12:00 13:00 UTC 601 1", "weekly unknown sun 12:00 13:00 UTC"} {
		draft, err := r.draft(strings.Fields(line))
		if err == nil {
			_, err = recording.PreviewSchedule(draft, time.Now())
		}
		if err == nil {
			t.Fatal("accepted", line)
		}
	}
}
