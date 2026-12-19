package engine

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func checkCapture(t *testing.T, c *LiveCapture, want []int16, terminal error) {
	t.Helper()
	var dst [2 * 733]int16
	var count int
	for {
		n, err := c.ReadPCM(dst[:])
		if err != nil {
			if n != 0 || !errors.Is(err, terminal) || count != len(want) {
				t.Fatalf("at frame %d of %d: n=%d error=%v", count/2, len(want)/2, n, err)
			}
			return
		}
		if n == 0 || count+n*2 > len(want) || !slices.Equal(dst[:n*2], want[count:count+n*2]) {
			t.Fatalf("unexpected audio at frame %d", count/2)
		}
		count += n * 2
	}
}

func TestLiveCaptureBoundary(t *testing.T) {
	p := diskPlayer(t, 50)
	feed(t, p, 62)
	p.Pause(true)
	p.Mute(true)
	const start = 12*Rate + 37
	want, err := p.ClipRange(start, 62*Rate)
	if err != nil {
		t.Fatal(err)
	}
	c, err := p.Subscribe(start)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.Start != start || c.End != 62*Rate || c.spool == nil {
		t.Fatal(c.Start, c.End, c.spool)
	}
	f := c.spool
	// The next live block straddles two Append calls. A partial block is
	// not observable until the append that completes it.
	var b stereo
	for i := range b {
		b[i] = int16(i)
	}
	for _, part := range [][]int16{b[:330], b[330:]} {
		if err := p.Append(part); err != nil {
			t.Fatal(err)
		}
	}
	c.Stop()
	c.Stop()
	feed(t, p, 60)
	p.Close()
	checkCapture(t, c, append(want, b[:]...), io.EOF)
	if _, err := f.Stat(); err == nil {
		t.Fatal("spool retained after catch-up")
	}
}

func TestLiveCaptureRange(t *testing.T) {
	p := newTestPlayer(t, 4)
	feed(t, p, 5)
	c, err := p.SubscribeRange(-1, 5*Rate-133)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.Start != Rate || c.End != 5*Rate-133 {
		t.Fatal(c.Start, c.End)
	}
	want, err := p.ClipRange(c.Start, c.End)
	if err != nil {
		t.Fatal(err)
	}
	feed(t, p, 5)
	checkCapture(t, c, want, io.EOF)
	if _, err := p.Subscribe(0); err == nil {
		t.Fatal("expired bookmark accepted")
	}
	if _, err := p.SubscribeRange(-1, 6*Rate); err == nil {
		t.Fatal("empty clip accepted")
	}
	c2, err := p.SubscribeAll(0)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	if c2.Start != 6*Rate {
		t.Fatal(c2.Start)
	}
	p.Close()
	if _, err := p.SubscribeAll(0); err == nil {
		t.Fatal("closed player accepted")
	}
}

func TestLiveCaptureStopAndLag(t *testing.T) {
	p := newTestPlayer(t, 1)
	slow, err := p.Subscribe(0)
	if err != nil {
		t.Fatal(err)
	}
	defer slow.Close()
	slow.live = make(chan *stereo, 2)
	ok, err := p.Subscribe(0)
	if err != nil {
		t.Fatal(err)
	}
	defer ok.Close()
	buf := make([]int16, 3*block*2)
	for i := range buf {
		buf[i] = int16(i)
	}
	if err := p.Append(buf); err != nil {
		t.Fatal(err)
	}
	p.Close()
	checkCapture(t, slow, buf[:2*block*2], ErrCaptureLagged)
	checkCapture(t, ok, buf, ErrCaptureInterrupted)
}

func TestLiveCaptureBlockedRead(t *testing.T) {
	p := newTestPlayer(t, 1)
	c, err := p.Subscribe(0)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	done := make(chan error, 1)
	go func() {
		var b stereo
		_, err := c.ReadPCM(b[:])
		done <- err
	}()
	c.Stop()
	select {
	case err := <-done:
		if !errors.Is(err, io.EOF) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("blocked read")
	}
}

func TestLiveCaptureExport(t *testing.T) {
	p := diskPlayer(t, 125)
	feed(t, p, 122)
	dir := t.TempDir()
	path := filepath.Join(dir, "full.opus")
	c, err := p.SubscribeRange(3, 122*Rate-11)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	p.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := c.Export(ctx, path); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
	if err := c.Export(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	f, err := OpenSaved(path, c.End-c.Start)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := f.SeekFrames(c.End - c.Start - Rate); err != nil {
		t.Fatal(err)
	}
	var b stereo
	if n, err := f.ReadPCM(b[:]); err != nil || n != block || Peak(b[:]) < 3000 {
		t.Fatal(n, err, Peak(b[:]))
	}
}
