//go:build gio

package main

import (
	"path/filepath"
	"testing"
)

func TestStationPreferences(t *testing.T) {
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
