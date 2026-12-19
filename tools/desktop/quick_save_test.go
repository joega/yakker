//go:build gio

package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

func TestQuickSaveHeardAudio(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	src, err := engine.New(60)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	if err := src.UseDiskHistory(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	p.p = src
	// End the tone at the paused playhead. An export anchored to the
	// incoming edge would end with four seconds of unheard silence.
	pcm := make([]int16, 36*sampleRate*2)
	for i := 0; i < 32*sampleRate*2; i++ {
		pcm[i] = int16(12000 * math.Sin(440*math.Pi*float64(i)/sampleRate))
	}
	if err := src.Append(pcm); err != nil {
		t.Fatal(err)
	}
	src.Pause(true)
	p.paused = true
	_, cursor, _ := src.Stats()
	src.SeekFrames(32*sampleRate - cursor)
	p.events = make(chan func(), 2)
	defer p.handoff.Wait()
	if err := p.quickSave(); err != nil {
		t.Fatal(err)
	}
	if !p.quick.Busy || p.quick.Serial == 0 || p.quickSave() == nil {
		t.Fatal("duplicate export accepted", p.quick)
	}
	started := p.quick.Serial
	p.handoff.Wait()
	(<-p.events)()
	if p.quick.Busy || p.quick.Failed || p.quick.Serial <= started || p.quick.Message == "" || p.cut != nil {
		t.Fatal("missing standalone completion", p.quick)
	}
	if _, cursor, _ := src.Stats(); cursor != 32*sampleRate || !p.paused {
		t.Fatal("quick save moved playback", cursor)
	}
	if len(p.snapshot.Clips) != 1 {
		t.Fatal(p.snapshot.Clips)
	}
	c := p.snapshot.Clips[0]
	if c.DurationSeconds != 30 || c.StationName != "Radio" || !c.Playable {
		t.Fatal(c)
	}
	path, err := p.l.path(c.ID, true)
	if err != nil || filepath.Dir(path) != p.snapshot.Settings.Folder {
		t.Fatal(path, err)
	}
	file, err := engine.OpenSaved(path, 30*sampleRate)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := file.SeekFrames(29 * sampleRate); err != nil {
		t.Fatal(err)
	}
	samples := make([]int16, sampleRate)
	if _, err := file.ReadPCM(samples); err != nil || engine.Peak(samples) < 1000 {
		t.Fatal("clip did not end at the heard position", err)
	}
	if err := p.l.play(c.ID, true, true); err != nil {
		t.Fatal(err)
	}
	if err := p.quickSave(); err == nil {
		t.Fatal("saved playback accepted as live")
	}
}

func TestQuickSaveTemporaryHistoryAndFailures(t *testing.T) {
	requireRecorder(t)
	p := testPanel(t)
	if p.quickSave() == nil {
		t.Fatal("stopped playback accepted")
	}
	src, err := engine.New(5)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	p.p = src
	if err := src.Append(make([]int16, 4*sampleRate*2)); err != nil {
		t.Fatal(err)
	}
	_, cursor, _ := src.Stats()
	src.SeekFrames(3*sampleRate - cursor)
	p.bufferMinutes, p.liveOnly = -1, true
	if p.quickSave() == nil {
		t.Fatal("live-only audio accepted")
	}
	p.liveOnly = false
	p.historyFloor = 3*sampleRate - sampleRate/4
	if p.quickSave() == nil {
		t.Fatal("accepted less than half a second before the cursor")
	}
	p.historyFloor = 2 * sampleRate
	folder := p.snapshot.Settings.Folder
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	// Change the backend folder without refreshing the panel, just as a
	// split GUI can do while the tray owner skips its library polls.
	setFolder := func(path string) {
		t.Helper()
		state, err := p.l.snapshot()
		if err != nil {
			t.Fatal(err)
		}
		state.Settings.Folder = path
		if _, err := p.l.backend.Request(recording.Request{Action: "recordingSettings", Revision: state.Revision, Settings: &state.Settings}); err != nil {
			t.Fatal(err)
		}
	}
	setFolder(blocked)
	if p.quickSave() == nil || !p.quick.Failed || p.quick.Busy || len(p.snapshot.Clips) != 0 {
		t.Fatal("export failure lost", p.quick)
	}
	if data, err := os.ReadFile(blocked); err != nil || string(data) != "keep" {
		t.Fatal("existing file changed", err)
	}
	setFolder(folder)
	for range 2 {
		if err := p.quickSave(); err != nil {
			t.Fatal(err)
		}
	}
	clips := p.snapshot.Clips
	if p.quick.Failed || len(clips) != 2 || clips[0].DurationSeconds != 1 || clips[1].DurationSeconds != 1 || clips[0].Title == clips[1].Title {
		t.Fatal("short buffer export or repeat failed", p.quick, clips)
	}
}
