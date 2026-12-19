package recording

import (
	"bufio"
	"errors"
	"io"
	"net"
	"slices"
	"sync"
	"testing"
	"time"
)

type wireInput struct {
	once            sync.Once
	stopped, closed chan struct{}
	frames          []int16
	err             error
}

func (s *wireInput) Stop()  { s.once.Do(func() { close(s.stopped) }) }
func (s *wireInput) Close() { close(s.closed) }
func (s *wireInput) ReadPCM(dst []int16) (int, error) {
	if len(s.frames) == 0 {
		<-s.stopped
		return 0, s.err
	}
	n := copy(dst, s.frames)
	s.frames = s.frames[n:]
	return n / 2, nil
}

func TestSocketCapture(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"drain", io.EOF}, {"fail", io.ErrUnexpectedEOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b := net.Pipe()
			defer a.Close()
			defer b.Close()
			ready := make(chan struct{})
			close(ready)
			capture := &socketCapture{conn: b, ready: ready}
			pcm := make([]int16, wireFrames*4+6)
			for i := range pcm {
				pcm[i] = int16(i*31 - 2000)
			}
			source := &wireInput{frames: pcm, err: tc.err, stopped: make(chan struct{}), closed: make(chan struct{})}
			go sendCapture(a, bufio.NewReader(a), source)
			capture.Stop()
			capture.Stop()
			var got []int16
			var dst [194]int16
			for {
				n, err := capture.ReadPCM(dst[:])
				if err != nil {
					if (err == io.EOF) != (tc.err == io.EOF) {
						t.Fatalf("unexpected terminal error %v", err)
					}
					break
				}
				got = append(got, dst[:2*n]...)
			}
			if !slices.Equal(got, pcm) {
				t.Fatalf("received %d samples, want %d intact", len(got), len(pcm))
			}
			select {
			case <-source.closed:
			case <-time.After(time.Second):
				t.Fatal("sender leaked")
			}
		})
	}
}
func TestSocketCaptureTruncation(t *testing.T) {
	for _, data := range [][]byte{nil, {0, 0}, {1}, {1, 0}, {1, 0, 0, 0}, {0xff, 0x7f}} {
		a, b := net.Pipe()
		go func() {
			defer a.Close()
			if len(data) > 0 {
				_, _ = a.Write(data)
			}
		}()
		ready := make(chan struct{})
		close(ready)
		capture := &socketCapture{conn: b, ready: ready, history: 1}
		if _, err := capture.ReadPCM(make([]int16, 2)); err == nil || errors.Is(err, io.EOF) {
			t.Fatalf("accepted truncated %v: %v", data, err)
		}
		capture.Close()
	}
}
