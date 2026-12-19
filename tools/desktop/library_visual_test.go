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
	"github.com/joega/yakker/tools/go-player/engine"
)

func TestCutHandleDrag(t *testing.T) {
	source, err := engine.New(5)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	if err := source.Append(make([]int16, 2*4*sampleRate)); err != nil {
		t.Fatal(err)
	}
	audio, err := source.Freeze(0, 4*sampleRate)
	if err != nil {
		t.Fatal(err)
	}
	c := &cutEditor{audio: audio, in: sampleRate, out: sampleRate * 3, cursor: sampleRate * 2, bars: make([]uint16, 600), detail: make([]uint16, 800)}
	p := &panel{cut: c}
	var router gioinput.Router
	var ops op.Ops
	w := 600
	frame := func() {
		ops.Reset()
		g := C{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1.5, PxPerSp: 1.5}, Constraints: layout.Exact(image.Pt(w, 102))}
		p.cutPlot(g, false)
		router.Frame(&ops)
	}
	frame()
	y := float32(28)
	move := func(kind pointer.Kind, x float32, button pointer.Buttons) {
		router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: button, Position: f32.Pt(x, y)})
		frame()
	}
	drag := func(a, b float32) {
		move(pointer.Move, a, 0)
		move(pointer.Press, a, pointer.ButtonPrimary)
		move(pointer.Move, b, pointer.ButtonPrimary)
		move(pointer.Release, b, 0)
	}
	// Four pixels to the right of the handle. Press should not cause a jump.
	drag(154, 229)
	if c.in != sampleRate*3/2 || c.end || c.cursor != sampleRate*2 || c.trimHandle {
		t.Fatal(c.in, c.end, c.cursor, c.trimHandle)
	}
	drag(450, 130)
	if c.out != 2*sampleRate || !c.end {
		t.Fatal(c.out, c.end)
	}
	drag(10, 75)
	if c.cursor != sampleRate/2 || c.out != 2*sampleRate || c.in != 3*sampleRate/2 {
		t.Fatal(c.cursor, c.in, c.out)
	}
	w = 120
	frame()
	y = 80
	move(pointer.Move, 46, 0)
	move(pointer.Press, 46, pointer.ButtonPrimary)
	if !c.trimHandle || !c.end {
		t.Fatal("bottom grip should select the end of a narrow cut")
	}
	move(pointer.Release, 46, 0)
}

func TestLibraryNavigation(t *testing.T) {
	p := &panel{session: &session{snapshot: &recording.Snapshot{}}, th: material.NewTheme(), buttons: make(map[string]*widget.Clickable), icons: make(map[iconKey]*widget.Icon)}
	p.list.Axis = layout.Vertical
	p.fonts.init(p.th)
	var router gioinput.Router
	var ops op.Ops
	frame := func() {
		ops.Reset()
		g := C{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(564, 320))}
		p.recordingTools(g, 0, 343)
		p.recordings(g, 54)
		router.Frame(&ops)
		if p.action != nil {
			fn := p.action
			p.action = nil
			fn()
		}
	}
	frame()
	activate := func(id string) {
		p.buttons[id].Click()
		frame()
		frame()
	}
	activate("findRecording")
	if !p.librarySearch || !router.Source().Focused(&p.filter) {
		t.Fatal("search did not receive focus")
	}
	p.filter.SetText("Boston")
	activate("filterStatus")
	if p.recordingStatus != 1 || p.filter.Text() != "Boston" {
		t.Fatal("status changed search")
	}
	activate("findRecording")
	if p.librarySearch || p.filter.Text() != "" || p.recordingStatus != 1 {
		t.Fatal("hidden search still active")
	}
	p.switchTab("Clips")
	if p.recordingStatus != 0 || p.librarySearch {
		t.Fatal("stale search state")
	}
}

func TestBookmarkIndexRefresh(t *testing.T) {
	var idx bookmarkIndex
	r := make([]recording.Recording, 6)
	r[1].Bookmarks = make([]recording.Bookmark, 2)
	r[4].Bookmarks = make([]recording.Bookmark, 3)
	if n := idx.rebuild(r); n != 5 {
		t.Fatal(n)
	}
	for row, want := range [][2]int{{1, 0}, {1, 1}, {4, 0}, {4, 1}, {4, 2}} {
		i, j := idx.at(row)
		if i != want[0] || j != want[1] {
			t.Fatal(row, i, j, want)
		}
	}
	r[1].Bookmarks = nil
	if n := idx.rebuild(r[:5]); n != 3 {
		t.Fatal(n)
	}
	if i, j := idx.at(0); i != 4 || j != 0 {
		t.Fatal(i, j)
	}
	if n := idx.rebuild(nil); n != 0 || len(idx) != 0 {
		t.Fatal(idx)
	}
}
