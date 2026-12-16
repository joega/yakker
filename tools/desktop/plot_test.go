//go:build gio

package main

import (
	"math"
	"path/filepath"
	"slices"
	"testing"

	"github.com/joega/yakker/tools/go-player/engine"
)

func TestSavedPeaks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pulse.opus")
	const frames = engine.Rate * 2
	pcm := make([]int16, 2*frames)
	for i := frames / 2; i < frames; i++ {
		pcm[i*2+1] = int16(18000 * math.Sin(440*2*math.Pi*float64(i)/engine.Rate))
	}
	if err := engine.SaveClip(path, pcm, engine.Rate); err != nil {
		t.Fatal(err)
	}
	wave := savedPeaks(t.Context(), path, frames)
	if len(wave) != 1024 || slices.Max(wave[:400]) > 100 || slices.Max(wave[600:]) < 10000 {
		t.Fatal("expected silence followed by tone")
	}
}
