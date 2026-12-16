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
	start time.Time
	phase int
}

func (b *exercise) tick(s *session, expand func(), quit func()) {
	if !*bench {
		return
	}
	if b.start.IsZero() {
		b.start = time.Now()
		ready()
	}
	elapsed := time.Since(b.start)
	switch {
	case b.phase == 0 && elapsed >= 6*time.Second:
		s.check(s.tune(0))
	case b.phase == 1 && elapsed >= 14*time.Second:
		expand()
		s.check(s.seek(.5))
	case b.phase == 2 && elapsed >= 20*time.Second:
		quit()
	default:
		return
	}
	b.phase++
	fmt.Fprintf(os.Stderr, "PHASE %d rendered=%d\n", b.phase, s.read().played)
}
