package engine

import (
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func savedTone(t *testing.T, frames int, clip bool) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tone.opus")
	samples := make([]int16, frames*2)
	for i := range frames {
		samples[i*2] = tone(i)
		samples[i*2+1] = tone(i)
	}
	if clip {
		if err := SaveClip(path, samples, Rate); err != nil {
			t.Fatal(err)
		}
	} else {
		w, err := newOpusWriter(path)
		if err != nil {
			t.Fatal(err)
		}
		for len(samples) > 0 {
			n := min(2*block, len(samples))
			if err = w.write(samples[:n]); err != nil {
				t.Fatal(err)
			}
			samples = samples[n:]
		}
		if result := w.finish(); result.Err != nil {
			t.Fatal(result.Err)
		}
	}
	return path
}

func TestSavedSeekAndTrim(t *testing.T) {
	const frames = Rate*5 + 137
	for _, clip := range []bool{false, true} {
		path := savedTone(t, frames, clip)
		s, err := OpenSaved(path, frames)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		for _, pos := range []int64{0, Rate*4 + 23, Rate / 2, frames - 67, frames} {
			if err = s.SeekFrames(pos); err != nil {
				t.Fatal(err)
			}
			buf := make([]int16, 2*Rate)
			n, err := s.ReadPCM(buf)
			if n != min(Rate, frames-int(pos)) || n < Rate && err != io.EOF {
				t.Fatal(pos, n, err)
			}
			var dot, aa, bb float64
			for i := 0; i < n; i++ {
				a, b := float64(tone(i+int(pos))), float64(buf[2*i])
				dot += a * b
				aa += a * a
				bb += b * b
			}
			if n == Rate && dot/math.Sqrt(aa*bb) < .94 {
				t.Fatal("misaligned seek", pos, dot/math.Sqrt(aa*bb))
			}
		}
	}
}
func TestSavedCorruptPage(t *testing.T) {
	path := savedTone(t, Rate, false)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)-1] ^= 1
	if err = os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenSaved(path, Rate)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.ReadPCM(make([]int16, Rate*2)); err != errPage {
		t.Fatal(err)
	}
}
