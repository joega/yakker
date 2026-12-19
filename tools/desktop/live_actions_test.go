//go:build gio

package main

import (
	"testing"
	"time"

	"gioui.org/widget"
	"github.com/joega/yakker/internal/recording"
	"github.com/joega/yakker/tools/go-player/engine"
)

func liveTestPanel(t *testing.T) *panel {
	t.Helper()
	src, err := engine.New(60)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(src.Close)
	p := &panel{session: &session{ctx: t.Context(), p: src, generation: 1, bufferMinutes: 1, desktopPolling: true}}
	if err := src.Append(make([]int16, 60*sampleRate*2)); err != nil {
		t.Fatal(err)
	}
	src.Live()
	return p
}

func TestLiveReplayAtHeardPosition(t *testing.T) {
	p := liveTestPanel(t)
	for _, seconds := range []int64{10, 30, 60} {
		p.p.Live()
		if err := p.toggle(); err != nil {
			t.Fatal(err)
		}
		_, before, _ := p.stats()
		if err := p.liveAction("replay", seconds); err != nil {
			t.Fatal(err)
		}
		_, after, _ := p.stats()
		if p.paused || after != max(0, before-seconds*sampleRate) {
			t.Fatal(seconds, before, after, p.paused)
		}
		p.p.Render(make([]byte, 960*4))
		if _, pos, _ := p.stats(); pos <= after {
			t.Fatal("replay did not resume")
		}
	}
	if p.liveAction("replay", 11) == nil {
		t.Fatal("unrecognized interval")
	}
	p.liveOnly = true
	if p.liveAction("markLive", 0) == nil || p.liveAction("replay", 10) == nil {
		t.Fatal("live only accepted history")
	}
}

func TestLiveMarksExpireOutOfOrder(t *testing.T) {
	p := liveTestPanel(t)
	for _, sec := range []int64{38, 1, 20} {
		if !p.p.PlayFrom(sec * sampleRate) {
			t.Fatal(sec)
		}
		if err := p.liveAction("markLive", 0); err != nil {
			t.Fatal(err)
		}
	}
	if p.liveAction("markLive", 0) == nil || len(p.liveMarks()) != 3 {
		t.Fatal("duplicate mark")
	}
	if err := p.p.Append(make([]int16, 4*sampleRate*2)); err != nil {
		t.Fatal(err)
	}
	if m := p.liveMarks(); len(m) != 2 || m[0].ID != 1 || m[1].ID != 3 {
		t.Fatal(m)
	}
	if p.liveAction("jumpLive", 2) == nil || p.p.PlayFrom(sampleRate) {
		t.Fatal("expired mark should not seek")
	}
	for _, tc := range []struct{ id, pos int64 }{{1, 38}, {0, 20}} {
		if err := p.liveAction("jumpLive", tc.id); err != nil {
			t.Fatal(err)
		}
		if _, pos, _ := p.stats(); pos != tc.pos*sampleRate {
			t.Fatal(pos)
		}
	}
	if err := p.liveAction("removeLive", 3); err != nil || len(p.liveMarks()) != 1 {
		t.Fatal(err)
	}
	if p.liveAction("removeLive", 3) == nil {
		t.Fatal("deleted twice")
	}
	p.bufferMinutes = -1
	if err := p.live(); err != nil || len(p.liveMarks()) != 0 {
		t.Fatal("temporary marks survived Go live", err)
	}
}

func TestLiveMarksLimitAndExpiryNotice(t *testing.T) {
	p := liveTestPanel(t)
	for i := 1; i <= maxLiveMarks+1; i++ {
		p.p.PlayFrom(int64(i) * sampleRate)
		if err := p.liveAction("markLive", 0); err != nil {
			t.Fatal(err)
		}
	}
	if m := p.liveMarks(); len(m) != maxLiveMarks || m[0].ID != 2 {
		t.Fatal(m)
	}
	p.r = &recorder{}
	p.snapshot = &recording.Snapshot{}
	p.liveUntil = time.Now().Add(-time.Second)
	p.read()
	if p.status != "" {
		t.Fatal("stale notice")
	}
	p.liveNotice("Live bookmark added")
	p.status = "Separate error"
	p.liveUntil = time.Now().Add(-time.Second)
	p.read()
	if p.status != "Separate error" {
		t.Fatal("lost unrelated error")
	}
}

func TestLiveRowsReleaseExpiredButtons(t *testing.T) {
	p := &panel{buttons: map[string]*widget.Clickable{"liveMark1:0": {}, "liveMark1:1": {}, "liveMark2:0": {}}}
	marks := []liveMark{{ID: 1, Frame: 100}, {ID: 2, Frame: 200}}
	p.syncLiveRows(marks)
	// The owner prunes its marks in place.
	marks[0] = marks[1]
	p.syncLiveRows(marks[:1])
	if len(p.buttons) != 1 || p.buttons["liveMark2:0"] == nil {
		t.Fatal(p.buttons)
	}
	p.syncLiveRows(nil)
	if len(p.buttons) != 0 {
		t.Fatal(p.buttons)
	}
}
