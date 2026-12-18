//go:build gio && !yakker_portable

package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

// Start the extracted app on an existing private library. Its real GUI plays
// and seeks while the scheduler captures a second connection. Closing the
// app during capture must publish retained audio before releasing the lock.
func TestMacPackagedSession(t *testing.T) {
	exe := os.Getenv("YAKKER_MAC_EXE")
	if exe == "" {
		t.Skip("requires packaged app")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	home := filepath.Join(t.TempDir(), "Mac café 音声")
	must(os.Mkdir(home, 0700))
	t.Setenv("HOME", home)
	support := filepath.Join(home, "Library", "Application Support")
	path, err := recording.DataDirectory("")
	must(err)
	if filepath.Dir(path) != support {
		t.Fatalf("unexpected data location %q", path)
	}
	server := desktopRadioFixture(t)
	defer server.Close()
	url := server.URL + "/radio.mp3"
	st := station{"fixture", "Test stream", url}
	r, err := openRecorder(t.Context(), "", []station{st}, st, false, false)
	must(err)
	defer func() {
		if r != nil {
			_ = r.close()
		}
	}()
	dir := filepath.Join(support, "yakker-go")
	library := r.manager.Snapshot()
	folder := filepath.Join(home, "Library", "Radio café")
	must(os.MkdirAll(folder, 0700))
	settings := library.Settings
	settings.Folder = folder
	must(r.manager.SetSettings(library.Revision, settings))
	prefPath := filepath.Join(dir, "desktop.json")
	// The benchmark tunes the fixture. A change from a custom station makes
	// it write settings, so a failed restore cannot masquerade as a pass.
	raw := []byte(`{"Listening":{"Station":"custom-ci","Volume":34,"Muted":false,"Theme":2},"Buffer":15,"Minutes":20,"Favorites":{"custom-ci":true},"Custom":[{"ID":"custom-ci","Name":"Café","StreamURL":"https://example.invalid/radio"}]}`)
	must(recording.ReplacePrivateFile(prefPath, raw))
	at := time.Now().UTC().Truncate(time.Second).Add(5 * time.Second)
	start := at.Truncate(time.Minute).Add(time.Minute)
	rule := recording.Schedule{Kind: "once", Date: start.Format(time.DateOnly), Label: "Yakker CI", StationID: st.ID, StationName: st.Name, StreamURL: url, Enabled: true, Timezone: "UTC", StartTime: start.Format("15:04"), EndTime: start.Add(time.Minute).Format("15:04"), PreRollSeconds: int(start.Sub(at) / time.Second)}
	must(r.manager.UpsertSchedule(r.manager.Snapshot().Revision, rule))
	must(r.close())
	r = nil
	ctx, cancel := context.WithTimeout(t.Context(), 75*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-data", support, "-bench", "-stream", url, "-null")
	cmd.Env = append(os.Environ(), "YAKKER_MAC_BENCH_QUIT=1")
	out, err := cmd.CombinedOutput()
	t.Logf("packaged playback\n%s", out)
	must(err)
	if !strings.Contains(string(out), "PHASE 3 rendered=") {
		t.Fatal("app exited before rewind and close")
	}
	b, err := recording.ReadPrivateFile(prefPath, maxPreferencesBytes)
	must(err)
	var prefs preferences
	must(json.Unmarshal(b, &prefs))
	if prefs.Listening == nil || *prefs.Listening != (listeningPreferences{Station: "fixture", Volume: 34, Theme: 2}) || prefs.Buffer != 15 || prefs.Minutes != 20 || !prefs.Favorites["custom-ci"] || len(prefs.Custom) != 1 {
		t.Fatalf("app lost preferences: %+v", prefs)
	}
	// Inspect the committed index before another scheduler can recover it.
	var saved struct{ Recordings []recording.Recording }
	b, err = os.ReadFile(filepath.Join(dir, "recordings.json"))
	must(err)
	must(json.Unmarshal(b, &saved))
	if len(saved.Recordings) != 1 {
		t.Fatalf("expected one scheduled capture, got %+v", saved.Recordings)
	}
	item := saved.Recordings[0]
	if item.Status != "partial" || item.DurationSeconds < 5 || item.Folder != folder || filepath.Ext(item.Filename) != ".opus" {
		t.Fatalf("unfinished capture %+v", item)
	}
	audio, err := engine.OpenSaved(filepath.Join(folder, item.Filename), int64(item.DurationSeconds*sampleRate+0.5))
	must(err)
	defer audio.Close()
	_, err = audio.Freeze(ctx, 0, sampleRate)
	must(err)
	t.Logf("retained %.2fs scheduled audio (%d bytes)", item.DurationSeconds, item.Bytes)
}
