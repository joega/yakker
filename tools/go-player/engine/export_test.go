package engine

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestUnicodeClipPublication(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "Québec 東京")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, "Après le match 🎧.opus")
	samples := make([]int16, 2*Rate)
	for i := range Rate {
		samples[i*2], samples[i*2+1] = tone(i), tone(i)
	}
	if err := SaveClip(path, samples, Rate); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveClip(path, samples[:Rate], Rate); err == nil {
		t.Fatal("overwrote the first clip")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
		t.Fatal("changed existing audio", err)
	}
	audio, err := OpenSaved(path, Rate)
	if err != nil {
		t.Fatal(err)
	}
	defer audio.Close()
	clear(samples)
	if n, err := audio.ReadPCM(samples); err != nil || n != Rate || Peak(samples) == 0 {
		t.Fatal("clip decode", n, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	err = saveStream(ctx, filepath.Join(folder, "cancelled.opus"), Rate, func(emit func([]int16)) error {
		emit(samples)
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled clip", err)
	}
	if entries, err := os.ReadDir(folder); err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
		t.Fatal("unexpected files after cancellation or collision", entries, err)
	}
}
