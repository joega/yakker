package main

import (
	"testing"
	"time"
)

func TestDesktopSession(t *testing.T) {
	list := []station{{"test", "Test radio", "http://127.0.0.1:1/audio"}}
	r, err := openRecorder(t.Context(), t.TempDir(), list, list[0], false, false)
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
