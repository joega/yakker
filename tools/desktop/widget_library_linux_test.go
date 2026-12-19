//go:build gio && !yakker_portable

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

func widgetLibraryRequest(t *testing.T, p *panel, action string, r map[string]any) map[string]any {
	t.Helper()
	r["action"], r["serial"] = action, float64(12)
	result := map[string]any{}
	if handled, err := p.widgetLibrary(r, result); err != nil || !handled {
		t.Fatalf("%s: handled=%v err=%v", action, handled, err)
	}
	p.widgetLibraryState(result)
	return result
}

func TestWidgetLibrarySchedule(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	s := recording.Schedule{StationID: "test", StationName: "Spoof", StreamURL: "file:///bogus", Kind: "weekly", Label: "Overnight", StartTime: "23:30", EndTime: "01:00", Weekdays: []int{1, 5}, Timezone: "UTC", Enabled: true}
	result := widgetLibraryRequest(t, p, "previewSchedule", map[string]any{"schedule": s})
	preview, ok := result["schedulePreview"].(recording.Schedule)
	if !ok || preview.NextCaptureStart == "" || preview.StationName != "Radio" || result["schedulePreviewSerial"] != float64(12) {
		t.Fatalf("preview: %+v", result)
	}
	s.Enabled = false
	rev := p.snapshot.Revision
	result = widgetLibraryRequest(t, p, "upsertSchedule", map[string]any{"revision": rev, "schedule": s})
	if result["recordingMutationOK"] != true || len(p.snapshot.Schedules) != 1 || p.snapshot.Schedules[0].StreamURL != p.r.current.StreamURL {
		t.Fatalf("save: %+v", result)
	}
	s = p.snapshot.Schedules[0]
	result = widgetLibraryRequest(t, p, "deleteSchedule", map[string]any{"revision": rev, "id": s.ID})
	if result["recordingMutationOK"] != false || len(p.snapshot.Schedules) != 1 {
		t.Fatal("stale delete accepted")
	}
	p.r.stations[0].StreamURL = "http://127.0.0.1:2/new"
	result = widgetLibraryRequest(t, p, "upsertSchedule", map[string]any{"revision": p.snapshot.Revision, "schedule": s})
	if result["recordingMutationOK"] != true || p.snapshot.Schedules[0].StreamURL != s.StreamURL {
		t.Fatal("pinned station lost", result)
	}
	result = widgetLibraryRequest(t, p, "upsertSchedule", map[string]any{"revision": p.snapshot.Revision, "schedule": s, "refreshStation": true})
	if result["recordingMutationOK"] != true || p.snapshot.Schedules[0].StreamURL != p.r.stations[0].StreamURL {
		t.Fatal("station refresh failed", result)
	}
	result = widgetLibraryRequest(t, p, "deleteSchedule", map[string]any{"revision": p.snapshot.Revision, "id": s.ID})
	if result["recordingMutationOK"] != true || len(p.snapshot.Schedules) != 0 {
		t.Fatal("delete failed", result)
	}
	result = widgetLibraryRequest(t, p, "startRecording", map[string]any{"revision": p.snapshot.Revision, "stationId": "http://127.0.0.1:1/other", "durationMinutes": 1})
	if result["recordingMutationOK"] != false {
		t.Fatal("arbitrary URL accepted")
	}
	widgetLibraryRequest(t, p, "recordingSleepProtection", map[string]any{"enabled": true})
	if !p.snapshot.SleepProtectionEnabled {
		t.Fatal("sleep protection not applied")
	}
}

func TestWidgetLibraryRetroGuards(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	audio, err := engine.New(8)
	if err != nil {
		t.Fatal(err)
	}
	p.p, p.halt, p.bufferMinutes = audio, audio.Close, 5
	if err := audio.Append(make([]int16, 7*sampleRate*2)); err != nil {
		t.Fatal(err)
	}
	source := float64(p.widgetSource())
	if source == 0 {
		t.Fatal("no live source")
	}
	for _, tc := range []struct {
		source        float64
		seconds, mark int64
	}{
		{0, 300, 0}, {source + 1, 0, 1}, {source, 300, 1}, {source, 5, 0},
		{source, -2, 0}, {source, 0, -1}, {source, 0, 99},
	} {
		result := widgetLibraryRequest(t, p, "startRecording", map[string]any{
			"revision": p.snapshot.Revision, "stationId": p.r.current.ID, "durationMinutes": 1,
			"source": tc.source, "rewindSeconds": tc.seconds, "liveMarkId": tc.mark,
		})
		if result["recordingMutationOK"] != false {
			t.Fatalf("accepted invalid rewind: %+v", tc)
		}
	}
}

func TestWidgetLibraryRecordFromMark(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	audio, err := engine.New(8)
	if err != nil {
		t.Fatal(err)
	}
	p.p, p.halt, p.bufferMinutes = audio, audio.Close, 5
	if err := audio.Append(make([]int16, 7*sampleRate*2)); err != nil {
		t.Fatal(err)
	}
	p.marks = []liveMark{{ID: 1, Frame: 2 * sampleRate, Name: "Overtime"}, {ID: 2, Frame: 4 * sampleRate, Name: "Goal"}}
	result := widgetLibraryRequest(t, p, "startRecording", map[string]any{
		"revision": p.snapshot.Revision, "stationId": p.r.current.ID, "durationMinutes": 1,
		"source": float64(p.widgetSource()), "liveMarkId": 1,
	})
	if result["recordingMutationOK"] != true || len(p.snapshot.Recordings) != 1 {
		t.Fatalf("start: %v", result["recordingError"])
	}
	rec := p.snapshot.Recordings[0]
	result = widgetLibraryRequest(t, p, "stopRecording", map[string]any{"revision": p.snapshot.Revision, "id": rec.ID})
	if result["recordingMutationOK"] != true {
		t.Fatalf("stop: %v", result["recordingError"])
	}
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		if err := p.refresh(); err != nil {
			t.Fatal(err)
		}
		rec = p.snapshot.Recordings[0]
		if rec.Playable && rec.DurationSeconds >= 4.95 && rec.DurationSeconds <= 5.05 {
			if len(rec.Bookmarks) != 2 || rec.Bookmarks[0].Name != "Overtime" || rec.Bookmarks[0].Position != 0 || rec.Bookmarks[1].Position != 2 {
				t.Fatalf("bookmarks: %+v", rec.Bookmarks)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("expected five playable seconds from mark: %+v", rec)
}

func TestWidgetLibraryCut(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	audio, err := engine.New(8)
	if err != nil {
		t.Fatal(err)
	}
	defer audio.Close()
	p.p = audio
	pcm := make([]int16, 7*sampleRate*2)
	for i := range pcm {
		pcm[i] = int16(i)
	}
	if err := audio.Append(pcm); err != nil {
		t.Fatal(err)
	}
	audio.SeekFrames(3 * sampleRate)
	source := float64(p.widgetSource())
	r := map[string]any{"source": source, "position": 3.0, "start": 1.0, "end": 4.0}
	reply := widgetLibraryRequest(t, p, "clipPlayhead", r)["clipPlayhead"].(map[string]any)
	if reply["position"] != 3.0 || reply["last"] != 7.0 {
		t.Fatal(reply)
	}
	reply = widgetLibraryRequest(t, p, "clipWaveform", r)["clipWaveform"].(map[string]any)
	if peaks, ok := reply["peaks"].([]uint16); !ok || len(peaks) != 160 || peaks[80] == 0 {
		t.Fatal(reply)
	}
	if widgetLibraryRequest(t, p, "previewClip", r)["clipPreview"] != true {
		t.Fatal("no preview")
	}
	if widgetLibraryRequest(t, p, "stopClipPreview", r)["clipPreview"] != false {
		t.Fatal("continuing preview")
	}
	r["path"] = filepath.Join(t.TempDir(), "sample.opus")
	if result := widgetLibraryRequest(t, p, "saveClip", r); result["clipInLibrary"] != true || len(p.snapshot.Clips) != 1 {
		t.Fatal(result)
	}
	if result := widgetLibraryRequest(t, p, "saveClip", r); result["clipError"] == nil {
		t.Fatal("overwrite accepted")
	}
	id := p.snapshot.Clips[0].ID
	if err := p.l.play(id, true, true); err != nil {
		t.Fatal(err)
	}
	p.l.deck.Pause(true)
	if result := widgetLibraryRequest(t, p, "previewClip", r); result["clipPreviewError"] == "" {
		t.Fatal("stale source accepted")
	}
	widgetLibraryRequest(t, p, "speed", map[string]any{"value": 1.5})
	result := widgetLibraryRequest(t, p, "seekRecording", map[string]any{"value": 1.0})
	if result["playingClip"] != true || result["recordingId"] != id || result["position"] != 1.0 || result["playbackSpeed"] != 1.5 {
		t.Fatal(result)
	}
	r["source"], r["end"], r["path"] = float64(p.widgetSource()), 2.0, filepath.Join(t.TempDir(), "again.opus")
	if result := widgetLibraryRequest(t, p, "saveClip", r); result["clipInLibrary"] != true || len(p.snapshot.Clips) != 2 {
		t.Fatal(result)
	}
	if result := widgetLibraryRequest(t, p, "removeClip", map[string]any{"revision": p.snapshot.Revision, "id": id}); result["recordingMutationOK"] != false {
		t.Fatal("removed current clip")
	}
	if err := p.l.stop(); err != nil {
		t.Fatal(err)
	}
	draft := p.snapshot.ClipVersion
	if result := widgetLibraryRequest(t, p, "editClip", map[string]any{"token": draft, "revision": p.snapshot.Revision, "id": id, "clip": map[string]any{"title": "Renamed"}}); result["recordingMutationOK"] != true {
		t.Fatal(result)
	}
	for _, token := range []string{"", draft} {
		if result := widgetLibraryRequest(t, p, "editClip", map[string]any{"token": token, "revision": p.snapshot.Revision, "id": id, "clip": map[string]any{"title": "Stale"}}); result["recordingMutationOK"] != false {
			t.Fatal("stale rename accepted", result)
		}
	}
	if result := widgetLibraryRequest(t, p, "removeClip", map[string]any{"revision": p.snapshot.Revision, "id": id}); result["recordingMutationOK"] != true {
		t.Fatal(result)
	}
	if _, err := os.Stat(r["path"].(string)); err != nil {
		t.Fatal(err)
	}
}

// Generate 1.11-style mono Ogg Opus once, then exercise the widget restore
// and playback commands with no subprocesses available on PATH.
func TestWidgetLibraryLegacyExport(t *testing.T) {
	requireRecorder(t)
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("legacy fixture generation requires FFmpeg")
	}
	base := t.TempDir()
	folder := filepath.Join(base, "Music")
	dir := filepath.Join(base, "yakker")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(folder, 0700))
	must(os.MkdirAll(dir, 0700))
	audio := filepath.Join(folder, "saved.opus")
	if output, err := exec.Command(ffmpeg, "-nostdin", "-v", "error", "-f", "lavfi", "-i", "sine=duration=15:sample_rate=48000", "-ac", "1", "-c:a", "libopus", "-page_duration", "200000", audio).CombinedOutput(); err != nil {
		t.Fatal(err, string(output))
	}
	info, err := os.Stat(audio)
	must(err)
	now := time.Now().UTC()
	saved := recording.Recording{ID: "saved", ScheduleID: "weekday", Label: "Saved", StationID: "test", StationName: "Radio", PlannedStart: now.Add(-time.Hour).Format(time.RFC3339), PlannedEnd: now.Format(time.RFC3339), Status: "complete", Folder: folder, Filename: "saved.opus", DurationSeconds: 15, ResumePosition: 3, Bytes: info.Size()}
	settings := recording.Settings{Folder: folder, StorageCapBytes: 5 << 30, FreeSpaceReserveBytes: 1 << 30, Concurrency: 3}
	raw, err := json.Marshal(map[string]any{"version": 1, "revision": 1, "settings": settings, "schedules": []recording.Schedule{}, "recordings": []recording.Recording{saved}, "seen": map[string]bool{}, "ruleFrom": map[string]string{}, "cursor": now.Format(time.RFC3339)})
	must(err)
	must(os.WriteFile(filepath.Join(dir, "recordings.json"), raw, 0600))
	legacy, err := recording.Open(recording.Config{DataDir: dir, DefaultFolder: folder})
	must(err)
	t.Cleanup(func() { legacy.Close() })
	must(legacy.AddBookmark("saved", recording.Bookmark{Name: "Intro", Position: 2}))
	clip := filepath.Join(folder, "excerpt.opus")
	data, err := os.ReadFile(audio)
	must(err)
	must(os.WriteFile(clip, data, 0600))
	must(legacy.AddClip(recording.Clip{Title: "Excerpt", Path: clip, DurationSeconds: 15, StationName: "Radio"}))
	date := now.Add(7 * 24 * time.Hour).Format("2006-01-02")
	must(legacy.UpsertSchedule(legacy.Snapshot().Revision, recording.Schedule{Label: "One off", Kind: "once", Date: date, StationID: "test", StationName: "Radio", StreamURL: "http://127.0.0.1:1/stream", StartTime: "12:00", EndTime: "13:00", Timezone: "UTC", Enabled: true}))
	export := filepath.Join(base, "export.json")
	must(legacy.MetadataExport(export))
	must(legacy.Close())
	t.Setenv("PATH", t.TempDir())
	p := testPanel(t)
	mutate := func(action string, req map[string]any) {
		t.Helper()
		req["revision"] = p.snapshot.Revision
		if result := widgetLibraryRequest(t, p, action, req); result["recordingMutationOK"] != true {
			t.Fatalf("%s: %+v", action, result)
		}
	}
	mutate("metadataPreview", map[string]any{"path": export})
	preview := p.snapshot.Metadata.Preview
	if preview == nil || preview.Clips != 1 || preview.Bookmarks != 1 || preview.Recordings != 1 || preview.Schedules != 1 || len(p.snapshot.Recordings) != 0 {
		t.Fatal("invalid preview", preview)
	}
	mutate("metadataRestore", map[string]any{"token": preview.Token})
	if len(p.snapshot.Schedules) != 1 || p.snapshot.Schedules[0].Enabled || !p.snapshot.Recordings[0].Playable || !p.snapshot.Clips[0].Playable {
		t.Fatal(p.snapshot)
	}
	clipID := p.snapshot.Clips[0].ID
	mutate("removeBookmark", map[string]any{"id": "saved", "bookmark": map[string]any{"id": p.snapshot.Recordings[0].Bookmarks[0].ID}})
	mutate("addBookmark", map[string]any{"id": "saved", "bookmark": map[string]any{"name": "Chapter", "position": 4.0}})
	if marks := p.snapshot.Recordings[0].Bookmarks; len(marks) != 1 || marks[0].Name != "Chapter" {
		t.Fatal(marks)
	}
	state := widgetLibraryRequest(t, p, "playRecording", map[string]any{"id": "saved"})
	if pos := state["position"].(float64); pos < 3 || pos > 4 {
		t.Fatal("resume", pos)
	}
	state = widgetLibraryRequest(t, p, "playRecording", map[string]any{"id": "saved", "position": 4.0})
	if pos := state["position"].(float64); pos < 4 || pos > 5 {
		t.Fatal("bookmark", pos)
	}
	result := widgetLibraryRequest(t, p, "saveClip", map[string]any{"start": 1.0, "end": 4.0, "source": float64(p.widgetSource()), "path": filepath.Join(base, "trim.opus")})
	if result["clipInLibrary"] != true {
		t.Fatal(result)
	}
	state = widgetLibraryRequest(t, p, "playClip", map[string]any{"id": clipID})
	if state["playingClip"] != true {
		t.Fatal(state)
	}
}
