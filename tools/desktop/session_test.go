package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func requireRecorder(t *testing.T) {
	t.Helper()
	if !librarySupported() {
		t.Skip("requires a local recording library")
	}
}

func TestDesktopSession(t *testing.T) {
	list := []station{{"test", "Test radio", "http://127.0.0.1:1/audio"}}
	r, _, err := desktopRecorder(t.Context(), t.TempDir(), list, list[0])
	if err != nil {
		t.Fatal(err)
	}
	s := &session{ctx: t.Context(), r: r, null: true}
	s.l.backend = r.backend
	defer s.close()
	if err = s.refresh(); err != nil {
		t.Fatal(err)
	}
	if s.read().play != "Play" {
		t.Fatal("expected idle")
	}
	if err = s.start(false); err != nil {
		t.Fatal(err)
	}
	s.gain(35)
	s.mute()
	if s.p.Gain() != 0 {
		t.Fatal("mute")
	}
	s.mute()
	if s.p.Gain() != 35 {
		t.Fatal("gain")
	}
	s.toggle()
	if err = s.p.Append(make([]int16, 2*sampleRate)); err != nil {
		t.Fatal(err)
	}
	s.seek(.5)
	if f := s.read().fraction; f < .49 || f > .51 {
		t.Fatal(f)
	}
	s.live()
	if s.read().play != "Pause" {
		t.Fatal("did not resume")
	}
	if s.playbackOnly() {
		return
	}
	if err = s.schedule("invalid", "09:00", "10:00"); err == nil {
		t.Fatal("bad date accepted")
	}
	if err = s.schedule(time.Now().Add(48*time.Hour).Format(time.DateOnly), "09:00", "10:00"); err != nil {
		t.Fatal(err)
	}
	if len(s.snapshot.Schedules) != 1 {
		t.Fatal("missing schedule")
	}
	if err = s.change("unschedule", s.snapshot.Schedules[0].ID); err != nil {
		t.Fatal(err)
	}
}

// Set YAKKER_MP3 to a 128 kb/s MP3 file to exercise the full capture path.
func TestDesktopRadio(t *testing.T) {
	requireRecorder(t)
	server := desktopRadioFixture(t)
	defer server.Close()
	list := []station{{"radio", "Radio", server.URL + "/live.mp3"}, {"other", "Other", server.URL + "/other.mp3"}}
	base := t.TempDir()
	r, err := openRecorder(t.Context(), base, list, list[0], false, false)
	if err != nil {
		t.Fatal(err)
	}
	s := &session{ctx: t.Context(), r: r, null: true, volume: 60}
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
	wait := func(fn func() bool) {
		t.Helper()
		deadline := time.Now().Add(8 * time.Second)
		for !fn() {
			if time.Now().After(deadline) {
				t.Fatalf("timeout: %+v, %+v", s.read(), s.snapshot.Recordings)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	must(s.refresh())
	must(s.tune(0))
	must(s.record())
	wait(func() bool { return s.read().played > 3*sampleRate })
	must(s.toggle())
	must(s.seek(.25))
	if f := s.read().fraction; f > .3 || f < .2 {
		t.Fatal(f)
	}
	must(s.live())
	must(s.record())
	wait(func() bool {
		must(s.refresh())
		return len(s.snapshot.Recordings) == 1 && s.snapshot.Recordings[0].Playable
	})
	id := s.snapshot.Recordings[0].ID
	s.close()
	s = nil
	r, err = openRecorder(t.Context(), base, list, list[0], false, false)
	if err != nil {
		t.Fatal(err)
	}
	s = &session{ctx: t.Context(), r: r, null: true, volume: 60}
	s.l.backend = r.backend
	must(s.refresh())
	must(s.play(id))
	wait(func() bool { return s.l.deck.Head().Frame > 0 })
	must(s.toggle())
	must(s.seek(.5))
	if f := s.read().fraction; f < .48 || f > .52 {
		t.Fatal(f)
	}
	must(s.tune(1))
	wait(func() bool { return s.read().played > 0 })
	if s.read().title != "Other" {
		t.Fatal(s.read())
	}
}

func desktopRadioFixture(t *testing.T) *httptest.Server {
	t.Helper()
	path := os.Getenv("YAKKER_MP3")
	if path == "" {
		t.Skip("provide YAKKER_MP3 for loopback capture")
	}
	audio, err := os.ReadFile(path)
	if err != nil || len(audio) < 1600 {
		t.Fatal("bad fixture", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		for {
			for offset := 0; offset < len(audio); offset += 1600 {
				if _, err := w.Write(audio[offset:min(offset+1600, len(audio))]); err != nil {
					return
				}
				w.(http.Flusher).Flush()
				select {
				case <-r.Context().Done():
					return
				case <-time.After(100 * time.Millisecond):
				}
			}
		}
	}))
	return server
}
