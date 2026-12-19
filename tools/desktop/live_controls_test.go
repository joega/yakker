//go:build gio

package main

import (
	"image"
	"testing"

	gioinput "gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

func TestLiveKeyboardActions(t *testing.T) {
	p := liveTestPanel(t)
	var router gioinput.Router
	var ops op.Ops
	frame := func() {
		ops.Reset()
		g := C{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(400, 40))}
		p.shortcuts(g)
		router.Frame(&ops)
	}
	send := func(name key.Name, state key.State) {
		router.Queue(key.Event{Name: name, State: state, Modifiers: key.ModCtrl})
		frame()
	}
	frame()
	for keyName, seconds := range map[key.Name]int64{"1": 10, "2": 30, "3": 60} {
		p.p.Live()
		_, before, _ := p.stats()
		send(keyName, key.Press)
		if _, pos, _ := p.stats(); pos != max(0, before-seconds*sampleRate) {
			t.Fatal(keyName, pos, before)
		}
	}
	p.p.Live()
	send("B", key.Press)
	send("1", key.Press)
	send("B", key.Press)
	if n := len(p.liveMarks()); n != 1 {
		t.Fatalf("held bookmark added %d marks", n)
	}
	send("B", key.Release)
	send("B", key.Press)
	marks := p.liveMarks()
	if len(marks) != 2 {
		t.Fatal(marks)
	}
	send("1", key.Press)
	send("J", key.Press)
	if _, pos, _ := p.stats(); pos != marks[1].Frame {
		t.Fatal(pos, marks)
	}
	p.status = ""
	send("S", key.Press)
	// This fixture has no clip library. An error confirms the shortcut
	// dispatched once. Subsequent key repeats must not dispatch again.
	if p.status == "" {
		t.Fatal("quick save not dispatched")
	}
	p.status = ""
	send("S", key.Press)
	if p.status != "" {
		t.Fatal("held quick save dispatched again")
	}
	send(key.NameCtrl, key.Release)
	send("S", key.Press)
	if p.status == "" {
		t.Fatal("Ctrl release did not reset quick save")
	}
	p.rule = &scheduleForm{}
	frame()
	_, before, _ := p.stats()
	send("1", key.Press)
	if _, pos, _ := p.stats(); pos != before {
		t.Fatal("schedule editor shortcut changed playback")
	}
}

func TestLiveControlsAtMinimumSize(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	p.p = liveTestPanel(t).p
	p.th = material.NewTheme()
	p.fonts.init(p.th)
	p.buttons = make(map[string]*widget.Clickable)
	p.icons = make(map[iconKey]*widget.Icon)
	p.list.Axis = layout.Vertical
	p.expanded = true
	var router gioinput.Router
	var ops op.Ops
	frame := func(w, h int) {
		ops.Reset()
		g := C{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1.5, PxPerSp: 1.5}, Constraints: layout.Exact(image.Pt(w*3/2, h*3/2))}
		at(g, 0, 0, w, 82, func(g C) { p.plot(g, view{play: "Pause", fraction: 1}, p.head()) })
		if p.tab == "Bookmarks" {
			p.bookmarks(g, 90)
		}
		router.Frame(&ops)
		if p.action != nil {
			fn := p.action
			p.action = nil
			fn()
		}
	}
	frame(414, 260)
	for _, id := range []string{"replay10", "replay30", "replay60", "quickSave", "markLive", "live"} {
		if p.buttons[id] == nil {
			t.Fatal(id)
		}
	}
	p.buttons["markLive"].Click()
	frame(414, 260)
	frame(521, 260)
	if len(p.liveMarks()) != 1 || p.buttons["liveMarkList"] == nil {
		t.Fatal("missing bookmark count")
	}
	p.buttons["liveMarkList"].Click()
	frame(521, 260)
	frame(643, 260)
	if p.tab != "Bookmarks" || p.buttons["liveMark1:1"] == nil {
		t.Fatal("missing bookmark row")
	}
	p.buttons["liveMark1:1"].Click()
	frame(643, 260)
	if len(p.liveMarks()) != 0 {
		t.Fatal("remove failed")
	}
}
