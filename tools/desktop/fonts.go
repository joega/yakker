//go:build gio

package main

import (
	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/text"
	"gioui.org/widget/material"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

// Limit the initial shaper to two small faces. Keep the same primary
// faces when a label needs fallback or an editor contains other scripts.
type windowFonts struct {
	faces  []font.FontFace
	covers []func(rune) bool
}

func (f *windowFonts) init(th *material.Theme) {
	for _, data := range [][]byte{goregular.TTF, gobold.TTF} {
		face, err := opentype.Parse(data)
		if err != nil {
			panic(err)
		}
		fontData := face.Face().Font
		f.covers = append(f.covers, func(r rune) bool {
			_, ok := fontData.NominalGlyph(r)
			return ok
		})
		f.faces = append(f.faces, font.FontFace{Font: face.Font(), Face: face})
	}
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(f.faces))
}

func (f *windowFonts) fallback(th *material.Theme) {
	if f.faces != nil {
		th.Shaper = text.NewShaper(text.WithCollection(f.faces))
		f.faces = nil
		f.covers = nil
	}
}

func (f *windowFonts) check(th *material.Theme, s string) {
	if f.faces == nil {
		return
	}
	for _, r := range s {
		if r >= ' ' && r <= '~' {
			continue
		}
		for _, covers := range f.covers {
			if !covers(r) {
				f.fallback(th)
				return
			}
		}
	}
}
