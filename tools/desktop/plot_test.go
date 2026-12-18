//go:build gio

package main

import (
	"math"
	"os"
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

func TestPeakCacheReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audio.opus")
	pcm := make([]int16, 2*engine.Rate)
	if err := engine.SaveClip(path, pcm, engine.Rate); err != nil {
		t.Fatal(err)
	}
	var cache peakCache
	first := cache.load(t.Context(), path, engine.Rate)
	again := cache.load(t.Context(), path, engine.Rate)
	if len(first) == 0 || len(again) == 0 || &first[0] != &again[0] {
		t.Fatal("cache miss")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if cache.load(t.Context(), path, engine.Rate) != nil {
		t.Fatal("missing audio reused")
	}
	for i := range pcm {
		pcm[i] = 12000
	}
	if err := engine.SaveClip(path, pcm, engine.Rate); err != nil {
		t.Fatal(err)
	}
	if slices.Max(cache.load(t.Context(), path, engine.Rate)) < 1000 {
		t.Fatal("replaced file reused")
	}
}
