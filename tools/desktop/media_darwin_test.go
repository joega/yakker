//go:build gio && !ios && !yakker_portable

package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestMacNowPlayingUpdates(t *testing.T) {
	base := time.Now()
	s := mediaState{key: "one", title: "Live", speed: 1, playing: true, canChange: true}
	k := macKeys{last: s, published: base}
	s.position, s.length = 9e6, 10e6
	if k.changed(s, base.Add(10*time.Second)) {
		t.Fatal("republished live metadata just to advance the rewind ring")
	}
	s.title = "News"
	if !k.changed(s, base) {
		t.Fatal("lost new program title")
	}
	s.saved, s.speed, s.length = true, 1.5, 120e6
	k.last = s
	s.position += 15e6
	now := base.Add(10 * time.Second)
	if k.changed(s, now) {
		t.Fatal("republished normal saved progress")
	}
	s.position -= 3e6
	if !k.changed(s, now) {
		t.Fatal("lost saved seek")
	}
	s = k.last
	s.paused = true
	if !k.changed(s, base) {
		t.Fatal("lost pause")
	}
	k.last = s
	if k.changed(s, now) {
		t.Fatal("republished paused position")
	}
}

func TestMacMediaCommands(t *testing.T) {
	if os.Getenv("YAKKER_MAC_DIALOG_QA") != "1" {
		t.Skip("requires a disposable GUI session")
	}
	if os.Getenv("YAKKER_MAC_MEDIA_CHILD") != "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, "-test.v", "-test.run=^TestMacMediaCommands$")
		cmd.Env = append(os.Environ(), "YAKKER_MAC_MEDIA_CHILD=1")
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "--- PASS: TestMacMediaCommands ") {
			t.Fatalf("media commands: %v, %v, %s", err, ctx.Err(), out)
		}
		return
	}

	in := make(chan string, 8)
	k := newMacKeys(func(action string) { in <- action })
	defer k.close()
	s := mediaState{title: "Radio café", station: "Station", key: "test", speed: 1, canChange: true}
	k.update(s)
	if exerciseMacCommand(0) {
		t.Fatal("idle player registered keys")
	}
	s.playing = true
	k.update(s)
	for i, want := range []string{"play", "resume", "pause", "stop", "prev", "next"} {
		if !exerciseMacCommand(i) {
			t.Fatalf("missing native handler %d", i)
		}
		if got := <-in; got != want {
			t.Fatalf("command %d: got %q, want %q", i, got, want)
		}
	}
	stale := k.active.id
	s.canChange = false
	k.update(s)
	if exerciseMacCommand(0) {
		t.Fatal("clip editor kept remote targets")
	}
	s.canChange, s.saved, s.paused, s.length = true, true, true, 50e6
	k.update(s)
	if k.active.id == stale || !exerciseMacCommand(1) || <-in != "resume" {
		t.Fatal("paused saved playback lost resume")
	}
	k.close()
	if exerciseMacCommand(1) || len(in) != 0 {
		t.Fatal("remote command survived close")
	}
}
