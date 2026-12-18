//go:build gio && !ios && !yakker_portable

package main

import (
	"path/filepath"
	"testing"

	"github.com/joega/yakker/internal/recording"
)

func TestMacRecordingAlerts(t *testing.T) {
	p := testPanel(t)
	p.dataDir = t.TempDir()
	path := filepath.Join(p.dataDir, "desktop.json")
	// Older builds persisted Quiet=false even though no opt-in existed.
	if err := recording.ReplacePrivateFile(path, []byte(`{"Quiet":false,"AnnounceStarts":true}`)); err != nil {
		t.Fatal(err)
	}
	reload := func() {
		t.Helper()
		if err := p.loadPreferences(); err != nil {
			t.Fatal(err)
		}
	}
	reload()
	playing := recording.Snapshot{Recordings: []recording.Recording{{ID: "1", Status: "recording", Label: "Café 一"}}}
	done := recording.Snapshot{Recordings: []recording.Recording{{ID: "1", Status: "partial", Label: "Café 一", Reason: "stream lost"}}}
	if alertsActive(p) || len(macRecordingUpdates(p, playing, done, false)) != 0 {
		t.Fatal("legacy preferences enabled alerts")
	}
	// Simulate a grant. Never show a prompt or submit a real alert in CI.
	p.CloseToTray = true
	setMacAlerts(p, true)
	reload()
	if !alertsActive(p) || !p.CloseToTray || !p.AnnounceStarts {
		t.Fatal("alert or close settings lost after restart")
	}
	if len(macRecordingUpdates(p, playing, done, true)) != 0 || len(macRecordingUpdates(p, done, done, false)) != 0 {
		t.Fatal("benchmark or duplicate alert")
	}
	got := macRecordingUpdates(p, recording.Snapshot{}, playing, false)
	if len(got) != 1 || got[0].title != "Recording started" {
		t.Fatal(got)
	}
	p.AnnounceStarts = false
	if len(macRecordingUpdates(p, recording.Snapshot{}, playing, false)) != 0 {
		t.Fatal("start alert still enabled")
	}
	got = macRecordingUpdates(p, playing, done, false)
	if len(got) != 1 || got[0] != (notice{"Partial recording saved", "Café 一 · stream lost"}) || !macNoticeRequest(got[0], false) {
		t.Fatal("could not construct native request", got)
	}
	toggleAlerts(p)
	reload()
	if alertsActive(p) || !p.Quiet || !p.CloseToTray || len(macRecordingUpdates(p, playing, done, false)) != 0 {
		t.Fatal("disable failed")
	}
}
