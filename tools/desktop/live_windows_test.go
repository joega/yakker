//go:build gio

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Exercise the Windows foreground session, including the real timed
// miniaudio callback. Supply a short 128 kb/s MP3 via YAKKER_MP3.
func TestWindowsLivePlayer(t *testing.T) {
	path := os.Getenv("YAKKER_MP3")
	if path == "" {
		t.Skip("provide YAKKER_MP3 for loopback playback")
	}
	audio, err := os.ReadFile(path)
	if err != nil || len(audio) < 1600 {
		t.Fatal("bad MP3 fixture", err)
	}
	base := filepath.Join(t.TempDir(), "Yakker café 電台")
	t.Setenv("LocalAppData", base)
	t.Setenv("YAKKER_REWIND", "disk")
	var first, second atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		switch req.URL.Path {
		case "/first.mp3":
			if first.Add(1) == 1 {
				// End the stream early. A new request must resume playback.
				w.Write(audio[:min(16000, len(audio))])
				return
			}
		case "/second.mp3":
			second.Add(1)
		default:
			http.NotFound(w, req)
			return
		}
		// Burst enough audio to spill at least four 5.12s pages.
		for n := 0; n < 24*16000; n += len(audio) {
			if _, err := w.Write(audio); err != nil {
				return
			}
		}
		w.(http.Flusher).Flush()
		<-req.Context().Done()
	}))
	defer server.Close()
	list := []station{{"first", "First", server.URL + "/first.mp3"}, {"second", "Second", server.URL + "/second.mp3"}}
	r, managed, err := desktopRecorder(t.Context(), base, list, list[0])
	if err != nil || managed || r.manager == nil {
		t.Fatal("expected a foreground recorder", err)
	}
	s := &session{ctx: t.Context(), r: r, dataDir: filepath.Join(base, "yakker-go"), null: os.Getenv("YAKKER_TEST_DEVICE") != "1", desktopPolling: true, volume: 60}
	s.l.backend = r.backend
	defer func() {
		if s != nil {
			s.close()
		}
	}()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	wait := func(what string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatalf("%s timed out: %+v, requests %d/%d", what, s.read(), first.Load(), second.Load())
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	must(s.refresh())
	p := panel{session: s}
	must(p.loadPreferences())
	p.selectStation(1)
	if s.index != 1 || s.r.current.ID != "second" || s.p != nil {
		t.Fatal("idle selection")
	}
	p.selectStation(0)
	must(s.toggle())
	wait("stream recovery", func() bool {
		end, _, played := s.p.Stats()
		return first.Load() >= 2 && end >= 21*sampleRate && played >= 2*sampleRate && !s.read().reconnecting
	})
	s.gain(35)
	s.mute()
	if s.p.Gain() != 0 {
		t.Fatal("mute failed")
	}
	s.mute()
	if s.p.Gain() != 35 {
		t.Fatal("volume restore failed")
	}
	ring := func() string {
		t.Helper()
		matches, err := filepath.Glob(filepath.Join(base, "yakker", "yakker-rewind-*"))
		if err != nil || len(matches) != 1 {
			t.Fatalf("expected one disk ring, got %v (%v)", matches, err)
		}
		return matches[0]
	}
	old := ring()
	must(s.live())
	must(s.toggle())
	must(s.seek(.5))
	end, cursor, played := s.p.Stats()
	if end-cursor < 10*sampleRate {
		t.Fatal("seek failed", end, cursor)
	}
	must(s.toggle())
	wait("disk playback", func() bool { return s.read().played >= played+sampleRate })
	if s.p.HistoryFloor() != 0 || s.read().fraction > .8 {
		t.Fatal("lost history after rewind", s.read())
	}
	must(s.live())
	if s.read().fraction < .95 {
		t.Fatal("failed to return live", s.read())
	}
	// Use the suggested path without making the destination folder first.
	must(p.prepareCut())
	if p.cut == nil {
		t.Fatal("missing live clip editor")
	}
	must(p.saveCut())
	if len(p.snapshot.Clips) != 1 || !p.snapshot.Clips[0].Playable {
		t.Fatal("clip missing after save", p.snapshot.Clips)
	}
	p.selectStation(1)
	if s.p == nil {
		t.Fatal("station change", s.status)
	}
	wait("station change", func() bool { return second.Load() > 0 && s.read().played > 0 })
	if s.read().title != "Second" || s.p.Gain() != 35 || ring() == old {
		t.Fatal("station switch failed", s.read())
	}

	must(p.flushListening())
	s.close()
	s = nil
	exe, err := os.Executable()
	must(err)
	child := exec.CommandContext(t.Context(), exe, "-test.run=^TestWindowsReopenClip$", "-test.v")
	child.Env = append(os.Environ(), "YAKKER_TEST_REOPEN="+base)
	out, err := child.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: TestWindowsReopenClip") {
		t.Fatalf("reopen failed: %v %s", err, out)
	}
}

// Run from the live test so all application and codec state starts fresh.
func TestWindowsReopenClip(t *testing.T) {
	base := os.Getenv("YAKKER_TEST_REOPEN")
	if base == "" {
		t.Skip("called by TestWindowsLivePlayer")
	}
	list := []station{{ID: "first", Name: "First"}, {ID: "second", Name: "Second"}}
	r, _, err := desktopRecorder(t.Context(), base, list, list[0])
	if err != nil {
		t.Fatal(err)
	}
	s := &session{ctx: t.Context(), r: r, dataDir: filepath.Join(base, "yakker-go"), null: true}
	s.l.backend = r.backend
	defer s.close()
	p := panel{session: s}
	if err := p.loadPreferences(); err != nil {
		t.Fatal(err)
	}
	if err := s.refresh(); err != nil {
		t.Fatal(err)
	}
	if p.index != 1 || p.volume != 35 || len(p.snapshot.Clips) != 1 || !p.snapshot.Clips[0].Playable {
		t.Fatal("missing saved state", p.currentListening(), p.snapshot.Clips)
	}
	if err := s.l.play(p.snapshot.Clips[0].ID, true, true); err != nil {
		t.Fatal(err)
	}
	if s.l.deck.Head().Length < sampleRate {
		t.Fatal("short saved clip")
	}
}
