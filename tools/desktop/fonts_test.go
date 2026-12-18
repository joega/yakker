//go:build gio

package main

import (
	"testing"

	"gioui.org/font/opentype"
	"gioui.org/widget/material"
)

func TestWindowFonts(t *testing.T) {
	var fonts windowFonts
	th := material.NewTheme()
	fonts.init(th)
	initial := th.Shaper
	basic := "·×−…–é"
	for r := ' '; r <= '~'; r++ {
		basic += string(r)
	}
	for _, f := range fonts.faces {
		face := f.Face.(opentype.Face).Face()
		for _, r := range basic {
			if _, ok := face.NominalGlyph(r); !ok {
				t.Errorf("%v lacks %q", f.Font, r)
			}
		}
	}
	fonts.check(th, basic)
	if initial != th.Shaper {
		t.Fatal("unnecessary system font load")
	}
	fonts.check(th, "Radio 東京")
	fallback := th.Shaper
	if initial == fallback {
		t.Fatal("missing system fallback")
	}
	fonts.check(th, "راديو")
	fonts.fallback(th)
	if fallback != th.Shaper {
		t.Fatal("recreated fallback shaper")
	}
}
