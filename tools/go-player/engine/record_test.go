package engine

import (
	"bytes"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestRecordingPagesSurviveInterruption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "part.partial")
	w, err := newOpusWriter(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newOpusWriter(path); !errors.Is(err, os.ErrExist) {
		t.Fatal("output was not exclusive", err)
	}
	var samples stereo
	for i := range 100 {
		for j := range block {
			v := tone(i*block + j)
			samples[j*2], samples[j*2+1] = v, v
		}
		if err := w.write(samples[:]); err != nil {
			t.Fatal(err)
		}
	}
	before, err := probeOpus(t.Context(), path)
	if err != nil || before.DurationSeconds < 1.5 {
		t.Fatalf("live prefix: %+v %v", before, err)
	}
	result := w.finish()
	final, err := probeOpus(t.Context(), path)
	if result.Err != nil || err != nil || math.Abs(final.DurationSeconds-2) > 0.0001 || result.Bytes != final.Bytes {
		t.Fatal(result, final, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	last := bytes.LastIndex(raw, []byte("OggS"))
	for _, n := range []int{last + 1, last + 25, len(raw) - 1} {
		if err = os.WriteFile(path, raw[:n], 0600); err != nil {
			t.Fatal(err)
		}
		got, err := probeOpus(t.Context(), path)
		if err != nil || got.DurationSeconds < 1.5 || got.DurationSeconds >= 2 {
			t.Fatal(got, err)
		}
	}
	raw[30] ^= 1
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = probeOpus(t.Context(), path); err == nil {
		t.Fatal("accepted damaged header")
	}
}
