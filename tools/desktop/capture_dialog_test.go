//go:build gio

package main

import (
	"image"
	"testing"

	"gioui.org/f32"
	gioinput "gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/joega/yakker/internal/recording"
)

func TestCaptureDialogsAtMinimumSize(t *testing.T) {
	backend := &captureRequests{}
	radio := station{"a", "Station", "https://example.com/a"}
	p := &panel{
		session:  &session{r: &recorder{current: radio, stations: []station{radio}, backend: backend}, snapshot: &recording.Snapshot{}},
		expanded: true, th: material.NewTheme(), buttons: make(map[string]*widget.Clickable), icons: make(map[iconKey]*widget.Icon),
	}
	p.l.backend = backend
	p.fonts.init(p.th)
	p.openCapture()
	var router gioinput.Router
	var ops op.Ops
	const scale = 1.5
	frame := func() {
		ops.Reset()
		g := C{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}, Constraints: layout.Exact(image.Pt(854, 890))}
		if p.rule != nil {
			p.captureEditor(g)
		} else if p.recordDetail != "" {
			p.recordingDetails(g)
		}
		router.Frame(&ops)
		if p.action != nil {
			fn := p.action
			p.action = nil
			fn()
		}
	}
	click := func(x, y float32) {
		for _, kind := range []pointer.Kind{pointer.Move, pointer.Press, pointer.Release} {
			e := pointer.Event{Kind: kind, Source: pointer.Mouse, Position: f32.Pt(x*scale, y*scale)}
			if kind == pointer.Press {
				e.Buttons = pointer.ButtonPrimary
			}
			router.Queue(e)
			frame()
		}
		frame()
	}
	p.rule.minutes.SetText("721")
	frame()
	click(90, 475)
	if p.rule == nil || backend.last.Action != "" {
		t.Fatal("invalid duration started a recording")
	}
	click(149, 300)
	if p.rule.minutes.Text() != "30" || p.status != "" {
		t.Fatal("preset did not restore a valid draft")
	}
	click(90, 475)
	if p.rule != nil || backend.last.Action != "startRecording" || backend.last.Minutes != 30 {
		t.Fatal("wrong capture", backend.last)
	}
	p.snapshot = &recording.Snapshot{Recordings: []recording.Recording{
		{ID: "a", ShowID: "show", StationName: radio.Name, Status: "partial", Playable: true, DurationSeconds: 60, ResumePosition: 30, Reason: "Interrupted", Filename: "part1.opus"},
		{ID: "b", ShowID: "show", StationName: radio.Name, Status: "recording"},
	}}
	p.recordDetail = "a"
	frame()
	click(490, 483)
	if p.confirm != "a" || backend.last.Action != "startRecording" {
		t.Fatal("first click must only arm delete")
	}
	click(499, 157)
	if p.recordDetail != "b" || p.confirm != "" {
		t.Fatal("confirmation leaked into next part")
	}
	click(400, 157)
	if p.recordDetail != "a" {
		t.Fatal("previous part unavailable")
	}
	click(504, 34)
	if p.recordDetail != "" {
		t.Fatal("back did not dismiss details")
	}
}
