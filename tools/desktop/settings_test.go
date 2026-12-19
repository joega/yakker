//go:build gio

package main

import (
	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
	"path/filepath"
	"testing"
)

func TestPreviewPreferenceRollback(t *testing.T) {
	p := testPanel(t)
	p.dataDir = t.TempDir()
	path := filepath.Join(p.dataDir, "desktop.json")
	if err := recording.ReplacePrivateFile(path, []byte(`{"QuickSeconds":75,"Buffer":15}`)); err != nil {
		t.Fatal(err)
	}
	if err := p.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	p.Buffer = 5
	if err := p.savePreferences(); err != nil {
		t.Fatal(err)
	}
	q := testPanel(t)
	q.dataDir = p.dataDir
	if err := q.loadPreferences(); err != nil || q.QuickSeconds != 75 || q.Buffer != 5 {
		t.Fatal(q.preferences, err)
	}
}

func TestStationPreferences(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	p.dataDir = t.TempDir()
	if err := p.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	p.openSettings()
	f := p.settings
	f.name.SetText("Local")
	f.url.SetText("file:///etc/hosts")
	if p.customStation(false) == nil {
		t.Fatal("invalid stream URL")
	}
	f.url.SetText("https://radio.example/audio")
	if err := p.customStation(false); err != nil {
		t.Fatal(err)
	}
	p.toggleFavorite(p.Custom[0].ID)
	other := testPanel(t)
	other.dataDir = p.dataDir
	if err := other.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	if len(other.r.stations) != 2 || !other.Favorites[p.Custom[0].ID] {
		t.Fatal(other.preferences)
	}
	other.openSettings()
	other.settings.editing = p.Custom[0].ID
	if err := other.customStation(true); err != nil || len(other.r.stations) != 1 {
		t.Fatal(err)
	}
}
func TestDesktopMetadataReview(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	p.openSettings()
	file := filepath.Join(t.TempDir(), "export.json")
	p.metadata("metadataExport", file, "")
	p.metadata("metadataPreview", file, "")
	if p.settings.preview == nil || p.settings.preview.Token == "" {
		t.Fatal(p.status)
	}
	p.metadata("metadataRestore", "", "")
	if p.settings.preview != nil || p.status != "Metadata updated" {
		t.Fatal(p.status)
	}
}
func TestTemporaryReplay(t *testing.T) {
	p := testPanel(t)
	if p.read().canSkip {
		t.Fatal("skip controls enabled while stopped")
	}
	player, err := engine.New(15 * 60)
	if err != nil {
		t.Fatal(err)
	}
	defer player.Close()
	p.p = player
	p.liveOnly = true
	p.bufferMinutes = -1
	pcm := make([]int16, 2*sampleRate)
	if err = player.Append(pcm); err != nil {
		t.Fatal(err)
	}
	player.SeekFrames(sampleRate)
	if p.read().canSkip {
		t.Fatal("skip controls enabled in Live only")
	}
	p.skip("back")
	if _, pos, _ := player.Stats(); pos != sampleRate {
		t.Fatal(pos)
	}
	if err = p.toggle(); err != nil {
		t.Fatal(err)
	}
	if err = player.Append(pcm); err != nil {
		t.Fatal(err)
	}
	p.seek(1)
	if !p.read().canSkip {
		t.Fatal("rewind controls still disabled with temporary history")
	}
	p.skip("back")
	if _, pos, _ := player.Stats(); pos != sampleRate {
		t.Fatal(pos)
	}
	p.live()
	if !p.liveOnly || p.available(2*sampleRate) != 0 {
		t.Fatal("old history still accessible")
	}
}

func TestNotifications(t *testing.T) {
	before := recording.Snapshot{Recordings: []recording.Recording{{ID: "a", Status: "recording"}}}
	next := recording.Snapshot{Recordings: []recording.Recording{{ID: "a", Status: "complete"}, {ID: "b", Status: "recording"}}}
	if len(updates(before, next, preferences{})) != 1 || len(updates(before, next, preferences{AnnounceStarts: true})) != 2 || len(updates(next, next, preferences{})) != 0 || len(updates(before, next, preferences{Quiet: true})) != 0 {
		t.Fatal("unexpected notification transitions")
	}
}
