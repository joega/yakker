package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func diskPlayer(t *testing.T, seconds int) *Player {
	t.Helper()
	p := newTestPlayer(t, seconds)
	dir := t.TempDir()
	if err := p.UseDiskHistory(dir); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal("named rewind file", files, err)
	}
	return p
}

func TestDiskWrapSeekAndClip(t *testing.T) {
	ram, disk := newTestPlayer(t, 23), diskPlayer(t, 23)
	for _, p := range []*Player{ram, disk} {
		p.EnableWaveform()
		p.Pause(true)
		feed(t, p, 73)
		p.Pause(false)
	}
	info, err := disk.disk.file.Stat()
	if err != nil || info.Size() != int64(len(disk.packets.pages)*pageBytes) {
		t.Fatal(info, err)
	}
	var a, b [97]uint16
	ram.Waveform(a[:])
	disk.Waveform(b[:])
	if a != b {
		t.Fatal("waveform changed")
	}
	frozen, err := disk.Freeze(50*Rate, 73*Rate)
	if err != nil {
		t.Fatal(err)
	}
	want, err := ram.ClipRange(50*Rate, 73*Rate)
	if err != nil {
		t.Fatal(err)
	}
	for _, pos := range []int64{50 * Rate, 12*pageSize*block - 117, 68*Rate + 19, 51 * Rate, 71 * Rate} {
		for _, p := range []*Player{ram, disk} {
			_, at, _ := p.Stats()
			p.SeekFrames(pos - at)
		}
		var x, y [4 * block]byte
		for range 90 {
			ram.Render(x[:])
			_, _, before := disk.Stats()
			deadline := time.Now().Add(time.Second)
			for {
				disk.Render(y[:])
				_, _, after := disk.Stats()
				if after > before {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("cold seek stalled", pos)
				}
				time.Sleep(time.Millisecond)
			}
			if !bytes.Equal(x[:], y[:]) {
				t.Fatal("playback differs", pos)
			}
		}
	}
	feed(t, disk, 30)
	got, err := frozen.Samples(t.Context(), 0, frozen.Frames())
	if err != nil || !slices.Equal(want, got) {
		t.Fatal("frozen clip changed", err)
	}
	disk.Close()
	if _, err = disk.disk.file.Stat(); err == nil {
		t.Fatal("leaked rewind descriptor")
	}
}

func TestDiskFailure(t *testing.T) {
	p := newTestPlayer(t, 10)
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if p.UseDiskHistory(path) == nil || p.disk != nil {
		t.Fatal("invalid cache accepted")
	}
	feed(t, p, 7)
	if _, err := p.ClipRange(0, Rate); err != nil {
		t.Fatal(err)
	}

	q := diskPlayer(t, 20)
	q.disk.file.Close()
	feed(t, q, 25)
	if !q.disk.failed {
		t.Fatal("missing fallback")
	}
	if _, err := q.ClipRange(5*Rate, 25*Rate); err != nil {
		t.Fatal(err)
	}
}

func TestDiskReadFailureReturnsLive(t *testing.T) {
	p := diskPlayer(t, 30)
	feed(t, p, 21)
	p.disk.file.Close()
	p.SeekFrames(11 * Rate)
	deadline := time.Now().Add(time.Second)
	for {
		end, pos, _ := p.Stats()
		if end == pos {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("stuck on unreadable page")
		}
		time.Sleep(time.Millisecond)
	}
	if p.HistoryFloor() != 21*Rate {
		t.Fatal("discarded audio still available")
	}
	feed(t, p, 8)
	if _, err := p.ClipRange(21*Rate, 29*Rate); err != nil {
		t.Fatal(err)
	}
}

// Exercise an active producer wrapping the file while the callback and
// independent clip reader both need older pages.
func TestDiskConcurrentWrap(t *testing.T) {
	p := diskPlayer(t, 30)
	feed(t, p, 35)
	p.SeekFrames(8 * Rate)
	start := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		<-start
		var pcm stereo
		for range 10 * Rate / block {
			if err := p.Append(pcm[:]); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	close(start)
	defer func() {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	var out [4 * block]byte
	for i := range 20 {
		p.Render(out[:])
		a, err := p.Freeze(16*Rate, 34*Rate)
		if err != nil {
			t.Fatal(err)
		}
		samples, err := a.Samples(t.Context(), int64(i), Rate)
		if err != nil || Peak(samples) < 5000 {
			t.Fatal("lost retained audio", err)
		}
	}
}

// A file can return a full-length damaged page without an I/O error.
// Clip reads must fail without moving playback. Only a required read
// failure should discard history and restart the ring in RAM.
func TestDiskDamagedPageRecovery(t *testing.T) {
	for _, damage := range []string{"zeroed", "short"} {
		t.Run(damage, func(t *testing.T) {
			p := diskPlayer(t, 30)
			feed(t, p, 24)
			// The second page is cold and covers 5.12–10.24 seconds.
			f := p.disk.file
			if damage == "zeroed" {
				if _, err := f.WriteAt(make([]byte, pageBytes), int64(pageBytes)); err != nil {
					t.Fatal(err)
				}
			} else if err := f.Truncate(int64(pageBytes) + 73); err != nil {
				t.Fatal(err)
			}
			if _, err := p.Freeze(7*Rate, 8*Rate); err == nil {
				t.Fatal("damaged clip accepted")
			}
			if _, pos, _ := p.Stats(); pos != 0 || p.HistoryFloor() != 0 {
				t.Fatal("clip failure moved playback")
			}
			p.SeekFrames(7 * Rate)
			deadline := time.Now().Add(time.Second)
			for p.HistoryFloor() == 0 {
				if time.Now().After(deadline) {
					t.Fatal("damaged page stalled playback")
				}
				time.Sleep(time.Millisecond)
			}
			if end, pos, _ := p.Stats(); end != 24*Rate || pos != end || p.HistoryFloor() != end {
				t.Fatal("did not return live", end, pos, p.HistoryFloor())
			}
			if _, err := p.Freeze(0, Rate); err == nil {
				t.Fatal("discarded history still accessible")
			}
			feed(t, p, 8)
			pcm, err := p.ClipRange(24*Rate, 32*Rate)
			if err != nil || Peak(pcm) < 5000 {
				t.Fatal("cannot freeze new audio", err)
			}
			var out [4 * block]byte
			p.Render(out[:])
			if _, _, played := p.Stats(); played != block || bytes.Equal(out[:], make([]byte, len(out))) {
				t.Fatal("playback did not recover", played)
			}
			feed(t, p, 30)
			if _, err := p.Freeze(32*Rate, 62*Rate); err != nil {
				t.Fatal("RAM history did not survive wrap", err)
			}
		})
	}
}

// Even a valid checksum from a replacement page cannot satisfy an old
// request once the producer has reused that physical slot.
func TestDiskRejectsRecycledSlot(t *testing.T) {
	p := diskPlayer(t, 30)
	feed(t, p, 44)
	data := make([]byte, pageBytes)
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.readPage(0, data); err == nil {
		t.Fatal("read newer audio for expired request")
	}
	if err := p.readPage(int64(len(p.packets.pages)), data); err != nil {
		t.Fatal(err)
	}
}
