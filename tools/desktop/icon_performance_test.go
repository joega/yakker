//go:build gio

package main

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

// The filter, station rows and player share IconVG sources but use
// different sizes and colors in every full-window frame.
func BenchmarkFavoriteIcons(b *testing.B) {
	p := panel{icons: make(map[iconKey]*widget.Icon)}
	var ops op.Ops
	g := C{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(42, 42))}
	b.ReportAllocs()
	for b.Loop() {
		ops.Reset()
		p.icon(g, 0, 0, 18, night.fg, icons.ActionFavorite)
		p.icon(g, 0, 0, 18, night.accent, icons.ActionFavorite)
		for range 7 {
			p.icon(g, 0, 0, 18, night.fg, icons.ActionFavoriteBorder)
		}
		p.icon(g, 0, 0, 21, night.accent, icons.ActionFavoriteBorder)
	}
}

func TestIconVariants(t *testing.T) {
	p := panel{icons: make(map[iconKey]*widget.Icon)}
	var ops op.Ops
	g := C{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(42, 42))}
	for range 2 {
		ops.Reset()
		p.icon(g, 0, 0, 18, night.fg, icons.ActionFavorite)
		p.icon(g, 0, 0, 18, night.accent, icons.ActionFavorite)
		p.icon(g, 0, 0, 21, night.accent, icons.ActionFavorite)
		if len(p.icons) != 3 {
			t.Fatal("incorrect variant count", len(p.icons))
		}
	}
	for i := range 2 * maxIconVariants {
		ops.Reset()
		p.icon(g, 0, 0, 18, ink{R: uint8(i), A: 255}, icons.ActionFavorite)
		if len(p.icons) > maxIconVariants {
			t.Fatal("unbounded icon cache")
		}
	}
}
