//go:build gio

package main

import (
	"image"
	"slices"
	"testing"

	gioinput "gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/joega/yakker/internal/recording"
)

func TestScheduleRepeatControls(t *testing.T) {
	p := &panel{session: &session{snapshot: &recording.Snapshot{}}, th: material.NewTheme(), buttons: make(map[string]*widget.Clickable), icons: make(map[iconKey]*widget.Icon)}
	p.fonts.init(p.th)
	p.editRule(recording.Schedule{ID: "rule", Kind: "once", Date: "2028-01-15", Timezone: "America/New_York", StationName: "Test station", StartTime: "08:00", EndTime: "10:00", Enabled: true})
	var router gioinput.Router
	var ops op.Ops
	frame := func() {
		ops.Reset()
		// Expanded minimum size after the sidebar and masthead at 150% scale.
		g := C{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1.5, PxPerSp: 1.5}, Constraints: layout.Exact(image.Pt(854, 890))}
		p.scheduleEditor(g)
		router.Frame(&ops)
		if p.action != nil {
			fn := p.action
			p.action = nil
			fn()
		}
	}
	frame()
	click := func(id string) {
		t.Helper()
		if p.buttons[id] == nil {
			t.Fatalf("missing control %s", id)
		}
		p.buttons[id].Click()
		frame()
		frame()
	}
	check := func(want string, days ...int) recording.Schedule {
		t.Helper()
		r, err := p.rule.draft()
		if err != nil || scheduleWhen(r) != want || !slices.Equal(r.Weekdays, days) || !r.Enabled || r.Timezone != "America/New_York" {
			t.Fatalf("expected %s, got %+v, %v", want, r, err)
		}
		return r
	}
	check("2028-01-15")
	click("weekly")
	click("repeatWeekdays")
	check("Weekdays", 1, 2, 3, 4, 5)
	click("repeatDaily")
	check("Daily", 0, 1, 2, 3, 4, 5, 6)
	click("repeatWeekends")
	r := check("Weekends", 0, 6)
	p.rule.reviewed = signature(r)
	click("day1")
	if signature(check("Mon Sat Sun", 0, 1, 6)) == p.rule.reviewed {
		t.Fatal("changed days reused review")
	}
	click("once")
	check("2028-01-15")
	click("weekly")
	check("Mon Sat Sun", 0, 1, 6)
}
