//go:build gio

package main

import (
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/joega/yakker/internal/recording"
)

func singleRecordingNotice(r recording.Recording) notice {
	msgs := updates(recording.Snapshot{}, recording.Snapshot{Recordings: []recording.Recording{r}}, preferences{AnnounceStarts: true})
	if len(msgs) == 0 {
		return notice{}
	}
	return msgs[0]
}

func TestRecordingNotice(t *testing.T) {
	for _, tc := range []struct {
		row  recording.Recording
		want notice
	}{
		{recording.Recording{Status: "recording", StationName: "City Radio"}, notice{"Recording started", "City Radio"}},
		{recording.Recording{Status: "recording", StationName: "FM", Label: "Morning show", ParentID: "original", Reason: "started after scheduled beginning"}, notice{"Recording resumed", "Morning show · FM"}},
		{recording.Recording{Status: "complete", StationName: "FM", Label: " fm ", DurationSeconds: 3601.25}, notice{"Recording saved", "fm · 1:00:01"}},
		{recording.Recording{Status: "partial", StationName: "FM", Label: "Morning show", Reason: "stopped by user", DurationSeconds: 12.8}, notice{"Recording saved", "Morning show · FM · 0:13"}},
		{recording.Recording{Status: "partial", StationName: "FM", ParentID: "previous", Reason: "started after capture window began", DurationSeconds: 63.1}, notice{"Recording part saved", "FM · 1:03"}},
		{recording.Recording{Status: "partial", Label: "Café 一", Reason: "stream lost"}, notice{"Partial recording saved", "Café 一 · stream lost"}},
		{recording.Recording{Status: "partial", StationName: "FM", Reason: "stopped by user; ending audio may be missing", DurationSeconds: 0.3}, notice{"Partial recording saved", "FM · under 1s · ending audio may be missing"}},
		{recording.Recording{Status: "missed", StationName: "FM", Reason: "simultaneous recording limit reached"}, notice{"Recording missed", "FM · simultaneous recording limit reached"}},
		{recording.Recording{Status: "error", StationID: "radio", Reason: "stream lost"}, notice{"Recording failed", "radio · stream lost"}},
		{recording.Recording{Status: "missing"}, notice{}},
	} {
		if got := singleRecordingNotice(tc.row); got != tc.want {
			t.Errorf("got %+v, want %+v", got, tc.want)
		}
	}
}

func TestRecordingNoticeBounds(t *testing.T) {
	long := strings.Repeat("📻", 100)
	msg := singleRecordingNotice(recording.Recording{Status: "partial", StationName: "Radio " + long, Label: "The\n\tShow\x00" + long, DurationSeconds: 600, Reason: "Stream lost " + long})
	if !utf8.ValidString(msg.body) || len(utf16.Encode([]rune(msg.body))) > 255 || !strings.HasPrefix(msg.body, "The Show ") || !strings.Contains(msg.body, " · 10:00 · Stream lost ") || strings.Count(msg.body, "…") != 3 {
		t.Fatal(msg)
	}
}

func TestRecordingNoticeTransitions(t *testing.T) {
	before := recording.Snapshot{Recordings: []recording.Recording{{ID: "1", Status: "missing"}}}
	next := recording.Snapshot{Recordings: []recording.Recording{{ID: "1", Status: "partial"}, {ID: "2", ParentID: "1", Status: "recording"}}}
	if got := updates(before, next, preferences{}); len(got) != 0 {
		t.Fatal(got)
	}
	if got := updates(before, next, preferences{AnnounceStarts: true}); len(got) != 1 || got[0].title != "Recording resumed" {
		t.Fatal(got)
	}
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		next.Recordings = append(next.Recordings, recording.Recording{ID: id, Status: "missed", StationName: "FM"})
	}
	if got := updates(before, next, preferences{}); len(got) != 5 || got[4].body != "Open Recordings for 2 more updates" {
		t.Fatal(got)
	}
}
