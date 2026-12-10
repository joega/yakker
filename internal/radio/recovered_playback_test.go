package radio

import (
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
)

func TestRealMPVContinuesRecoveredPartsAndPersistsResume(t *testing.T) {
	if os.Getenv("YAKKER_TEST_REAL_MPV") != "1" {
		t.Skip("set YAKKER_TEST_REAL_MPV=1 for recording playback integration")
	}
	base := tempDir(t)
	data, media := filepath.Join(base, "data"), filepath.Join(base, "audio")
	for _, dir := range []string{data, media} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	firstFile := filepath.Join(media, "part-one.opus")
	cmd := exec.CommandContext(t.Context(), "ffmpeg", "-v", "error", "-f", "lavfi", "-i",
		"sine=frequency=440:duration=5", "-c:a", "libopus", firstFile)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate playback fixture: %v %s", err, out)
	}
	audio, err := os.ReadFile(firstFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"part-three", "other-show"} {
		if err := os.WriteFile(filepath.Join(media, id+".opus"), audio, 0600); err != nil {
			t.Fatal(err)
		}
	}

	now := time.Now().UTC()
	planned := now.Add(-2 * time.Hour)
	part := func(id, parent string, planned, started time.Time) recording.Recording {
		return recording.Recording{ID: id, ParentID: parent, ScheduleID: "fixture", StationID: "wbz-fm",
			StationName: "Local test station", Label: "Morning show", Status: "partial",
			PlannedStart: planned.Format(time.RFC3339), PlannedEnd: planned.Add(time.Minute).Format(time.RFC3339),
			StartedAt: started.Format(time.RFC3339), EndedAt: started.Add(5 * time.Second).Format(time.RFC3339),
			Folder: media, Filename: id + ".opus", DurationSeconds: 5, Bytes: int64(len(audio))}
	}
	first := part("part-one", "", planned, planned)
	missing := part("part-two", first.ID, planned, planned.Add(10*time.Second))
	last := part("part-three", missing.ID, planned, planned.Add(20*time.Second))
	other := part("other-show", "", planned.Add(time.Hour), planned.Add(time.Hour))
	last.ResumePosition = 2.75 // An earlier attempt must not skip audio on automatic advance.
	last.LastPlayedAt = planned.Add(2 * time.Minute).Format(time.RFC3339)
	settings := recording.Settings{Folder: media, StorageCapBytes: 1 << 30, Concurrency: 1}
	index, err := json.Marshal(map[string]any{
		"version": 1, "revision": 1, "settings": settings, "cursor": now, "schedules": []recording.Schedule{},
		"recordings": []recording.Recording{last, other, missing, first},
		"seen":       map[string]bool{}, "ruleFrom": map[string]string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "recordings.json"), index, 0600); err != nil {
		t.Fatal(err)
	}
	stations := filepath.Join(base, "stations.json")
	if err := os.WriteFile(stations, []byte(`[{"id":"wbz-fm","name":"Local test station","subtitle":"Local audio","streamUrl":"http://127.0.0.1:1/fixture"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	var clock atomic.Int64
	clock.Store(now.UnixNano())
	cfg := Config{StationFile: stations, MPV: "mpv", MPVArgs: []string{"--ao=null"}, DVRPollInterval: 100 * time.Millisecond,
		Now:             func() time.Time { return time.Unix(0, clock.Load()) },
		RecordingConfig: &recording.Config{DataDir: data, DefaultFolder: media}}
	h := newHarness(t, cfg, false)
	if snapshot := h.barrier().Recordings; snapshot == nil || len(snapshot.Recordings) != 4 || !snapshot.Available {
		t.Fatalf("could not load recovered show fixture: %+v", snapshot)
	}
	start := func(id string, fromStart bool) Status {
		serial := h.send("playRecording", "id", id, "fromStart", fromStart)
		return h.wait(func(s Status) bool { return s.Serial == serial && s.State == "playing" && s.RecordingID == id })
	}
	partState := func(s Status, id string) recording.Recording {
		t.Helper()
		for _, p := range s.Recordings.Recordings {
			if p.ID == id {
				return p
			}
		}
		t.Fatalf("recording %s disappeared", id)
		return recording.Recording{}
	}

	initial := start(first.ID, true)
	h.send("speed", "value", 1.5)
	h.send("sleepTimer", "minutes", 5)
	h.send("seekRecording", "value", initial.Duration-.35)
	continued := h.wait(func(s Status) bool { return s.RecordingID == last.ID && s.State == "playing" })
	if !continued.ContinuedRecording || continued.PlaybackSpeed != 1.5 || continued.SleepRemaining == 0 ||
		continued.Position >= 1 || !partState(continued, first.ID).PlaybackCompleted ||
		partState(continued, last.ID).ResumePosition != 0 {
		t.Fatalf("continuation did not carry speed and sleep timer or restart the next part: %+v", continued)
	}
	h.send("seekRecording", "value", 2)
	h.wait(func(s Status) bool { return s.RecordingID == last.ID && s.Position >= 1.9 && s.Position < 2.6 })
	h.send("quit")
	select {
	case err := <-h.done:
		h.done <- err
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("controller did not exit")
	}

	h = newHarness(t, cfg, false)
	reopened := h.barrier()
	resume := partState(reopened, last.ID)
	finishedAt, _ := time.Parse(time.RFC3339Nano, partState(reopened, first.ID).LastPlayedAt)
	resumedAt, _ := time.Parse(time.RFC3339Nano, resume.LastPlayedAt)
	if math.Abs(resume.ResumePosition-2) > .7 || resume.PlaybackCompleted ||
		finishedAt.IsZero() || !resumedAt.After(finishedAt) {
		t.Fatalf("reopened show lost the last part or position: %+v", resume)
	}
	start(last.ID, false)
	h.wait(func(s Status) bool { return s.RecordingID == last.ID && s.Position >= 1.8 && s.Position < 3 })
	serial := h.send("seekRecording", "value", 4.8)
	ended := h.wait(func(s Status) bool { return s.Serial == serial && s.State == "stopped" })
	if ended.RecordingID != last.ID || !partState(ended, last.ID).PlaybackCompleted {
		t.Fatalf("played beyond the episode or lost its completion: %+v", ended)
	}

	start(first.ID, true)
	h.send("pause")
	h.wait(func(s Status) bool { return s.State == "paused" })
	h.send("seekRecording", "value", 4.5)
	nearEnd := h.wait(func(s Status) bool { return s.Paused && s.Position > 4 })
	stopped := h.stop()
	saved := partState(stopped, first.ID)
	if stopped.RecordingID != first.ID || stopped.Wanted || saved.PlaybackCompleted ||
		math.Abs(saved.ResumePosition-nearEnd.Position) > .25 {
		t.Fatalf("explicit Stop advanced or marked an unfinished part complete: %+v", stopped)
	}

	start(first.ID, true)
	serial = h.send("sleepTimer", "minutes", 1)
	h.wait(func(s Status) bool { return s.Serial == serial && s.SleepRemaining == 60 })
	clock.Store(now.Add(time.Minute).UnixNano())
	h.send("seekRecording", "value", 4.9)
	asleep := h.wait(func(s Status) bool { return !s.Wanted && s.State == "stopped" })
	if asleep.RecordingID != first.ID || asleep.SleepRemaining != 0 || asleep.ContinuedRecording {
		t.Fatalf("sleep expiration advanced playback: %+v", asleep)
	}
}
