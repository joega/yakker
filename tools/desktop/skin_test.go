//go:build gio

package main

import "testing"

func TestStationArtwork(t *testing.T) {
	rows := identities()
	if len(rows) != 37 {
		t.Fatal(len(rows))
	}
	for id, a := range rows {
		size := a.image(0).Size()
		if size.X == 0 || size.Y == 0 || max(size.X, size.Y) > 256 {
			t.Error(id, a.Artwork)
		}
	}
}

func TestListArtResolutionAndReuse(t *testing.T) {
	var c artCache
	for id, a := range identities() {
		list := c.listImage(a, false)
		if size := list.Size(); size.X == 0 || size.Y == 0 || max(size.X, size.Y) > listArtPixels {
			t.Errorf("%s list image %v", id, size)
		}
		if list != c.listImage(a, false) {
			t.Fatalf("%s thumbnail decoded twice", id)
		}
		full := c.listImage(a, true)
		if full.Size() != a.image(0).Size() || full != c.playerImage(a) {
			t.Fatalf("%s high DPI artwork was reduced or decoded twice", id)
		}
		if c.listImage(a, false) != full || len(c.list) != 0 {
			t.Fatalf("%s expected player reuse and high DPI list reset", id)
		}
	}
}

func TestPlayerArtAfterBrowsing(t *testing.T) {
	var c artCache
	for id, a := range identities() {
		small := c.listImage(a, false)
		full := c.playerImage(a)
		if full.Size() != a.image(0).Size() || full != c.playerImage(a) {
			t.Fatalf("%s player lost original resolution or decoded twice", id)
		}
		if c.list[a] != small {
			t.Fatalf("%s player replaced thumbnail with full image", id)
		}
	}
	if len(c.list) != 37 || c.playerImage(nil).Size().X != 0 || c.listImage(nil, false).Size().X != 0 {
		t.Fatal("custom station should clear the player and use fallback art")
	}
}
