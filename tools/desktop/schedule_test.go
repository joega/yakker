//go:build gio

package main

import (
	"github.com/joega/yakker/internal/recording"
	"testing"
)

func testPanel(t *testing.T) *panel {
	list := []station{{"test", "Radio", "http://127.0.0.1:1/stream"}}
	r, _, err := desktopRecorder(t.Context(), t.TempDir(), list, list[0])
	if err != nil {
		t.Fatal(err)
	}
	p := &panel{session: &session{ctx: t.Context(), r: r, null: true, volume: 80}}
	p.l.backend = r.backend
	t.Cleanup(p.close)
	if err = p.refresh(); err != nil {
		t.Fatal(err)
	}
	return p
}
func TestWeeklyEditor(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	p.editRule(recording.Schedule{})
	f := p.rule
	f.weekly = true
	f.enabled = false
	f.start.SetText("23:30")
	f.end.SetText("01:00")
	if p.reviewRule() == nil {
		t.Fatal("empty days accepted")
	}
	f.days[0] = true
	f.days[4] = true
	if err := p.reviewRule(); err != nil {
		t.Fatal(err)
	}
	f.label.SetText("Night shift")
	if err := p.reviewRule(); err != nil || p.rule == nil {
		t.Fatal("stale review", err)
	}
	if err := p.reviewRule(); err != nil {
		t.Fatal(err)
	}
	r := p.snapshot.Schedules[0]
	if len(r.Weekdays) != 2 || r.Label != "Night shift" || r.Enabled || r.PreRollSeconds != 30 {
		t.Fatal(r)
	}
	p.editRule(r)
	p.rule.early.SetText("601")
	if p.reviewRule() == nil {
		t.Fatal("accepted excess padding")
	}
	p.rule.early.SetText("120")
	for range 2 {
		if err := p.reviewRule(); err != nil {
			t.Fatal(err)
		}
	}
	if len(p.snapshot.Schedules) != 1 || p.snapshot.Schedules[0].PreRollSeconds != 120 {
		t.Fatal("edit failed")
	}
}
