//go:build gio && fullrewind

package main

import (
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
)

// Accelerated capacity check. Use the fullrewind tag to exercise the full
// disk ring without adding a half-hour of audio to every desktop test run.
func TestRetroFullBuffer(t *testing.T) {
	p := rewindFixture(t, 1800)
	_, pos, _ := p.stats()
	p.p.SeekFrames(1800*sampleRate - pos)
	q, err := p.r.station(".")
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	_, err = p.startRetro(recording.Request{Schedule: &q, Minutes: 1, Revision: p.snapshot.Revision}, -1, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("Record accepted in", time.Since(started))
	if err = p.liveAction("quickSave", -1); err != nil {
		t.Fatal(err)
	}
	if len(p.snapshot.Clips) != 1 || !p.snapshot.Clips[0].Playable || p.snapshot.Clips[0].DurationSeconds != 1800 {
		t.Fatal(p.snapshot.Clips)
	}
	t.Log("Clip bytes", p.snapshot.Clips[0].Bytes, "after", time.Since(started))
	if err = p.p.Append(make([]int16, 2*sampleRate)); err != nil {
		t.Fatal(err)
	}
	if err = p.r.manager.StopRecording(p.snapshot.Revision, p.snapshot.Recordings[0].ID); err != nil {
		t.Fatal(err)
	}
	for time.Since(started) < 2*time.Minute {
		if err = p.refresh(); err != nil {
			t.Fatal(err)
		}
		r := p.snapshot.Recordings[0]
		if r.Status != "recording" {
			if !r.Playable || r.DurationSeconds != 1801 {
				t.Fatal(r)
			}
			t.Log("Recording bytes", r.Bytes, "after", time.Since(started))
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("recording failed to finish")
}
