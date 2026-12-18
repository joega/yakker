package engine

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"testing"
	"testing/iotest"
)

// MPEG-1 Layer III, 128 kb/s at 44.1 kHz. Zero side information and
// spectral data encode silence, without a fixture or an external encoder.
func TestMP3Streaming(t *testing.T) {
	for _, mode := range []byte{0, 0xc0} {
		frame := make([]byte, 417)
		copy(frame, []byte{0xff, 0xfb, 0x90, mode})
		stream := append(bytes.Repeat([]byte{0x55}, 1800), bytes.Repeat(frame, 12)...)
		count := 0
		err := decode(bufio.NewReaderSize(iotest.OneByteReader(bytes.NewReader(stream)), 32), func(pcm []int16, rate int) error {
			if len(pcm) != 2304 || rate != 44100 || Peak(pcm) != 0 {
				t.Fatal(len(pcm), rate, Peak(pcm))
			}
			count++
			return nil
		})
		if !errors.Is(err, io.EOF) || count != 12 {
			t.Fatal(mode, count, err)
		}
		stop := errors.New("stop")
		if err := decodeMP3(bufio.NewReader(bytes.NewReader(stream)), func([]int16, int) error { return stop }); !errors.Is(err, stop) {
			t.Fatal(err)
		}
	}
}

func TestMP3BoundedResync(t *testing.T) {
	err := decodeMP3(bufio.NewReader(bytes.NewReader(make([]byte, 40000))), nil)
	if err == nil || errors.Is(err, io.EOF) {
		t.Fatal("unbounded garbage scan", err)
	}
}
