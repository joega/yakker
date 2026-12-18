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
	render := func() {
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-stopped:
			t.Fatal("stream stopped")
		case <-tick.C:
			p.Render(out[:])
		}
	}
	for {
		render()
		_, cur, _ := p.Stats()
		if cur == 12*Rate {
			break
		}
	}
	p.Pause(true)
	// Discard decoder read-ahead so the seek must reload the first 5.12 s
	// from the file, even if the listener was on that page as it spilled.
	p.mu.Lock()
	clear(p.disk.hot[:])
	cold := p.page(0) == nil && !p.disk.failed
	p.mu.Unlock()
	if !cold {
		t.Fatal("first page did not spill")
	}
	if n := p.SeekFrames(-10 * Rate); n != -10*Rate {
		t.Fatal("wrong rewind distance", n)
	}
	cut, err := p.Freeze(2*Rate, 4*Rate)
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
		render()
		_, cur, now := p.Stats()
		if now == played {
			continue // asynchronous page fetch
		}
		if now-played != block || cur != 2*Rate+int64(i/2)+block {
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
	render()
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
