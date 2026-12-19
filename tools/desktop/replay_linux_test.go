//go:build gio && !yakker_portable

package main

import (
	"strings"
	"testing"

	"github.com/joega/yakker/tools/go-player/engine"
)

func TestWidgetDeferredReplay(t *testing.T) {
	p := testPanel(t)
	p.dataDir = t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(p.loadPreferences())
	audio, err := engine.New(1)
	must(err)
	p.p, p.halt, p.bufferMinutes = audio, audio.Close, p.nextBuffer
	must(p.toggle())
	must(audio.Append(make([]int16, 4*sampleRate)))
	state := func() map[string]any {
		out := map[string]any{}
		p.widgetState(out)
		return out
	}
	if state()["bufferExpired"] != true || !p.transportSnapshot().Expired {
		t.Fatal("missing widget or split GUI expiry warning")
	}
	_, pos, _ := p.stats()
	must(p.widgetAction(map[string]any{"action": "configure", "bufferMinutes": float64(0), "stationId": p.r.current.ID}, map[string]any{}))
	out := state()
	if p.p != audio || !p.paused || p.nextBuffer != -1 || out["bufferMinutes"] != 0 || out["activeBufferMinutes"] != 30 || out["bufferExpired"] != true || out["dvr"] != true {
		t.Fatal("widget setting replaced live history")
	}
	must(p.setReplay(5))
	if _, after, _ := p.stats(); after != pos || p.p != audio || !p.paused || p.nextBuffer != 5 || !strings.Contains(p.replaySummary(), "30 min") || state()["bufferMinutes"] != 5 {
		t.Fatal("Gio setting reset paused replay")
	}
	q := testPanel(t)
	q.dataDir = p.dataDir
	must(q.loadPreferences())
	if q.nextBuffer != 5 {
		t.Fatal("next tune choice not persisted")
	}
	must(p.toggle())
	if state()["bufferExpired"] != false || p.transportSnapshot().Expired {
		t.Fatal("warning survived resume")
	}
	p.Listening = nil
	if p.setReplay(15) == nil || p.Buffer != 5 || p.nextBuffer != 5 {
		t.Fatal("failed save changed pending duration")
	}
}
