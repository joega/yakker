package engine

import (
	"io"
	"math"
	"testing"
)

func TestTempoPitchAndSourceClock(t *testing.T) {
	const frames = 3*Rate + 19
	path := savedTone(t, frames, false)
	s, err := OpenSaved(path, frames)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, speed := range []float64{.75, .9, 1, 1.25, 1.5, 1.75, 2} {
		const start = 373
		tempo, err := NewTempo(s, start, frames, speed)
		if err != nil {
			t.Fatal(err)
		}
		var out stereo
		total, crossings := 0, 0
		var prev int16
		for {
			n, err := tempo.ReadBlock(out[:])
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < n; i++ {
				v := out[i*2]
				if prev <= 0 && v > 0 {
					crossings++
				}
				prev = v
			}
			total += n
			if math.Abs(float64(tempo.Position()-start)-float64(total)*speed) > 1 {
				t.Fatal("clock drift", speed, total, tempo.Position())
			}
		}
		hz := float64(crossings) * Rate / float64(total)
		if math.Abs(hz-437) > 5 || tempo.Position() != frames || total != int(math.Round((frames-start)/speed)) {
			t.Fatal(speed, hz, total, tempo.Position())
		}
	}
}
