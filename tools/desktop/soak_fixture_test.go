//go:build gio && !yakker_portable

package main

import (
	"fmt"
	"testing"
	"time"
)

// The CI tone and windows-qa.sh produce untagged MPEG-1 Layer III at
// 128 kbit/s, 44.1 kHz. Count samples rather than assuming the last
// padded frame of a repeated file occupies exactly its nominal byte rate.
type toneBlock struct {
	data    []byte
	samples int64
}

func splitTone(audio []byte) ([]toneBlock, error) {
	size := len(audio)
	var blocks []toneBlock
	for len(audio) > 0 {
		end := 0
		var samples int64
		for n := 0; n < 4 && end < len(audio); n++ {
			h := audio[end:]
			if len(h) < 4 || h[0] != 0xff || h[1]&0xfe != 0xfa || h[2]&0xfc != 0x90 {
				return nil, fmt.Errorf("expected untagged 128 kb/s 44.1 kHz MP3 fixture at byte %d", size-len(h))
			}
			end += 144*128000/44100 + int(h[2]>>1&1)
			if end > len(audio) {
				return nil, fmt.Errorf("truncated fixture frame")
			}
			samples += 1152
		}
		blocks = append(blocks, toneBlock{audio[:end], samples})
		audio = audio[end:]
	}
	if len(blocks) == 0 {
		return nil, fmt.Errorf("empty MP3 fixture")
	}
	return blocks, nil
}

// Recompute the deadline from the original epoch so socket writes,
// scheduler overshoot and rounding never compound over a long run.
func toneTime(samples int64) time.Duration {
	return time.Duration(samples) * time.Second / 44100
}

func TestToneClock(t *testing.T) {
	var audio []byte
	for i := range 78 {
		padding := 0
		if i%20 != 0 {
			padding = 1
		}
		audio = append(audio, 0xff, 0xfb, 0x90|byte(padding<<1), 0x64)
		audio = append(audio, make([]byte, 417+padding-4)...)
	}
	blocks, err := splitTone(audio)
	if err != nil {
		t.Fatal(err)
	}
	var samples int64
	var size int
	for _, b := range blocks {
		samples += b.samples
		size += len(b.data)
	}
	if len(blocks) != 20 || samples != 78*1152 || size != 32600 || blocks[19].samples != 2*1152 {
		t.Fatalf("blocks=%d samples=%d size=%d", len(blocks), samples, size)
	}
	// The nominal byte clock would run about 721 ms fast over 14,135
	// loops. Round only once after accumulating the sample count.
	if got := toneTime(samples*14135) - time.Duration(size*14135)*time.Second/16000; got != 721173469*time.Nanosecond {
		t.Fatalf("unexpected sample clock correction: %s", got)
	}
	if got := toneTime(44100 * 11 * 3600); got != 11*time.Hour {
		t.Fatal(got)
	}
	for _, bad := range [][]byte{nil, audio[:len(audio)-1], audio[1:], append(audio, 0)} {
		if _, err := splitTone(bad); err == nil {
			t.Fatal("invalid fixture accepted")
		}
	}
}
