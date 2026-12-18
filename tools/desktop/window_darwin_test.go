//go:build gio && !ios && !yakker_portable

package main

import (
	"testing"

	"github.com/joega/yakker/internal/recording"
)

func TestMacBackgroundPolicy(t *testing.T) {
	s := recording.Snapshot{Schedules: []recording.Schedule{{Enabled: false}}}
	if macKeepOpen(s) {
		t.Fatal("disabled schedule kept idle player running")
	}
	s.ActiveCount = 1
	if !macKeepOpen(s) {
		t.Fatal("missed running capture")
	}
	s.ActiveCount = 0
	s.Schedules = append(s.Schedules, recording.Schedule{Enabled: true})
	if !macKeepOpen(s) {
		t.Fatal("missed upcoming schedule")
	}
	p := &panel{session: &session{}, events: make(chan func(), 1)}
	m := &macMedia{p: p}
	macOwner.Store(m)
	defer macOwner.Store(nil)
	yakkerMenuAction(6)
	if p.muted {
		t.Fatal("native callback bypassed desktop queue")
	}
	select {
	case f := <-p.events:
		f()
	default:
		t.Fatal("mute not queued")
	}
	if !p.muted {
		t.Fatal("mute not applied")
	}
	macOwner.Store(nil)
	yakkerMenuAction(6)
	if len(p.events) != 0 {
		t.Fatal("late action after shutdown")
	}
}
