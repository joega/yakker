package radio

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
)

func TestRealMPVClipExportsLiveAndSavedAudio(t *testing.T) {
	if os.Getenv("YAKKER_TEST_REAL_MPV") != "1" {
		t.Skip("set YAKKER_TEST_REAL_MPV=1 for clip integration")
	}
	for _, tool := range []string{"mpv", "ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatal(err)
		}
	}
	url, active := recordingAudioServer(t)
	base := tempDir(t)
	stations := filepath.Join(base, "stations.json")
	media, dataDir := filepath.Join(base, "audio"), filepath.Join(base, "data")
	for _, dir := range []string{media, dataDir} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON := func(path string, value any) {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON(stations, []Station{{"id": "fixture", "name": "Fixture", "subtitle": "Local audio", "streamUrl": url}})
	now := time.Now().UTC()
	source := filepath.Join(media, "test-clip.opus")
	// Different frequencies distinguish the requested interval from the
	// beginning of the saved recording.
	args := []string{"-hide_banner", "-v", "error", "-f", "lavfi", "-i", "sine=f=440:d=3",
		"-f", "lavfi", "-i", "sine=f=880:d=4", "-filter_complex", "[0:a][1:a]concat=n=2:v=0:a=1",
		"-c:a", "libopus", source}
	if log, err := exec.CommandContext(t.Context(), "ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("saved recording fixture: %v %s", err, log)
	}
	original, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	writeJSON(filepath.Join(dataDir, "recordings.json"), map[string]any{
		"version": 1, "revision": 1, "settings": recording.Settings{Folder: media, StorageCapBytes: 1 << 30, Concurrency: 1},
		"cursor": now, "seen": map[string]bool{}, "ruleFrom": map[string]string{}, "schedules": []recording.Schedule{},
		"recordings": []recording.Recording{{ID: "test-clip", ScheduleID: "fixture-rule", StationID: "fixture", StationName: "Fixture",
			Label: "Two tones", Status: "complete", Folder: media, Filename: filepath.Base(source), DurationSeconds: 7,
			PlannedStart: now.Add(-7 * time.Second).Format(time.RFC3339Nano), PlannedEnd: now.Format(time.RFC3339Nano)}},
	})

	h := newHarness(t, Config{
		StationFile: stations, MPV: "mpv", MPVArgs: []string{"--ao=null"}, DVRWindow: 15 * time.Second,
		DVRPollInterval: 100 * time.Millisecond, RecordingConfig: &recording.Config{DataDir: dataDir, DefaultFolder: media},
	}, false)
	h.play()
	live := h.wait(func(s Status) bool { return s.ClipSource > 0 && s.DVR && s.BufferEnd-s.BufferStart > 4 })
	start := live.BufferStart + .75
	waveform := func(state Status, position float64) *clipWaveform {
		t.Helper()
		serial := h.send("clipWaveform", "source", state.ClipSource, "position", position)
		wave := h.wait(func(s Status) bool { return s.ClipWaveform != nil && s.ClipWaveform.Serial == serial }).ClipWaveform
		if len(wave.Peaks) != 160 || wave.First > position || wave.Last < position || wave.Last-wave.First > 8 || wave.Error != "" {
			t.Fatalf("invalid waveform around %.3f: %+v", position, wave)
		}
		for _, peak := range wave.Peaks {
			if peak > 500 {
				return wave
			}
		}
		t.Fatal("waveform discarded the audio")
		return nil
	}
	waveform(live, start)
	serial := h.send("previewClip", "source", live.ClipSource, "start", start, "end", start+2)
	h.wait(func(s Status) bool { return s.Serial == serial && s.ClipPreview })
	serial = h.send("stopClipPreview")
	h.wait(func(s Status) bool { return s.Serial == serial && !s.ClipPreview && s.Paused })
	target := live.BufferEnd - 1
	h.send("seek", "value", target)
	serial = h.send("clipPlayhead", "source", live.ClipSource)
	rewound := h.wait(func(s Status) bool { return s.ClipPlayhead != nil && s.ClipPlayhead.Serial == serial }).ClipPlayhead
	if rewound.Error != "" || math.Abs(rewound.Position-target) > .5 {
		t.Fatalf("live clip immediately after a seek used the old playhead: %+v", rewound)
	}

	export := func(state Status, start, end float64, dest string) Status {
		t.Helper()
		serial := h.send("saveClip", "source", state.ClipSource, "start", start, "end", end, "path", dest)
		return h.wait(func(s Status) bool { return s.ClipSaveSerial == serial && !s.ClipBusy })
	}
	livePath := filepath.Join(base, "rewind.opus")
	if s := export(live, start, start+2, livePath); !s.ClipSaved || !s.ClipInLibrary || len(s.Recordings.Clips) != 1 || s.Recordings.Clips[0].SourceRecordingID != "" {
		t.Fatal("live clip failed", s.ClipError)
	}
	verifyClipTone(t, livePath, 440, 2)
	if active.Load() != 1 {
		t.Fatal("clipping changed the active live HTTP connection")
	}

	serial = h.send("playRecording", "id", "test-clip")
	saved := h.wait(func(s Status) bool {
		return s.Serial == serial && s.State == "playing" && s.PlaybackKind == "recording" && s.Duration > 6
	})
	wave := waveform(saved, 2)
	if wave.First != 0 || wave.Last != 6 {
		t.Fatalf("waveform did not zoom around the marker: %.3f–%.3f", wave.First, wave.Last)
	}
	serial = h.send("previewClipEdge", "source", saved.ClipSource, "position", 2)
	h.wait(func(s Status) bool { return s.Serial == serial && s.ClipEdgePreview && !s.Paused })
	stopped := h.wait(func(s Status) bool { return s.Serial == serial && !s.ClipPreview && s.Paused })
	if math.Abs(stopped.Position-4) > .35 || stopped.ClipSource != saved.ClipSource {
		t.Fatalf("edge preview did not pause near 4 seconds: %.3f", stopped.Position)
	}
	serial = h.send("clipPlayhead", "source", saved.ClipSource)
	anchor := h.wait(func(s Status) bool { return s.ClipPlayhead != nil && s.ClipPlayhead.Serial == serial }).ClipPlayhead
	if anchor.Error != "" || anchor.First != 0 || anchor.Last < 6 || math.Abs(anchor.Position-stopped.Position) > .2 {
		t.Fatalf("incorrect playhead: %+v", anchor)
	}
	h.send("seekRecording", "value", 1.5)
	serial = h.send("clipPlayhead", "source", saved.ClipSource)
	anchor = h.wait(func(s Status) bool { return s.ClipPlayhead != nil && s.ClipPlayhead.Serial == serial }).ClipPlayhead
	if anchor.Error != "" || math.Abs(anchor.Position-1.5) > .25 {
		t.Fatalf("clip immediately after a seek used the old playhead: %+v", anchor)
	}
	savedPath := filepath.Join(base, "quote.opus")
	if s := export(live, 4, 6, savedPath); s.ClipSaved || !strings.Contains(s.ClipError, "source changed") {
		t.Fatal("stale clip source was accepted", s.ClipError)
	}
	clipStatus := export(saved, 4, 6, savedPath)
	if !clipStatus.ClipSaved || !clipStatus.ClipInLibrary {
		t.Fatal("saved recording clip failed", clipStatus.ClipError)
	}
	var clip recording.Clip
	for _, item := range clipStatus.Recordings.Clips {
		if item.Title == "quote" {
			clip = item
		}
	}
	if clip.SourceRecordingID != "test-clip" || clip.SourceStart != 4 || clip.SourceTitle != "Two tones" || !clip.Playable || clip.Path != "" {
		t.Fatalf("wrong clip provenance: %+v", clip)
	}
	verifyClipTone(t, savedPath, 880, 2)
	if s := export(saved, 0, 2, savedPath); s.ClipSaved || !strings.Contains(s.ClipError, "already exists") {
		t.Fatal("existing clip was overwritten", s.ClipError)
	}
	verifyClipTone(t, savedPath, 880, 2)
	if after, err := os.ReadFile(source); err != nil || !bytes.Equal(original, after) {
		t.Fatal("clipping changed the saved recording", err)
	}
	serial = h.send("playClip", "id", clip.ID)
	h.wait(func(s Status) bool {
		return s.Serial == serial && s.PlayingClip && s.RecordingID == clip.ID && s.State == "playing"
	})
	serial = h.send("playRecording", "id", clip.SourceRecordingID, "position", clip.SourceStart)
	originalStatus := h.wait(func(s Status) bool {
		return s.Serial == serial && !s.PlayingClip && s.RecordingID == clip.SourceRecordingID && s.State == "playing" && s.Position >= 3.8 && s.Position < 5
	})
	serial = h.send("addBookmark", "revision", originalStatus.Recordings.Revision, "id", clip.SourceRecordingID,
		"bookmark", recording.Bookmark{Name: "Second tone", Position: clip.SourceStart})
	marked := h.wait(func(s Status) bool { return s.RecordingMutationSerial == serial })
	if !marked.RecordingMutationOK || len(marked.Recordings.Recordings[0].Bookmarks) != 1 {
		t.Fatal("bookmark did not save", marked.RecordingError)
	}
}

func verifyClipTone(t *testing.T, path string, expectedHz, seconds int) {
	t.Helper()
	const hz = 16000
	decoded, err := exec.CommandContext(t.Context(), "ffmpeg", "-v", "error", "-xerror", "-i", path,
		"-ac", "1", "-ar", "16000", "-f", "s16le", "-").Output()
	if err != nil {
		t.Fatal("decoding exported clip", err)
	}
	length := len(decoded) / 2
	if math.Abs(float64(length)/hz-float64(seconds)) > .12 {
		t.Fatalf("clip contains %.3f seconds, wanted %d", float64(length)/hz, seconds)
	}
	crossings := 0
	for i := hz / 5; i < hz+hz/5; i++ {
		previous := int16(binary.LittleEndian.Uint16(decoded[2*i-2:]))
		current := int16(binary.LittleEndian.Uint16(decoded[2*i:]))
		if previous <= 0 && current > 0 {
			crossings++
		}
	}
	if math.Abs(float64(crossings-expectedHz)) > 8 {
		t.Fatalf("clip contains the wrong audio: measured %d Hz, wanted %d Hz", crossings, expectedHz)
	}
}
