//go:build gio && linux && !yakker_portable

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOmarchyReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "colors.toml")
	s := skin{source: themeSource{paths: []string{path}}}
	load := func(data string) {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		s.update(s.source.next.Add(time.Second))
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
	s.update(time.Now())
	if s.accent != hex("#002266") {
		t.Fatal(s)
	}
}

func TestOmarchySearchOrder(t *testing.T) {
	state, config := t.TempDir(), t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("XDG_CONFIG_HOME", config)
	s := platformTheme()
	if len(s.paths) != 2 || s.paths[0] != filepath.Join(state, "omarchy/current/theme/colors.toml") || s.paths[1] != filepath.Join(config, "omarchy/current/theme/colors.toml") {
		t.Fatal(s.paths)
	}
}
