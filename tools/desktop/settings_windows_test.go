//go:build gio && !yakker_portable

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/joega/yakker/internal/recording"
)

func TestWindowsListeningRestart(t *testing.T) {
	base := filepath.Join(t.TempDir(), "Yakker café")
	first := station{"one", "One", "http://127.0.0.1:1/one"}
	second := station{"two", "Two", "http://127.0.0.1:1/two"}
	open := func(list ...station) *panel {
		t.Helper()
		r, managed, err := desktopRecorder(t.Context(), base, list, list[0])
		if err != nil || managed || r.manager == nil {
			t.Fatal("expected local library", err)
		}
		p := &panel{session: &session{ctx: t.Context(), r: r, dataDir: filepath.Join(base, "yakker-go"), null: true, volume: 75}}
		p.l.backend = r.backend
		if err := p.loadPreferences(); err != nil {
			p.close()
			t.Fatal(err)
		}
		return p
	}
	p := open(first, second)
	path := filepath.Join(p.dataDir, "desktop.json")
	if err := p.flushListening(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("idle startup wrote settings", err)
	}
	p.Buffer, p.Minutes = 15, 85
	p.toggleFavorite(second.ID)
	p.selectStation(1)
	p.gain(37)
	p.mute()
	p.cycle()
	if err := p.flushListening(); err != nil {
		t.Fatal(err)
	}
	p.close()

	q := open(second, first)
	if q.index != 0 || q.r.current != second || q.p != nil || q.volume != 37 || !q.muted || q.mode != 2 || q.nextBuffer != 15 || q.recordMinutes != 85 || !q.Favorites[second.ID] {
		t.Fatal("preferences changed after restart", q.currentListening(), q.preferences)
	}
	q.gain(0)
	q.mute()
	if err := q.flushListening(); err != nil {
		t.Fatal(err)
	}
	q.close()
	z := open(first)
	defer z.close()
	if z.r.current != first || z.volume != 0 || z.muted || z.p != nil {
		t.Fatal("missing station or zero volume", z.currentListening())
	}
}

func TestWindowsListeningInvalidFile(t *testing.T) {
	p := testPanel(t)
	p.dataDir = t.TempDir()
	path := filepath.Join(p.dataDir, "desktop.json")
	if err := recording.ReplacePrivateFile(path, []byte("{")); err != nil {
		t.Fatal(err)
	}
	if err := p.loadPreferences(); err == nil {
		t.Fatal("accepted invalid JSON")
	}
	p.gain(0)
	if err := p.flushListening(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "{" {
		t.Fatal("overwrote damaged file", err)
	}
}
