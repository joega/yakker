//go:build gio && !yakker_portable

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/joega/yakker/internal/recording"
)

func TestListeningRestart(t *testing.T) {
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
	if p.nextBuffer != 30 || p.recordMinutes != 60 {
		t.Fatal("fresh session defaults differ from Settings", p.nextBuffer, p.recordMinutes)
	}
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

	// The restored station is neither the old index nor the new default.
	third := station{"three", "Three", "http://127.0.0.1:1/three"}
	q := open(third, first, second)
	if q.index != 2 || q.r.current != second || q.p != nil || q.volume != 37 || !q.muted || q.mode != 2 || q.nextBuffer != 15 || q.recordMinutes != 85 || !q.Favorites[second.ID] {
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

func TestListeningInvalidFile(t *testing.T) {
	p := testPanel(t)
	p.dataDir = t.TempDir()
	path := filepath.Join(p.dataDir, "desktop.json")
	if err := recording.ReplacePrivateFile(path, []byte("{")); err != nil {
		t.Fatal(err)
	}
	if err := p.loadPreferences(); err == nil {
		t.Fatal("accepted invalid JSON")
	}
	p.toggleFavorite(p.r.current.ID)
	if p.Favorites[p.r.current.ID] || p.status == "" {
		t.Fatal("accepted favorite after load failure")
	}
	p.Compact = true
	if !errors.Is(p.savePreferences(), errUnreadablePreferences) {
		t.Fatal("accepted view change after load failure")
	}
	p.openSettings()
	p.settings.name.SetText("Radio")
	p.settings.url.SetText("https://radio.example/live")
	if !errors.Is(p.customStation(false), errUnreadablePreferences) || len(p.Custom) != 0 || len(p.r.stations) != 1 {
		t.Fatal("accepted station edit after load failure")
	}
	p.gain(0)
	if err := p.flushListening(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "{" {
		t.Fatal("overwrote damaged file", err)
	}
	if err := os.Rename(path, path+".damaged"); err != nil {
		t.Fatal(err)
	}
	if err := p.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	if err := p.savePreferences(); err != nil {
		t.Fatal("could not save after explicit recovery", err)
	}
}

func TestListeningLegacyAndBounds(t *testing.T) {
	for _, data := range []string{
		`{"Buffer":15,"Minutes":5}`,
		`{"Buffer":15,"Minutes":5,"Listening":{"Volume":999,"Theme":7,"Station":"gone"}}`,
	} {
		p := testPanel(t)
		p.dataDir = t.TempDir()
		path := filepath.Join(p.dataDir, "desktop.json")
		if err := recording.ReplacePrivateFile(path, []byte(data)); err != nil {
			t.Fatal(err)
		}
		if err := p.loadPreferences(); err != nil {
			t.Fatal(err)
		}
		if p.volume != 80 || p.mode != 0 || p.nextBuffer != 15 || p.recordMinutes != 5 || p.index != 0 || p.p != nil {
			t.Fatal("unexpected defaults", p.currentListening(), p.preferences)
		}
		if err := p.flushListening(); err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != data {
			t.Fatal("idle startup rewrote settings", err)
		}
	}
}

func TestListeningCustomStation(t *testing.T) {
	p := testPanel(t)
	base := t.TempDir()
	p.dataDir = base
	if err := p.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	p.openSettings()
	p.settings.name.SetText("Montréal · 音楽")
	p.settings.url.SetText("https://radio.example/live.mp3")
	if err := p.customStation(false); err != nil {
		t.Fatal(err)
	}
	added := p.Custom[0]
	p.selectStation(1)
	p.toggleFavorite(added.ID)
	p.gain(28)
	if err := p.flushListening(); err != nil {
		t.Fatal(err)
	}
	q := testPanel(t)
	q.dataDir = base
	if err := q.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	if q.index != 1 || q.r.current != added || !q.Favorites[added.ID] || q.volume != 28 || q.active() {
		t.Fatal("custom station unavailable after launch", q.currentListening())
	}
	q.openSettings()
	q.settings.editing = added.ID
	if err := q.customStation(true); err != nil {
		t.Fatal(err)
	}
	if err := q.flushListening(); err != nil {
		t.Fatal(err)
	}
	after := testPanel(t)
	after.dataDir = base
	if err := after.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	if after.index != 0 || after.r.current.ID == added.ID || after.active() {
		t.Fatal("deleted station restored")
	}
}

func TestViewRestart(t *testing.T) {
	if !initialView(false, false, false, false, false) || initialView(true, false, false, false, false) ||
		!initialView(true, false, true, false, false) || initialView(false, false, false, true, false) ||
		initialView(false, true, false, false, false) || !initialView(true, true, true, false, false) ||
		initialView(false, false, false, false, true) {
		t.Fatal("unexpected startup view")
	}
	dir := t.TempDir()
	for _, want := range []bool{false, true, false} {
		p := testPanel(t)
		p.dataDir = dir
		if err := p.loadPreferences(); err != nil || p.Compact != want {
			t.Fatal(err, p.Compact, want)
		}
		p.Compact = !want
		if err := p.savePreferences(); err != nil {
			t.Fatal(err)
		}
	}
}
