//go:build gio

package main

import (
	"image"
	"strings"
	"testing"

	gioinput "gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"github.com/joega/yakker/tools/go-player/engine"
)

func TestTimelineKeyboard(t *testing.T) {
	source, err := engine.New(70)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	if err = source.Append(make([]int16, 2*60*sampleRate)); err != nil {
		t.Fatal(err)
	}
	p := &panel{session: &session{p: source, volume: 50, bufferMinutes: 5}}
	var router gioinput.Router
	var ops op.Ops
	frame := func() {
		ops.Reset()
		g := C{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(360, 60))}
		p.shortcuts(g)
		p.plot(g, view{}, p.head())
		router.Frame(&ops)
	}
	frame()
	router.Source().Execute(key.FocusCmd{Tag: &p.timeline})
	frame()
	if !router.Source().Focused(&p.timeline) {
		t.Fatal("timeline was not focusable")
	}
	check := func(name key.Name, want int64) {
		t.Helper()
		router.Queue(key.Event{Name: name, State: key.Press})
		frame()
		_, pos, _ := p.stats()
		if pos != want*sampleRate || p.volume != 50 {
			t.Fatal(name, pos, p.volume)
		}
	}
	check(key.NameEnd, 60)
	check(key.NameLeftArrow, 30)
	check(key.NameHome, 0)
	check(key.NameRightArrow, 30)
	router.Source().Execute(key.FocusCmd{})
	frame()
	router.Queue(key.Event{Name: key.NameRightArrow, State: key.Press})
	frame()
	if p.volume != 55 {
		t.Fatal("global volume shortcut lost", p.volume)
	}
}

func TestLabelTruncation(t *testing.T) {
	p := &panel{th: material.NewTheme()}
	p.fonts.init(p.th)
	for _, scale := range []float32{1, 1.5} {
		g := C{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: scale}, Constraints: layout.Exact(image.Pt(450, 322))}
		if p.label(g, 0, 0, 190, 38, 14, p.fg, true, "Radio") {
			t.Fatal("short name marked as truncated")
		}
		long := strings.Repeat("Station and program ", 10)
		if !p.label(g, 0, 0, 190, 38, 14, p.fg, true, long) {
			t.Fatal("long name missing tooltip")
		}
		p.textTip(g, 10, 90, 430, long)
	}
}
