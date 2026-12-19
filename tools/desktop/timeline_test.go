//go:build gio

package main

import (
	"image"
	"slices"
	"testing"

	"gioui.org/f32"
	gioinput "gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/joega/yakker/tools/go-player/engine"
)

func TestWaveBins(t *testing.T) {
	for _, tc := range []struct{ src, want []uint16 }{
		{[]uint16{0, 0, 0, 0, 0, 0, 0, 24000, 12000, 12000, 12000, 12000}, []uint16{0, 12000, 12000}},
		{[]uint16{0, 16000}, []uint16{0, 0, 16000, 16000}},
		{[]uint16{32768, 32768}, []uint16{32768}},
	} {
		dst := make([]uint16, len(tc.want))
		waveBins(dst, tc.src)
		if !slices.Equal(dst, tc.want) {
			t.Fatalf("%v yielded %v, want %v", tc.src, dst, tc.want)
		}
	}
}

func TestTimelineTimes(t *testing.T) {
	const length = 10 * 60 * sampleRate
	for _, tc := range []struct {
		f             float32
		live, precise bool
		want          string
	}{
		{0, true, true, "−10:00.0"},
		{1, true, true, "−0:00.0"},
		{.74, true, false, "2:36 behind"},
		{.5, false, true, "5:00.0"},
		{.99995, false, true, "10:00.0"},
	} {
		if got := timelineTime(length, tc.f, tc.live, tc.precise); got != tc.want {
			t.Errorf("got %q want %q", got, tc.want)
		}
	}
}

func TestTimelinePointer(t *testing.T) {
	source, err := engine.New(70)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	if err = source.Append(make([]int16, 2*60*sampleRate)); err != nil {
		t.Fatal(err)
	}
	p := &panel{session: &session{p: source, volume: 50, bufferMinutes: 5}, th: material.NewTheme(), buttons: make(map[string]*widget.Clickable), icons: make(map[iconKey]*widget.Icon)}
	p.fonts.init(p.th)
	var router gioinput.Router
	var ops op.Ops
	frame := func() {
		ops.Reset()
		g := C{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1.5, PxPerSp: 1.5}, Constraints: layout.Exact(image.Pt(600, 123))}
		p.plot(g, view{play: "Pause"}, p.head())
		router.Frame(&ops)
	}
	move := func(k pointer.Kind, x, y float32, b pointer.Buttons) {
		router.Queue(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: b, Position: f32.Pt(x, y)})
		frame()
	}
	frame()
	move(pointer.Move, 150, 30, 0)
	if !p.wave.over || p.wave.hoverX != .25 {
		t.Fatalf("hover=%v position=%v", p.wave.over, p.wave.hoverX)
	}
	move(pointer.Press, 150, 30, pointer.ButtonPrimary)
	move(pointer.Release, 150, 30, 0)
	if _, pos, _ := p.stats(); pos != 15*sampleRate {
		t.Fatalf("seek to 25%% yielded %d", pos)
	}
	move(pointer.Move, 540, 100, 0)
	if p.wave.over {
		t.Fatal("hovering over Go live previews a seek")
	}
	move(pointer.Press, 540, 100, pointer.ButtonPrimary)
	move(pointer.Release, 540, 100, 0)
	if p.action == nil {
		t.Fatal("Go live did not receive click")
	}
	if _, pos, _ := p.stats(); pos != 15*sampleRate {
		t.Fatal("caption click reached scrubber")
	}
}
