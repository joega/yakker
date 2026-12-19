//go:build gio

package main

import (
	"errors"
	"testing"

	"github.com/joega/yakker/internal/recording"
)

type captureRequests struct {
	last recording.Request
	err  error
}

func (b *captureRequests) Request(q recording.Request) (recording.Reply, error) {
	if q.Action == "snapshot" {
		return recording.Reply{Snapshot: &recording.Snapshot{Revision: 42}}, nil
	}
	b.last = q
	return recording.Reply{}, b.err
}

func TestCaptureChooserDoesNotRetune(t *testing.T) {
	b := &captureRequests{}
	stations := []station{{"a", "A", "https://example.com/a"}, {"b", "B", "https://example.com/b"}}
	r := &recorder{current: stations[0], stations: stations, backend: b}
	p := &panel{expanded: true, session: &session{r: r, snapshot: &recording.Snapshot{}, recordMinutes: 45, paused: true, historyFloor: 111}}
	p.l.backend = b
	p.recordNow()
	if p.rule == nil || !p.rule.manual || p.rule.minutes.Text() != "45" || b.last.Action != "" {
		t.Fatal("record button must open a prefilled chooser")
	}
	f := p.rule
	f.station = stations[1]
	f.label.SetText("  Show B  ")
	for _, invalid := range []string{"0", "721", "3.5", ""} {
		f.minutes.SetText(invalid)
		if p.startCapture() == nil || b.last.Action != "" || p.rule != f {
			t.Fatal("accepted duration", invalid)
		}
	}
	f.minutes.SetText(" 720 ")
	b.err = errors.New("slots full")
	if !errors.Is(p.startCapture(), b.err) || p.rule != f {
		t.Fatal("failed capture lost draft")
	}
	b.err = nil
	if err := p.startCapture(); err != nil {
		t.Fatal(err)
	}
	q := b.last
	if q.Action != "startRecording" || q.Revision != 42 || q.Minutes != 720 || q.Schedule.StationID != "b" || q.Schedule.Label != "Show B" || q.Schedule.StreamURL != stations[1].StreamURL {
		t.Fatal("wrong request", q)
	}
	if r.current != stations[0] || !p.paused || p.historyFloor != 111 || p.recordMinutes != 45 || p.rule != nil || p.tab != "Recordings" {
		t.Fatal("capture changed listening state or default duration")
	}
}

func TestCaptureGapUsesActualWindow(t *testing.T) {
	parts := []recording.Recording{{EndedAt: "2026-12-01T12:00:00Z"}, {StartedAt: "2026-12-01T07:01:02-05:00"}}
	if captureGap(parts, 0) != "" || captureGap(parts, 1) != "Gap 1m2s" {
		t.Fatal("wrong gap", captureGap(parts, 1))
	}
	for _, at := range []string{"", "bogus", "2026-12-01T11:59:59Z", "2026-12-01T12:00:00Z"} {
		parts[1].StartedAt = at
		if captureGap(parts, 1) != "" {
			t.Fatal("invented interruption", at)
		}
	}
}

func TestCaptureRewindBoundToLiveTune(t *testing.T) {
	p := liveTestPanel(t)
	b := &captureRequests{}
	stations := []station{{"a", "Radio A", "https://example.org/a"}, {"b", "Radio B", "https://example.org/b"}}
	p.r = &recorder{current: stations[0], stations: stations, backend: b}
	p.l.backend = b
	p.expanded = true
	p.openCapture()
	if !p.canIncludeRewind(p.rule) {
		t.Fatal("no rewind option for current station")
	}
	p.rule.retroMark = 42
	p.chooseStation(1)
	if p.rule.retroMark != 0 || p.canIncludeRewind(p.rule) {
		t.Fatal("bookmark survived station switch")
	}
	p.rule.retroSeconds = 300
	if p.startCapture() == nil || b.last.Action != "" {
		t.Fatal("cross-station rewind started")
	}
	p.chooseStation(0)
	if p.rule.retroSeconds != 0 || !p.canIncludeRewind(p.rule) {
		t.Fatal("station selection retained old start")
	}
	p.rule.retroSeconds = -1
	p.generation++
	if p.startCapture() == nil || b.last.Action != "" || p.rule == nil {
		t.Fatal("stale rewind started after retune")
	}
	p.rule.retroSeconds = 0
	if err := p.startCapture(); err != nil || b.last.Action != "startRecording" {
		t.Fatal("ordinary recording unavailable", err)
	}
}
