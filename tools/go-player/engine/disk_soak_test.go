package engine

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Run explicitly with YAKKER_DISK_SOAK=1 and TMPDIR on the filesystem to
// exercise. Encode the same varying PCM twice so one ring cannot affect
// the oracle. Include the extra slots in the disk ring in every revolution.
func TestDiskFullRingSoak(t *testing.T) {
	if os.Getenv("YAKKER_DISK_SOAK") != "1" {
		t.Skip("set YAKKER_DISK_SOAK=1 to encode six hours of stereo twice")
	}
	ram, disk := newTestPlayer(t, Seconds), diskPlayer(t, Seconds)
	ram.EnableWaveform()
	disk.EnableWaveform()
	const revolutions = 12
	const stride = pageSize * block
	slots := int64(len(disk.packets.pages))
	var pcm stereo
	var phase uint32
	start := time.Now()
	for turn := int64(1); turn <= revolutions; turn++ {
		// Drift across page boundaries, including over an entire extra page.
		target := turn * (slots*stride + 23*block)
		for pos, _, _ := ram.Stats(); pos < target; pos += block {
			step := uint32(173+pos/block%1081) * uint32((1<<32)/Rate)
			for i := range block {
				phase += step
				v := int16(phase>>16) / 2
				pcm[2*i], pcm[2*i+1] = v, -v
			}
			if err := ram.Append(pcm[:]); err != nil {
				t.Fatal(err)
			}
			if err := disk.Append(pcm[:]); err != nil {
				t.Fatal(err)
			}
		}
		size, err := disk.disk.file.Stat()
		if err != nil {
			t.Fatal(err)
		}
		if size.Size() != slots*int64(pageBytes) {
			t.Fatal("cache size", size.Size())
		}
		disk.mu.Lock()
		failed := disk.disk.failed
		resident := 0
		for _, p := range disk.packets.pages {
			if p != nil {
				resident++
			}
		}
		disk.mu.Unlock()
		if failed || resident > 1 || disk.HistoryFloor() != 0 {
			t.Fatal("unexpected fallback", failed, resident)
		}
		var a, b [311]uint16
		ram.Waveform(a[:])
		disk.Waveform(b[:])
		if a != b {
			t.Fatal("waveform changed", turn)
		}
		first := target - Seconds*Rate
		if _, err := disk.Freeze(first-1, first+1); err == nil {
			t.Fatal("expired audio exposed")
		}
		for from := first; from < target; from += 120 * Rate {
			to := min(target, from+120*Rate)
			want, err := ram.Freeze(from, to)
			if err != nil {
				t.Fatal(err)
			}
			got, err := disk.Freeze(from, to)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(want.packets, got.packets) || !slices.Equal(want.sizes, got.sizes) ||
				!slices.Equal(want.tail, got.tail) || want.skip != got.skip || want.frames != got.frames {
				t.Fatal("snapshot changed", turn, from)
			}
		}
		// Cover the oldest available frame, a cold unaligned page boundary
		// and the exact handoff to the uncompressed tail.
		mid := (first + Seconds*Rate/2) / stride * stride
		for _, pos := range []int64{first, mid - 117, target - recent - 503} {
			compareDiskPlayback(t, ram, disk, pos, Rate)
		}
		t.Logf("turn=%d audio_seconds=%.2f bytes=%d elapsed=%s", turn, float64(target)/Rate, size.Size(), time.Since(start).Round(time.Millisecond))
	}
}

// Compare only rendered frames. A cold callback can return silence while
// waiting for read-ahead but must not advance past any audio.
func compareDiskPlayback(t *testing.T, ram, disk *Player, pos, frames int64) {
	t.Helper()
	for _, p := range []*Player{ram, disk} {
		_, at, _ := p.Stats()
		if moved := p.SeekFrames(pos - at); moved != pos-at {
			t.Fatal("seek clamped", pos, at, moved)
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	var x, y [4 * block]byte
	for frames > 0 {
		_, _, before := disk.Stats()
		disk.Render(y[:4*min(block, frames)])
		_, _, after := disk.Stats()
		n := after - before
		if n == 0 {
			if time.Now().After(deadline) {
				t.Fatal("stalled", pos, frames)
			}
			time.Sleep(time.Millisecond)
			continue
		}
		ram.Render(x[:4*n])
		if !bytes.Equal(x[:4*n], y[:4*n]) {
			t.Fatal("sample mismatch", pos, frames)
		}
		frames -= n
	}
}

// Start an export and multiple cold seeks while the producer crosses a
// physical wrap. All selected audio remains inside the moving 30 s window.
func TestDiskSeekDuringExport(t *testing.T) {
	ram, disk := newTestPlayer(t, 30), diskPlayer(t, 30)
	feed(t, ram, 35)
	feed(t, disk, 35)
	path := filepath.Join(t.TempDir(), "live.opus")
	const from, to = 18*Rate + 17, 29*Rate - 44
	ctx := t.Context()
	start := make(chan struct{})
	done := make(chan error, 2)
	go func() {
		<-start
		var pcm stereo
		for range 11 * Rate / block {
			if err := disk.Append(pcm[:]); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	go func() {
		<-start
		cut, err := disk.Freeze(from, to)
		if err == nil {
			err = cut.Export(ctx, path, 0, cut.Frames())
		}
		done <- err
	}()
	close(start)
	// Always finish both workers before the player and export directory close.
	func() {
		defer func() {
			for range 2 {
				if err := <-done; err != nil {
					t.Error(err)
				}
			}
		}()
		for _, pos := range []int64{23 * Rate, 18*Rate + 55, 27 * Rate, 20 * Rate, 25*Rate + 9} {
			compareDiskPlayback(t, ram, disk, pos, Rate)
		}
	}()
	if t.Failed() {
		return
	}
	saved, err := OpenSaved(path, to-from)
	if err != nil {
		t.Fatal(err)
	}
	defer saved.Close()
	samples := make([]int16, 2*(to-from))
	if n, err := saved.ReadPCM(samples); n != to-from || err != nil {
		t.Fatal("short export", n, err)
	}
	want, err := ram.ClipRange(from, to)
	if err != nil {
		t.Fatal(err)
	}
	// The export goes through another lossy Opus encode. Check for drift or
	// substituted silence with waveform correlation rather than exact bytes.
	var dot, aa, bb float64
	for i, v := range want {
		a, b := float64(v), float64(samples[i])
		dot += a * b
		aa += a * a
		bb += b * b
	}
	if aa == 0 || bb == 0 || dot/math.Sqrt(aa*bb) < 0.94 {
		t.Fatal("unexpected export waveform", dot/math.Sqrt(aa*bb))
	}
}
