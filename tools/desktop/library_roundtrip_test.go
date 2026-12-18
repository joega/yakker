//go:build gio && !yakker_portable && (linux || darwin)

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// Exercise both clip sources through the actual session, native codecs,
// timed silent output and a library reopened after all handles are closed.
func TestDesktopLibraryRoundTrip(t *testing.T) {
	fixture := os.Getenv("YAKKER_MP3")
	if fixture == "" {
		t.Skip("provide a 128 kb/s MP3 loopback fixture")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	audio, err := os.ReadFile(fixture)
	must(err)
	if len(audio) < 1600 {
		t.Fatal("short MP3 fixture")
	}
	base := filepath.Join(t.TempDir(), "Radio café 電台")
	t.Setenv("HOME", base)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(base, "cache"))
	t.Setenv("YAKKER_REWIND", "disk")
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		request := requests.Add(1)
		if request == 1 {
			// The first live connection ends early. Capture starts only once
			// playback has recovered and the rewind ring contains several pages.
			_, _ = w.Write(audio[:min(len(audio), 16000)])
			return
		}
		if request == 2 {
			// Keep the live edge fixed while seeking and exporting.
			for n := 0; n < 24*16000; n += len(audio) {
				if _, err := w.Write(audio); err != nil {
					return
				}
			}
			w.(http.Flusher).Flush()
			<-req.Context().Done()
			return
		}
		// Capture discards initial backlog, so keep sending audio past
		// the first wall-clock second even with this accelerated fixture.
		for {
			if _, err := w.Write(audio); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			select {
			case <-req.Context().Done():
				return
			case <-time.After(150 * time.Millisecond):
			}
		}
	}))
	defer server.Close()
	st := station{"fixture", "Local radio", server.URL + "/live.mp3"}
	other := station{"other", "Second station", server.URL + "/other.mp3"}
	open := func() *panel {
		t.Helper()
		r, _, err := desktopRecorder(t.Context(), base, []station{st, other}, st)
		must(err)
		s := &session{ctx: t.Context(), r: r, dataDir: filepath.Join(base, "yakker-go"), desktopPolling: true, null: true, volume: 65}
		s.l.backend = r.backend
		s.l.asyncProgress = true
		return &panel{session: s, expanded: true}
	}
	p := open()
	defer func() {
		if p != nil {
			p.close()
		}
	}()
	wait := func(what string, ready func() bool) {
		t.Helper()
		until := time.Now().Add(15 * time.Second)
		for !ready() {
			if time.Now().After(until) {
				t.Fatalf("timed out waiting for %s: %+v, %d requests", what, p.read(), requests.Load())
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	export := func(name string) {
		t.Helper()
		must(p.prepareCut())
		if p.cut == nil || p.cut.length() < 4*sampleRate {
			t.Fatal("missing clip source", p.status)
		}
		p.cut.path.SetText(filepath.Join(p.snapshot.Settings.Folder, name+".opus"))
		p.cut.end = true
		p.moveCut(4 * sampleRate)
		p.cut.end = false
		p.moveCut(sampleRate)
		must(p.saveCut())
	}
	must(p.loadPreferences())
	must(p.refresh())
	must(p.tune(0))
	wait("reconnected stream", func() bool {
		end, _, played := p.stats()
		return requests.Load() >= 2 && end >= 21*sampleRate && played > sampleRate && !p.read().reconnecting
	})
	must(p.live())
	must(p.toggle())
	must(p.seek(.5))
	end, pos, played := p.stats()
	if end-pos < 10*sampleRate {
		t.Fatal("failed to rewind", end, pos)
	}
	export("Live café")
	if _, after, _ := p.stats(); after != pos {
		t.Fatal("live clip moved paused playhead", pos, after)
	}
	// Start a capture of another station while paused behind the live edge.
	p.recordNow()
	p.rule.station = other
	p.rule.minutes.SetText("45")
	p.rule.label.SetText("Afternoon show")
	must(p.startCapture())
	if len(p.snapshot.Recordings) != 1 || p.snapshot.Recordings[0].StationID != other.ID || p.snapshot.Recordings[0].Label != "Afternoon show" {
		t.Fatal("capture did not use the chosen station", p.snapshot.Recordings)
	}
	wait("encoded recording", func() bool {
		paths, err := filepath.Glob(filepath.Join(p.snapshot.Settings.Folder, "*.partial"))
		must(err)
		if len(paths) != 1 {
			return false
		}
		info, err := os.Stat(paths[0])
		return err == nil && info.Size() > 32000
	})
	if _, after, _ := p.stats(); after != pos || !p.paused || p.r.current != st {
		t.Fatal("capture changed listening state", pos, after, p.paused, p.r.current)
	}
	must(p.change("stop", p.snapshot.Recordings[0].ID))
	must(p.toggle())
	wait("rewound playback", func() bool { _, _, n := p.stats(); return n > played+sampleRate/4 })
	must(p.live())
	if p.read().fraction < .95 {
		t.Fatal("failed to return to live")
	}
	wait("finalized recording", func() bool {
		must(p.refresh())
		return len(p.snapshot.Recordings) == 1 && p.snapshot.Recordings[0].Playable
	})
	item := p.snapshot.Recordings[0]
	if item.DurationSeconds < 6 {
		t.Fatalf("short capture %.3fs", item.DurationSeconds)
	}
	must(p.play(item.ID))
	wait("saved playback", func() bool { return p.head().Frame > 0 })
	must(p.adjust("speed", "1.5"))
	start := p.head().Frame
	wait("variable-speed playback", func() bool { return p.head().Frame > start+sampleRate/4 })
	must(p.toggle())
	must(p.adjust("seek", "2"))
	if h := p.head(); !h.Paused || h.Speed != 1.5 || h.Frame != 2*sampleRate {
		t.Fatal("speed or position lost", h)
	}
	const label = "Chapter 一"
	must(p.libraryAction("bookmark", label))
	export("Saved 電台")
	must(p.adjust("seek", "5"))
	p.close()
	p = nil

	p = open()
	must(p.loadPreferences())
	must(p.refresh())
	if len(p.snapshot.Recordings) != 1 || len(p.snapshot.Clips) != 2 {
		t.Fatal("library did not survive restart")
	}
	restored := p.snapshot.Recordings[0]
	if restored.ID != item.ID || !restored.Playable || restored.ResumePosition != 5 || len(restored.Bookmarks) != 1 {
		t.Fatal("saved state mismatch", restored)
	}
	mark := restored.Bookmarks[0]
	if mark.Name != label || mark.Position != 2 {
		t.Fatal("bookmark mismatch", mark)
	}
	must(p.play(item.ID))
	if h := p.head(); h.Frame < 5*sampleRate || h.Frame >= 6*sampleRate {
		t.Fatal("resume mismatch", h)
	}
	must(p.jumpSaved(item.ID, mark.Position))
	if h := p.head(); h.Frame < 2*sampleRate || h.Frame >= 3*sampleRate {
		t.Fatal("bookmark seek mismatch", h)
	}
	linked := 0
	for _, clip := range p.snapshot.Clips {
		wantStation := st.Name
		if clip.SourceRecordingID != "" {
			wantStation = other.Name
		}
		if !clip.Playable || clip.DurationSeconds != 3 || clip.StationName != wantStation {
			t.Fatal("bad clip", clip)
		}
		if clip.SourceRecordingID != "" {
			linked++
			if clip.SourceRecordingID != item.ID || clip.SourceStart != 1 {
				t.Fatal("clip provenance lost", clip)
			}
		}
		must(p.restartSaved(clip.ID, true))
		wait("clip replay", func() bool { return p.head().ID == clip.ID && p.head().Frame > 0 })
	}
	if linked != 1 {
		t.Fatal("expected one live and one recording clip")
	}
	t.Logf("recovered live stream, reopened %.2fs recording, bookmark, resume and two playable clips", item.DurationSeconds)
}
