// Diagnostic-only replacement for benchmark.go in isolated copies of both
// staged trees. The shipped player and its normal smoke test are unchanged.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"
)

var bench = flag.Bool("bench", false, "measure separate live and delayed expanded playback")

type exercise struct {
	start         time.Time
	phase, frames int
	submitted     bool
}

func (b *exercise) tick(s *session, expand func(), quit func()) {
	if !*bench {
		return
	}
	if b.start.IsZero() {
		b.start = time.Now()
		ready()
	}
	duration := 36 * time.Second
	if b.phase == 0 {
		duration = 26 * time.Second
	}
	if time.Since(b.start) < duration {
		return
	}
	// Capture lag before changing the mode. Use the same 18-second delay
	// as the normal midpoint seek, after twice as much audio has arrived.
	var end, pos, played int64
	if s.active() {
		end, pos, played = s.stats()
	}
	elapsed := time.Since(b.start)
	switch b.phase {
	case 0:
		s.check(s.tune(0))
	case 1:
		expand()
	case 2:
		s.check(s.seek(.75))
	case 3:
		quit()
	}
	b.phase++
	fmt.Fprintf(os.Stderr, "PHASE %d rendered=%d ui=%d elapsed_ms=%d lag_ms=%d\n",
		b.phase, played, b.frames, elapsed.Milliseconds(), (end-pos)*1000/sampleRate)
	b.start, b.frames = time.Now(), 0
}

func (b *exercise) frameSubmitted() {
	b.frames++
	if !b.submitted {
		b.submitted = true
		fmt.Fprintln(os.Stderr, "YAKKER_SUBMITTED")
	}
}
