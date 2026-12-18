//go:build gio

package main

import (
	"math"
	"testing"

	"github.com/joega/yakker/internal/recording"
)

func TestMediaSeekBounds(t *testing.T) {
	s := mediaState{position: 2_000_000, length: 5_000_000}
	for _, c := range []struct {
		relative     bool
		offset, want int64
		valid        bool
	}{
		{true, math.MinInt64, 0, true}, {true, math.MaxInt64, s.length, true},
		{true, -100, 1_999_900, true}, {false, 0, 0, true}, {false, s.length, s.length, true},
		{false, -1, 0, false}, {false, s.length + 1, 0, false},
	} {
		n, ok := s.seekTarget(c.relative, c.offset)
		if ok != c.valid || ok && n != c.want {
			t.Errorf("%+v yielded %d, %t", c, n, ok)
		}
	}
	if _, ok := (mediaState{}).seekTarget(true, 1); ok {
		t.Fatal("empty timeline accepted a seek")
	}
}

func TestDesktopMediaSnapshot(t *testing.T) {
	p := panel{session: &session{r: &recorder{current: station{"id", "Radio", "https://private.invalid"}}, volume: 75, snapshot: &recording.Snapshot{ActiveCount: 2}}}
	s := p.mediaTrack()
	if s.playing || s.station != "Radio" || s.key != "id" || !s.countKnown || s.recordings != 2 || s.volume != .75 {
		t.Fatal(s)
	}
	p.muted, p.serviceDown = true, true
	if s = p.mediaTrack(); s.volume != 0 || s.countKnown {
		t.Fatal(s)
	}
}
