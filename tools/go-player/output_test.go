package main

import (
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gen2brain/malgo"
)

func TestOutputRecovery(t *testing.T) {
	var attempts, open, rendered atomic.Int32
	generations := make(chan malgo.DeviceCallbacks, 10)
	m := superviseOutput(t.Context(), func([]byte) { rendered.Add(1) }, func(cb malgo.DeviceCallbacks) (func(), error) {
		if attempts.Add(1) == 1 {
			return nil, errors.New("no device")
		}
		if open.Add(1) != 1 {
			t.Error("overlapping devices")
		}
		generations <- cb
		return func() { open.Add(-1); cb.Stop() }, nil
	}, 20*time.Millisecond)
	next := func() malgo.DeviceCallbacks {
		select {
		case cb := <-generations:
			return cb
		case <-time.After(2 * time.Second):
			t.Fatal("no replacement device")
			return malgo.DeviceCallbacks{}
		}
	}
	first := next()
	first.Data(nil, nil, 0)
	first.Stop()
	second := next()
	first.Stop() // delayed callback from a dead device
	second.Data(nil, nil, 0)
	m.refresh()
	third := next()
	third.Data(nil, nil, 0)
	next() // no more callbacks, watchdog must reopen
	m.close()
	if open.Load() != 0 || attempts.Load() != 5 || rendered.Load() != 3 {
		t.Fatal(open.Load(), attempts.Load(), rendered.Load())
	}
}

func TestNullDeviceReopen(t *testing.T) {
	generations := make(chan chan struct{}, 8)
	m := superviseOutput(t.Context(), func([]byte) {}, func(cb malgo.DeviceCallbacks) (func(), error) {
		events := make(chan struct{}, 1)
		render := cb.Data
		cb.Data = func(out, in []byte, n uint32) {
			render(out, in, n)
			select {
			case events <- struct{}{}:
			default:
			}
		}
		closeDevice, err := openOutput(true, cb)
		if err == nil {
			generations <- events
		}
		return closeDevice, err
	}, time.Second)
	defer m.close()
	for range 4 {
		select {
		case events := <-generations:
			select {
			case <-events:
			case <-time.After(2 * time.Second):
				t.Fatal("no audio callback")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("device did not open")
		}
		m.refresh()
	}
}

func TestNativeBackends(t *testing.T) {
	null := outputBackends(true)
	if len(null) != 1 {
		t.Fatalf("expected one test backend, got %v", null)
	}
	for host, want := range map[string][]malgo.Backend{
		"linux":   {malgo.BackendPulseaudio, malgo.BackendAlsa},
		"darwin":  {malgo.BackendCoreaudio},
		"windows": {malgo.BackendWasapi, malgo.BackendDsound, malgo.BackendWinmm},
		"unknown": nil,
	} {
		got := nativeBackends(host)
		if !slices.Equal(got, want) || slices.Contains(got, null[0]) {
			t.Errorf("%s: got %v, want %v", host, got, want)
		}
	}
}
