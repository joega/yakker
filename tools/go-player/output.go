package main

import (
	"context"
	"fmt"
	"os"
	"sync/atomic"
	"time"

	"github.com/gen2brain/malgo"
)

type outputManager struct {
	reset  chan struct{}
	cancel context.CancelFunc
	done   chan struct{}
}

func (m *outputManager) refresh() {
	select {
	case m.reset <- struct{}{}:
	default:
	}
}
func (m *outputManager) close() { m.cancel(); <-m.done }

// supervisePlayback is shared by the terminal and desktop clients. Device
// lifetime and driver callbacks stay on this side of the audio boundary.
func supervisePlayback(ctx context.Context, render func([]byte), null bool) *outputManager {
	return superviseOutput(ctx, render, func(cb malgo.DeviceCallbacks) (func(), error) {
		return openOutput(null, cb)
	}, time.Second)
}

type deviceOpen func(malgo.DeviceCallbacks) (func(), error)

// The OS handles normal default-route changes. When a backend stops calling
// us, reopen the default device from this goroutine, never from a callback.
// Each generation has its own signals so teardown cannot stop its successor.
func superviseOutput(ctx context.Context, render func([]byte), open deviceOpen, interval time.Duration) *outputManager {
	ctx, cancel := context.WithCancel(ctx)
	m := &outputManager{make(chan struct{}, 1), cancel, make(chan struct{})}
	go func() {
		defer close(m.done)
		delay := interval
		for ctx.Err() == nil {
			stopped := make(chan struct{}, 1)
			var active atomic.Bool
			closeDevice, err := open(malgo.DeviceCallbacks{
				Data: func(out, _ []byte, _ uint32) { active.Store(true); render(out) },
				Stop: func() {
					select {
					case stopped <- struct{}{}:
					default:
					}
				},
			})
			if err != nil {
				fmt.Fprintf(os.Stderr, "Audio output unavailable (%v). Retrying in %s.\n", err, delay)
				select {
				case <-ctx.Done():
					return
				case <-m.reset:
					delay = interval
				case <-time.After(delay):
					delay = min(8*interval, delay*2)
				}
				continue
			}
			opened := time.Now()
			unexpectedStop := false
			if ctx.Err() == nil {
				fmt.Fprintln(os.Stderr, "Audio output opened.")
			}
			ticker := time.NewTicker(interval)
			misses := 0
		monitor:
			for {
				select {
				case <-ctx.Done():
					break monitor
				case <-m.reset:
					break monitor
				case <-stopped:
					unexpectedStop = true
					fmt.Fprintln(os.Stderr, "Audio output stopped. Reopening.")
					break monitor
				case <-ticker.C:
					if active.Swap(false) {
						misses = 0
						continue
					}
					misses++
					if misses >= 3 {
						fmt.Fprintln(os.Stderr, "Audio callback stalled. Reopening.")
						break monitor
					}
				}
			}
			ticker.Stop()
			closeDevice()
			// A backend may start successfully and immediately stop. Rate
			// limit that failure mode just like an error during open.
			if unexpectedStop && time.Since(opened) < interval {
				select {
				case <-ctx.Done():
					return
				case <-m.reset:
					delay = interval
				case <-time.After(delay):
					delay = min(8*interval, delay*2)
				}
			} else {
				delay = interval
			}
		}
	}()
	return m
}
