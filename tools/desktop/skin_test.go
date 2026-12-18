//go:build gio

package main

import "testing"

func TestStationArtwork(t *testing.T) {
	rows := identities()
	if len(rows) != 37 {
		t.Fatal(len(rows))
	}
	for id, a := range rows {
		size := a.image().Size()
		if size.X == 0 || size.Y == 0 || max(size.X, size.Y) > 256 {
			t.Error(id, a.Artwork)
		}
	}
}
