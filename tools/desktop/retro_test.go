//go:build gio

package main

import (
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

func rewindFixture(t *testing.T, seconds int) *panel {
	t.Helper()
	requireRecorder(t)
	p := testPanel(t)
	src, err := engine.New(seconds + 5)
	if err != nil {
		t.Fatal(err)
	}
	p.p = src
	p.halt = src.Close
	if err = src.UseDiskHistory(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	pcm := make([]int16, 2*sampleRate)
	for i := range pcm {
		pcm[i] = int16(10000 * math.Sin(440*math.Pi*float64(i)/sampleRate))
	}
	for range seconds {
		if err = src.Append(pcm); err != nil {
			t.Fatal(err)
		}
	}
	src.Pause(true)
	p.paused = true
	return p
}

func checkRetro(t *testing.T, p *panel) {
	t.Helper()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	seek := func(sec int64) { _, pos, _ := p.stats(); p.p.SeekFrames(sec*sampleRate - pos) }
	seek(6)
	must(p.liveAction("markLive", 0))
	must(p.renameLive(1, "Second"))
	seek(2)
	must(p.liveAction("markLive", 0))
	must(p.renameLive(2, "Opening"))
	if p.renameLive(3, "stale") == nil || p.renameLive(2, "a\nb") == nil {
		t.Fatal("invalid rename accepted")
	}
	station, err := p.r.station(".")
	must(err)
	q := recording.Request{Schedule: &station, Revision: p.snapshot.Revision, Minutes: 1}
	if _, err = p.startRetro(q, 300, 1); err == nil {
		t.Fatal("conflicting starts")
	}
	if _, err = p.startRetro(q, 0, 33); err == nil {
		t.Fatal("expired mark")
	}
	_, err = p.startRetro(q, 0, 2)
	must(err)
	if _, err = p.startRetro(q, 300, 0); err == nil {
		t.Fatal("stale revision accepted")
	}
	must(p.p.Append(make([]int16, 2*sampleRate)))
	must(p.refresh())
	if len(p.snapshot.Recordings) != 1 {
		t.Fatal(p.snapshot.Recordings)
	}
	id := p.snapshot.Recordings[0].ID
	_, err = p.r.backend.Request(recording.Request{Action: "stopRecording", ID: id, Revision: p.snapshot.Revision})
	must(err)
	deadline := time.Now().Add(10 * time.Second)
	for {
		must(p.refresh())
		r := p.snapshot.Recordings[0]
		if r.Status != "recording" {
			if !r.Playable || r.DurationSeconds != 7 || len(r.Bookmarks) != 2 || r.Bookmarks[0].Name != "Opening" || r.Bookmarks[0].Position != 0 || r.Bookmarks[1].Position != 4 || r.Bookmarks[1].Name != "Second" {
				t.Fatalf("bad buffered recording: %+v", r)
			}
			path, e := p.l.path(id, false)
			must(e)
			file, e := engine.OpenSaved(path, 7*sampleRate)
			must(e)
			defer file.Close()
			buf := make([]int16, sampleRate/2)
			for _, sec := range []int64{5, 6} {
				must(file.SeekFrames(sec*sampleRate + sampleRate/2))
				_, e = file.ReadPCM(buf)
				must(e)
				if (engine.Peak(buf) > 1000) != (sec == 5) {
					t.Fatal("prefix/tail mismatch", sec)
				}
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("recording did not finish")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestRetroFromBookmark(t *testing.T) {
	p := rewindFixture(t, 8)
	checkRetro(t, p)
	folder := p.snapshot.Settings.Folder
	if err := p.r.manager.Close(); err != nil {
		t.Fatal(err)
	}
	m, err := recording.Open(recording.Config{DataDir: filepath.Dir(folder), DefaultFolder: folder, Backend: &engine.Recorder{}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	recordings := m.Snapshot().Recordings
	if len(recordings) != 1 || len(recordings[0].Bookmarks) != 2 || recordings[0].Bookmarks[1].Name != "Second" {
		t.Fatalf("live bookmarks lost after restart: %+v", recordings)
	}
}

func TestQuickSaveRangeAndAll(t *testing.T) {
	p := rewindFixture(t, 125)
	_, pos, _ := p.stats()
	p.p.SeekFrames(122*sampleRate - pos)
	if err := p.liveAction("markLive", 0); err != nil {
		t.Fatal(err)
	}
	if p.liveAction("saveMark", 1) == nil {
		t.Fatal("zero length accepted")
	}
	p.p.SeekFrames(sampleRate)
	p.QuickSeconds = 2
	for _, tc := range []struct {
		action string
		value  int64
		want   float64
	}{{"saveMark", 1, 1}, {"quickSave", 0, 2}, {"quickSave", -1, 123}} {
		if err := p.liveAction(tc.action, tc.value); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, c := range p.snapshot.Clips {
			if c.DurationSeconds == tc.want && c.Playable {
				found = true
			}
		}
		if !found {
			t.Fatal(tc, p.snapshot.Clips)
		}
	}
	if p.liveAction("quickSave", 1801) == nil || p.liveAction("quickSave", -2) == nil {
		t.Fatal("invalid duration accepted")
	}
}
