//go:build gio

package main

import (
	"image"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

type C = layout.Context
type D = layout.Dimensions

func px(g C, n int) int { return g.Dp(unit.Dp(n)) }
func width(g C) int     { return int(float32(g.Constraints.Max.X)/g.Metric.PxPerDp + .5) }
func height(g C) int    { return int(float32(g.Constraints.Max.Y)/g.Metric.PxPerDp + .5) }
func at(g C, x, y, w, h int, fn func(C)) {
	if w <= 0 || h <= 0 {
		return
	}
	defer op.Offset(image.Pt(px(g, x), px(g, y))).Push(g.Ops).Pop()
	g.Constraints = layout.Exact(image.Pt(px(g, w), px(g, h)))
	defer clip.Rect{Max: g.Constraints.Max}.Push(g.Ops).Pop()
	fn(g)
}
func box(g C, x, y, w, h, r int, c ink) {
	if w <= 0 || h <= 0 {
		return
	}
	rect := image.Rect(px(g, x), px(g, y), px(g, x+w), px(g, y+h))
	paint.FillShape(g.Ops, c, clip.UniformRRect(rect, px(g, r)).Op(g.Ops))
}
func (p *panel) label(g C, x, y, w, h, size int, c ink, bold bool, value string) bool {
	_, truncated := p.measuredLabel(g, x, y, w, h, size, c, bold, value)
	return truncated
}

// Measure the drawn line in the same shaping pass so trailing icons follow
// short titles without running into the art or overflowing with long names.
func (p *panel) measuredLabel(g C, x, y, w, h, size int, c ink, bold bool, value string) (int, bool) {
	used, truncated := 0, false
	at(g, x, y, w, h, func(g C) {
		p.fonts.check(p.th, value)
		l := material.Label(p.th, unit.Sp(size), value)
		l.Color = c
		if bold {
			l.Font.Weight = font.Bold
		}
		centerLine(g, func(g C) D {
			m := op.Record(g.Ops)
			paint.ColorOp{Color: l.Color}.Add(g.Ops)
			g.Constraints.Min.X = 0
			d, info := (widget.Label{MaxLines: 1}).LayoutDetailed(g, l.Shaper, l.Font, l.TextSize, l.Text, m.Stop())
			truncated = info.Truncated > 0
			used = int(float32(d.Size.X)/g.Metric.PxPerDp + .5)
			d.Size.X = g.Constraints.Max.X
			return d
		})
	})
	return used, truncated
}

// Gio's widget.Icon holds only its most recent raster. Keep distinct
// variants for toolbar, filters and station rows, even for the same IconVG source.
type iconKey struct {
	source *byte
	pixels int
	tint   ink
}

const maxIconVariants = 128

func (p *panel) icon(g C, x, y, n int, c ink, data []byte) {
	k := iconKey{&data[0], px(g, n), c}
	ic := p.icons[k]
	if ic == nil {
		ic, _ = widget.NewIcon(data)
		// Bound retention across DPI and theme changes.
		if len(p.icons) >= maxIconVariants {
			clear(p.icons)
		}
		p.icons[k] = ic
	}
	at(g, x, y, n, n, func(g C) { ic.Layout(g, c) })
}
func (p *panel) hit(g C, id, name string, x, y, w, h, r int, fn func(), draw func(C)) {
	b := p.buttons[id]
	if b == nil {
		b = new(widget.Clickable)
		p.buttons[id] = b
	}
	at(g, x, y, w, h, func(g C) {
		if b.Clicked(g) {
			p.action = fn
		}
		b.Layout(g, func(g C) D {
			semantic.Button.Add(g.Ops)
			semantic.DescriptionOp(name).Add(g.Ops)
			pointer.CursorPointer.Add(g.Ops)
			if b.Hovered() || b.Pressed() {
				box(g, 0, 0, w, h, r, p.hover)
			}
			draw(g)
			if g.Focused(b) {
				widget.Border{Width: 2, Color: p.accent, CornerRadius: unit.Dp(r)}.Layout(g, func(g C) D { return D{Size: g.Constraints.Max} })
			}
			return D{Size: g.Constraints.Max}
		})
	})
}
func (p *panel) symbol(g C, id, name string, x, y, n, size int, c ink, data []byte, fn func()) {
	p.hit(g, id, name, x, y, n, n, n/2, fn, func(g C) { p.icon(g, (n-size)/2, (n-size)/2, size, c, data) })
}
func (p *panel) art(g C, id string, x, y, n int) {
	p.drawArt(g, id, x, y, n, p.playerImage(p.ids[id]))
}
func (p *panel) listArt(g C, id string, x, y, n int) {
	p.drawArt(g, id, x, y, n, p.listImage(p.ids[id], g.Metric.PxPerDp > 2))
}
func (p *panel) drawArt(g C, id string, x, y, n int, logo paint.ImageOp) {
	a := p.ids[id]
	bg := hex("#1b2130")
	if a != nil && hex(a.ArtworkBackground).A != 0 {
		bg = hex(a.ArtworkBackground)
	}
	at(g, x, y, n, n, func(g C) {
		r := max(7, n/7)
		defer clip.UniformRRect(image.Rectangle{Max: g.Constraints.Max}, px(g, r)).Push(g.Ops).Pop()
		paint.Fill(g.Ops, bg)
		if logo.Size().X == 0 {
			p.icon(g, n/4, n/4, n/2, night.accent, icons.AVRadio)
			return
		}
		pad := 0
		if a.ArtworkBackground != "" || id == "wbz-fm" {
			pad = n / 12
		}
		at(g, pad, pad, n-2*pad, n-2*pad, func(g C) {
			widget.Image{Src: logo, Fit: widget.Contain, Position: layout.Center}.Layout(g)
		})
	})
}
func (p *panel) field(g C, e *widget.Editor, x, y, w int, hint string) {
	box(g, x, y, w, 38, 9, p.surface)
	if g.Focused(e) {
		box(g, x+6, y+36, w-12, 2, 1, p.accent)
	}
	inset := 11
	if e == &p.search {
		p.icon(g, x+10, y+9, 20, p.sub, icons.ActionSearch)
		inset = 37
	}
	at(g, x+inset, y, w-inset-11, 38, func(g C) {
		if p.fonts.faces != nil {
			// Consume pending IME edits before choosing a shaper for this frame.
			for {
				if _, ok := e.Update(g); !ok {
					break
				}
			}
			p.fonts.check(p.th, hint)
			if e.Len() != 0 {
				p.fonts.check(p.th, e.Text())
			}
		}
		ed := material.Editor(p.th, e, hint)
		ed.TextSize = 14
		ed.HintColor = p.sub
		centerLine(g, ed.Layout)
	})
}

// Keep the full line width while vertically centering text and editor carets.
func centerLine(g C, draw layout.Widget) {
	layout.Center.Layout(g, func(g C) D {
		g.Constraints.Min.X = g.Constraints.Max.X
		return draw(g)
	})
}

// A single reusable, low-resolution falloff keeps artwork lifted off the
// background without blurring the window or animating a texture.
func (p *panel) halo(g C, x, y, n int) {
	tint := blend(p.accent, hex("#629cf8"), 60)
	if tint != p.glowColor {
		p.glowColor = tint
		img := image.NewRGBA(image.Rect(0, 0, 96, 96))
		for row := range 96 {
			for col := range 96 {
				dx, dy := max(0, absInt(2*col-95)-48), max(0, absInt(2*row-95)-48)
				intensity := max(0, 2209-dx*dx-dy*dy)
				tint.A = uint8(48 * intensity * intensity / (2209 * 2209))
				img.Set(col, row, tint)
			}
		}
		p.glow = paint.NewImageOp(img)
	}
	pad := n / 6
	at(g, x-pad, y-pad, n+2*pad, n+2*pad, func(g C) { widget.Image{Src: p.glow, Fit: widget.Fill}.Layout(g) })
}
func absInt(n int) int { return max(n, -n) }
