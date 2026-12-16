//go:build gio

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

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
func TestOmarchyReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "colors.toml")
	var s skin
	load := func(data string) {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		s.update(s.next.Add(time.Second), []string{path})
	}
	load("invalid")
	if s.palette != night {
		t.Fatal(s)
	}
	load("background='#101010'\nforeground='#ffffff'\naccent='#abcdef'")
	if s.accent != hex("#abcdef") || s.name() != "Omarchy" {
		t.Fatal(s)
	}
	load("background='oops'")
	if s.accent != hex("#abcdef") {
		t.Fatal("transient rewrite lost theme")
	}
	s.cycle()
	load("background='#222222'\nforeground='#ffffff'\naccent='#002266'")
	if s.palette != night {
		t.Fatal("override lost")
	}
	s.cycle()
	s.cycle()
	s.update(time.Now(), nil)
	if s.accent != hex("#002266") {
		t.Fatal(s)
	}
}
