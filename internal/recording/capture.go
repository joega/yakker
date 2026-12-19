package recording

import (
	"errors"
	"sync"
	"time"
)

// captureBitsPerSecond is the nominal bitrate for new VBR recordings.
const captureBitsPerSecond = 24_000

var errCaptureStopTimeout = errors.New("capture: encoder did not stop gracefully")
var errCaptureReaderTimeout = errors.New("capture: stream reader did not stop gracefully")
var errCaptureEncoderFailed = errors.New("capture: encoder exited unsuccessfully")

// CaptureInput reads 48 kHz stereo frames. Stop seals the live tail for
// draining. Close interrupts reads and discards queued audio. It must be
// safe to call repeatedly and concurrently with Stop and ReadPCM.
type CaptureInput interface {
	ReadPCM([]int16) (int, error)
	Stop()
	Close()
}

type BufferedCapture struct {
	Source    CaptureInput
	Frames    int64
	Bookmarks []Bookmark
}

type CaptureOptions struct {
	Buffered                   *BufferedCapture
	FFmpeg, FFprobe, URL, Path string
	End                        time.Time
	StopGrace                  time.Duration
}
type CaptureResult struct {
	Bytes           int64
	DurationSeconds float64
	// Stream-reader lifetime, excluding encoder drain and later probing. These
	// are local process times, not timestamps of the broadcaster's programme.
	StartedAt, EndedAt time.Time
	Err                error
}

type Capture struct {
	stop      chan struct{}
	finished  chan struct{}
	done      chan CaptureResult
	once      sync.Once
	pid       int
	readerPID int
	startedAt time.Time
}

func (c *Capture) Done() <-chan CaptureResult { return c.done }
func (c *Capture) Stop()                      { c.once.Do(func() { close(c.stop) }); <-c.finished }
