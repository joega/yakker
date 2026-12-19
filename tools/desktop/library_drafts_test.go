//go:build gio

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joega/yakker/internal/recording"
)

func TestLibraryDraftSchedule(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	save := func() {
		t.Helper()
		for range 2 {
			if err := p.reviewRule(); err != nil {
				t.Fatal(err)
			}
		}
	}
	p.editRule(recording.Schedule{})
	p.rule.zone.SetText("UTC")
	save()
	old := p.snapshot.Schedules[0]
	revision := p.snapshot.Revision
	p.editRule(old)
	other := old
	other.Label = "Other client"
	if err := p.r.manager.UpsertSchedule(revision, other); err != nil {
		t.Fatal(err)
	}
	if err := p.reviewRule(); err == nil || p.snapshot.Schedules[0].Label != other.Label {
		t.Fatal("review rebased a stale draft", err)
	}
	p.editRule(p.snapshot.Schedules[0])
	revision = p.snapshot.Revision
	p.rule.label.SetText("Desktop")
	save()
	if err := p.r.manager.DeleteSchedule(revision, old.ID); err == nil {
		t.Fatal("stale deletion accepted")
	}
	p.editRule(p.snapshot.Schedules[0])
	if err := p.reviewRule(); err != nil {
		t.Fatal(err)
	}
	if err := p.r.manager.DeleteSchedule(p.snapshot.Revision, old.ID); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := p.reviewRule(); err == nil {
			t.Fatal("deleted rule accepted")
		}
	}
	if len(p.r.manager.Snapshot().Schedules) != 0 {
		t.Fatal("deleted rule reappeared")
	}
}

func TestLibraryDraftStorage(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	p.openSettings()
	other := p.snapshot.Settings
	other.Concurrency = 1
	p.settings.slots.SetText("2")
	if err := p.r.manager.SetSettings(p.snapshot.Revision, other); err != nil {
		t.Fatal(err)
	}
	if err := p.saveStorage(); err == nil || p.r.manager.Snapshot().Settings != other {
		t.Fatal("stale storage accepted", err)
	}
	p.openSettings()
	revision := p.snapshot.Revision
	p.settings.slots.SetText("2")
	if err := p.saveStorage(); err != nil || p.settings.storage.Concurrency != 2 {
		t.Fatal("storage not reloaded", err)
	}
	if err := p.r.manager.SetSettings(revision, other); err == nil {
		t.Fatal("stale peer accepted")
	}
}

func TestLibraryDraftClip(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	path := filepath.Join(t.TempDir(), "clip.opus")
	if err := os.WriteFile(path, []byte("clip"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := p.r.manager.AddClip(recording.Clip{Title: "Original", Path: path, DurationSeconds: 5}); err != nil {
		t.Fatal(err)
	}
	if err := p.refresh(); err != nil {
		t.Fatal(err)
	}
	c := p.snapshot.Clips[0]
	p.editClip(c)
	peer := recording.Request{Action: "editClip", Revision: p.snapshot.Revision, ID: c.ID, Clip: &recording.Clip{Title: "Peer"}}
	if _, err := p.r.backend.Request(peer); err != nil {
		t.Fatal(err)
	}
	if err := p.refresh(); err != nil {
		t.Fatal(err)
	}
	if err := p.saveClipEdit(); err == nil || p.r.manager.Snapshot().Clips[0].Title != "Peer" {
		t.Fatal("stale rename accepted", err)
	}
	p.locate = ""
	p.editClip(p.snapshot.Clips[0])
	peer.Token = p.snapshot.ClipVersion
	p.clipTitle.SetText("Desktop")
	if err := p.saveClipEdit(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.r.backend.Request(peer); err == nil {
		t.Fatal("stale peer accepted")
	}
}

func TestBackupReviewSourceAndStorage(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	p.openSettings()
	f := p.settings
	a, b := filepath.Join(t.TempDir(), "a.json"), filepath.Join(t.TempDir(), "b.json")
	p.metadata("metadataExport", a, "")
	p.metadata("metadataBackup", "", "")
	if len(p.snapshot.Metadata.Backups) == 0 {
		t.Fatal(p.status)
	}
	id := p.snapshot.Metadata.Backups[0].ID
	f.slots.SetText("1")
	if err := p.saveStorage(); err != nil {
		t.Fatal(err)
	}
	p.metadata("metadataExport", b, "")
	for _, source := range []struct{ path, id string }{{a, ""}, {"", id}} {
		p.metadata("metadataPreview", source.path, source.id)
		if !f.reviewCurrent() || f.previewID != source.id {
			t.Fatal("wrong preview", p.status)
		}
		f.backup.SetText(b)
		p.metadata("metadataRestore", "", "")
		if f.preview != nil || p.r.manager.Snapshot().Settings.Concurrency != 1 {
			t.Fatal("restored stale preview", p.status)
		}
	}
	p.metadata("metadataPreview", a, "")
	p.metadata("metadataRestore", "", "")
	if f.slots.Text() != "3" || f.storage != p.snapshot.Settings {
		t.Fatal("restored storage missing", p.status)
	}
	f.preview = &recording.MetadataRestorePreview{LegacyIndex: true, RecoveringCorruptIndex: true, RetainedNewer: 2}
	lines := strings.Join(f.restoreSummary(), " ")
	for _, want := range []string{"No checksum", "Damaged index", "2 newer entries kept"} {
		if !strings.Contains(lines, want) {
			t.Fatal(lines)
		}
	}
}

// Simulate a second client replacing the preview before Gio reads its snapshot.
type competingPreview struct {
	recording.Backend
	other string
}

func (b competingPreview) Request(req recording.Request) (recording.Reply, error) {
	reply, err := b.Backend.Request(req)
	if err == nil && req.Action == "metadataPreview" {
		_, err = b.Backend.Request(recording.Request{Action: req.Action, Path: b.other})
	}
	return reply, err
}

func TestBackupReviewReplacedBeforeRefresh(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	p.openSettings()
	a, b := filepath.Join(t.TempDir(), "a.json"), filepath.Join(t.TempDir(), "b.json")
	p.metadata("metadataExport", a, "")
	p.metadata("metadataExport", b, "")
	p.r.backend = competingPreview{p.r.backend, b}
	p.metadata("metadataPreview", a, "")
	if p.snapshot.Metadata.Preview == nil || p.settings.preview != nil {
		t.Fatal("competing preview was not rejected", p.status)
	}
}
