package engine

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/joega/yakker/internal/recording"
)

func TestBufferedCaptureLifecycle(t *testing.T) {
	for _, mode := range []string{"stop", "cancel", "retune", "pressure"} {
		t.Run(mode, func(t *testing.T) {
			p := diskPlayer(t, 8)
			feed(t, p, 10)
			src, err := p.SubscribeAll(0)
			if err != nil {
				t.Fatal(err)
			}
			defer src.Close()
			feed(t, p, 1)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			job, err := (&Recorder{}).Start(ctx, recording.CaptureOptions{
				Path: filepath.Join(t.TempDir(), "take.partial"), End: time.Now().Add(time.Minute),
				Buffered: &recording.BufferedCapture{Frames: src.End - src.Start, Source: src},
			})
			if err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			switch mode {
			case "stop":
				for range 4 {
					wg.Go(job.Stop)
				}
			case "cancel":
				cancel()
			case "retune":
				p.Close()
			case "pressure":
				// Storage exhaustion can race a normal drain. Any already encoded
				// pages must survive, but the backlog may be discarded immediately.
				wg.Go(job.Stop)
				src.Close()
			}
			var result recording.CaptureResult
			select {
			case result = <-job.Done():
			case <-time.After(5 * time.Second):
				t.Fatal("encoder did not exit")
			}
			job.Stop()
			wg.Wait()
			switch mode {
			case "pressure":
				if result.Err != nil && !errors.Is(result.Err, os.ErrClosed) {
					t.Fatal(result.Err)
				}
			case "retune":
				if !errors.Is(result.Err, ErrCaptureInterrupted) {
					t.Fatal(result)
				}
			default:
				if result.Err != nil {
					t.Fatal(result.Err)
				}
			}
			if mode != "pressure" && result.DurationSeconds != 9 {
				t.Fatalf("lost queued audio on %s: %+v", mode, result)
			}
			if len(p.captures) != 0 {
				t.Fatal("tap still registered after stop")
			}
		})
	}
}

func TestLiveCaptureReconnectDoesNotDuplicateHistory(t *testing.T) {
	p := newTestPlayer(t, 4)
	var b stereo
	for i := range b {
		b[i] = int16(i)
	}
	if err := p.Append(b[:]); err != nil {
		t.Fatal(err)
	}
	c, err := p.Subscribe(0)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	attempts := 0
	want := append([]int16(nil), b[:]...)
	err = p.reconnect(ctx, func(ctx context.Context, sink sampleSink) error {
		attempts++
		if attempts > 2 {
			return errors.New("unexpected retry")
		}
		b[0] = int16(attempts)
		want = append(want, b[:]...)
		if err := sink(b[:], Rate); err != nil {
			return err
		}
		if attempts == 1 {
			p.RefreshStream(errors.New("network changed"))
			<-ctx.Done()
		} else {
			cancel()
		}
		return io.EOF
	}, nil, time.Millisecond)
	if !errors.Is(err, context.Canceled) || attempts != 2 {
		t.Fatal(err, attempts)
	}
	c.Stop()
	checkCapture(t, c, want, io.EOF)
}
