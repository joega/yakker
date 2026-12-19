//go:build gio

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joega/yakker/internal/recording"
)

func TestWidgetImportReviewAndRepeat(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	p.dataDir = t.TempDir()
	if err := p.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	const id = "user-0123456789abcdef0123456789abcdef"
	cfg := t.TempDir()
	write := func(path, data string) {
		path = filepath.Join(cfg, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		// os.WriteFile(0600) inherits the parent ACL on Windows. Use the
		// same private file contract the import reader enforces on every OS.
		if err := recording.ReplacePrivateFile(path, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	const custom = `[{"id":"` + id + `","name":"Radio 2","streamUrl":"https://example.org/stream","city":"Boston","country":"US","website":"https://example.org/"},{"id":"user-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","name":"Reject","streamUrl":"https://login:secret@example.org"}]`
	write("yakker/stations.json", custom)
	write("omarchy/shell.json", `{"bar":{"right":[{"id":"unrelated","favorites":["test"]},{"id":"io.github.joega.yakker","favorites":["`+id+`","unknown"]}]}}`)
	v, err := p.reviewWidget(cfg)
	if err != nil || len(v.stations) != 1 || len(v.favorites) != 1 || v.favorites[0] != id || v.skipped != 1 || len(p.Custom) != 0 || len(p.Favorites) != 0 {
		t.Fatalf("bad preview: %+v %v", v, err)
	}
	write("yakker/stations.json", strings.Replace(custom, "Boston", "Chicago", 1))
	if p.importWidget(cfg, v) == nil || len(p.Custom) != 0 {
		t.Fatal("accepted a stale review")
	}
	write("yakker/stations.json", custom)
	if err = p.importWidget(cfg, v); err != nil {
		t.Fatal(err)
	}
	if p.r.current.ID != "test" || p.active() || len(p.r.stations) != 2 {
		t.Fatal("import retuned playback or lost stations")
	}
	next := testPanel(t)
	next.dataDir = p.dataDir
	if err = next.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	if len(next.Custom) != 1 || next.Details[id].City != "Boston" || !next.Favorites[id] || next.Favorites["test"] {
		t.Fatal("unexpected saved preferences")
	}
	v, err = next.reviewWidget(cfg)
	if err != nil || len(v.stations)+len(v.favorites) > 0 {
		t.Fatal("repeat import would duplicate data", err)
	}
	original, err := os.ReadFile(filepath.Join(cfg, "yakker/stations.json"))
	if err != nil || string(original) != custom {
		t.Fatal("changed 1.11 data")
	}
}

func TestWidgetMetadataImportIsReviewedAndPaused(t *testing.T) {
	requireRecorder(t)
	source := testPanel(t)
	source.editRule(recording.Schedule{})
	source.rule.enabled = true
	source.rule.zone.SetText("UTC")
	for range 2 {
		if err := source.reviewRule(); err != nil {
			t.Fatal(err)
		}
	}
	source.openSettings()
	path := filepath.Join(t.TempDir(), "widget-export.json")
	source.metadata("metadataExport", path, "")
	p := testPanel(t)
	p.openSettings()
	p.settings.backup.SetText(path)
	p.migrateLibrary(false)
	if p.settings.preview == nil || p.settings.preview.Schedules != 1 || len(p.snapshot.Schedules) != 0 {
		t.Fatal("review", p.status)
	}
	p.settings.backup.SetText(path + ".changed")
	p.migrateLibrary(true)
	if len(p.snapshot.Schedules) != 0 || p.settings.preview != nil {
		t.Fatal("accepted changed path")
	}
	p.settings.backup.SetText(path)
	p.migrateLibrary(false)
	p.migrateLibrary(true)
	if len(p.snapshot.Schedules) != 1 || p.snapshot.Schedules[0].Enabled {
		t.Fatal("import", p.status)
	}
	p.migrateLibrary(false)
	if p.settings.preview != nil || !strings.Contains(p.status, "empty") {
		t.Fatal("did not protect existing library", p.status)
	}
}

func TestSupportReportExcludesPrivateData(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	p.status = "PRIVATE"
	p.snapshot.Recordings = []recording.Recording{{Label: "PRIVATE"}}
	p.snapshot.LibraryError = "PRIVATE"
	p.snapshot.Error = "PRIVATE"
	p.snapshot.Settings.Folder = "/PRIVATE"
	p.snapshot.Metadata.Error = "PRIVATE"
	dir := t.TempDir()
	r := p.diagnosticsReport()
	path, err := r.save(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(b), "PRIVATE") || !json.Valid(b) || !r.LibraryError || !r.BackupError {
		t.Fatal("unsafe or invalid report", string(b), err)
	}
	if again, err := r.save(dir); err != nil || again == path {
		t.Fatal("overwrote a report", err)
	}
}
