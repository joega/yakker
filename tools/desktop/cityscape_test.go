//go:build gio

package main

import (
	"image"
	"testing"
)

func TestCityCache(t *testing.T) {
	var c cityCache
	boston := c.image("Boston", night.fg)
	if boston.Size() != image.Pt(cityW, cityH) || boston != c.image("Boston", night.fg) {
		t.Fatal("expected one reusable Boston image")
	}
	london := c.image("London", night.fg)
	if london == boston || london == c.image("London", day.fg) {
		t.Fatal("city or theme changes must replace the artwork")
	}
}

func TestStationSkyline(t *testing.T) {
	cities := make(map[string]bool)
	for id, a := range identities() {
		if a.City == "" {
			t.Errorf("%s has no city", id)
			continue
		}
		if cities[a.City] {
			continue
		}
		cities[a.City] = true
		im := renderCity(a.City, night.fg)
		var maxAlpha byte
		for y := 0; y < cityH; y++ {
			for x := 0; x < cityW; x++ {
				c := im.RGBAAt(x, y)
				if c.A < max(c.R, c.G, c.B) || (x == 0 || y == 0 || x == cityW-1 || y == cityH-1) && c.A != 0 {
					t.Fatalf("%s has invalid alpha at %d,%d: %v", a.City, x, y, c)
				}
				maxAlpha = max(maxAlpha, c.A)
			}
		}
		if maxAlpha < 100 {
			t.Errorf("%s skyline is missing highlights", a.City)
		}
	}
}
