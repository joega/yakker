package main

import (
	"flag"
	"fmt"
	"os"
	"time"
)

// Called only from a toolkit's UI thread. The harness measures first mapped
// surface separately, so different event loop startup semantics don't matter.
var bench = flag.Bool("bench", false, "exercise idle, playback and expanded modes with -stream and -null")

type exercise struct {
	start           time.Time
	phase           int
	long, submitted bool
}

func (b *exercise) tick(s *session, expand func(), quit func()) {
	if !*bench {
		return
	}
	if b.start.IsZero() {
		b.start = time.Now()
		b.long = os.Getenv("YAKKER_BENCH_LONG") == "1"
		ready()
	}
	elapsed := time.Since(b.start)
	live, expanded, done := 6*time.Second, 14*time.Second, 20*time.Second
	if b.long {
		live, expanded, done = 26*time.Second, 62*time.Second, 98*time.Second
	}
	switch {
	case b.phase == 0 && elapsed >= live:
		s.check(s.tune(0))
	case b.phase == 1 && elapsed >= expanded:
		expand()
		s.check(s.seek(.5))
	case b.phase == 2 && elapsed >= done:
		quit()
	default:
		return
	}
	b.phase++
	fmt.Fprintf(os.Stderr, "PHASE %d rendered=%d\n", b.phase, s.read().played)
}

// Called after Gio accepts the first frame. This includes layout and font
// discovery, but cannot tell when the compositor actually displays it.
func (b *exercise) frameSubmitted() {
	if b.long && !b.submitted {
		b.submitted = true
		fmt.Fprintln(os.Stderr, "YAKKER_SUBMITTED")
	}
}
