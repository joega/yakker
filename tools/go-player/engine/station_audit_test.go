package engine

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestDiskStation is opt-in. disk_audit.py starts one isolated process per
// station and independently decodes the exported file after the player exits.
func TestDiskStation(t *testing.T) {
	url := os.Getenv("YAKKER_AUDIT_URL")
	if url == "" || os.Getenv("YAKKER_AUDIT_DIR") == "" {
		t.Skip("requires a station supplied by disk_audit.py")
	}
	start := int64(2 * Rate)
	if os.Getenv("YAKKER_AUDIT_CLIP") == "cross-page" {
		start = 5 * Rate // cross the 5.12-second file page boundary
	}
	target := start + 10*Rate
	p := diskPlayer(t, Seconds)
	p.EnableWaveform()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		err := p.StreamWithTitle(ctx, url, func(err error, delay time.Duration) {
			t.Logf("reconnect in %s: %v", delay, err)
		}, func(string) {})
		if ctx.Err() == nil {
			t.Errorf("unexpected stream exit: %v", err)
		}
	}()
	defer func() { cancel(); <-stopped }()

	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	var out [4 * block]byte
	render := func(frames int64) {
		select {
		case <-ctx.Done():
			end, cur, played := p.Stats()
			t.Fatalf("%v (received=%d cursor=%d played=%d)", ctx.Err(), end, cur, played)
		case <-stopped:
			t.Fatal("stream stopped")
		case <-tick.C:
			p.Render(out[:4*frames])
		}
	}
	// A cold read may leave a callback partially filled. Bound the final
	// request rather than assuming all prior calls advanced by whole blocks.
	for {
		_, cur, _ := p.Stats()
		if cur >= target {
			if cur != target {
				t.Fatal("unexpected cursor jump", cur)
			}
			break
		}
		render(min(block, target-cur))
	}
	p.Pause(true)
	// Discard decoder read-ahead so the seek must reload the first 5.12 s
	// from the file, even if the listener was on that page as it spilled.
	p.mu.Lock()
	clear(p.disk.hot[:])
	cold := !p.disk.failed
	for n := int64(0); n <= (start+2*Rate-1+p.delay)/(pageSize*block); n++ {
		cold = cold && p.page(n) == nil
	}
	p.mu.Unlock()
	if !cold {
		t.Fatal("selected pages did not spill")
	}
	if n := p.SeekFrames(-10 * Rate); n != -10*Rate {
		t.Fatal("wrong rewind distance", n)
	}
	cut, err := p.Freeze(start, start+2*Rate)
	if err != nil {
		t.Fatal(err)
	}
	want, err := cut.Samples(ctx, 0, cut.Frames())
	if err != nil {
		t.Fatal(err)
	}
	p.Pause(false)
	for i := 0; i < len(want); {
		_, _, played := p.Stats()
		render(block)
		_, cur, now := p.Stats()
		if now == played {
			continue // asynchronous page fetch
		}
		if now-played != block || cur != start+int64(i/2)+block {
			t.Fatal("rewound playhead skipped audio", cur, now-played)
		}
		for j := range 2 * block {
			if int16(binary.LittleEndian.Uint16(out[2*j:])) != want[i] {
				t.Fatal("playback differs from frozen clip at sample", i)
			}
			i++
		}
	}
	if err := cut.Export(ctx, filepath.Join(os.Getenv("YAKKER_AUDIT_DIR"), "clip.opus"), 0, cut.Frames()); err != nil {
		t.Fatal(err)
	}
	p.Live()
	end, cur, played := p.Stats()
	if end-cur > Rate || p.HistoryFloor() != 0 {
		t.Fatal("failed to return live or lost history", end, cur)
	}
	render(block)
	if _, _, now := p.Stats(); now <= played {
		t.Fatal("live playback did not resume")
	}
	p.mu.Lock()
	failed := p.disk.failed
	p.mu.Unlock()
	if failed {
		t.Fatal("fell back to RAM")
	}
}
