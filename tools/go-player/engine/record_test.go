package engine

import (
	"bytes"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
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

func TestCaptureWindowTrimsOlderBurstAndBoundsDuration(t *testing.T) {
	var got []int16
	w := captureWindow{limit: Rate + 1, write: func(s []int16) error { got = append(got, s...); return nil }}
	pcm := make([]int16, Rate*2*9+42)
	for i := range pcm {
		pcm[i] = int16(i)
	}
	for _, chunk := range [][]int16{pcm[:4012], pcm[4012:]} {
		if err := w.push(chunk); err != nil {
			t.Fatal(err)
		}
	}
	w.first = time.Now().Add(-2 * time.Second)
	if err := w.push([]int16{5, 6, 7, 8}); err != nil {
		t.Fatal(err)
	}
	want := pcm[len(pcm)-2*Rate:]
	if len(got) != Rate*2+2 || !slices.Equal(got[:Rate*2], want) || got[Rate*2] != 5 {
		t.Fatal(len(got))
	}
}
