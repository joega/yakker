package engine

/*
#include <opusenc.h>
static int configure_recording(OggOpusEnc *e) {
 int rc = ope_encoder_ctl(e, OPUS_SET_BITRATE(24000));
 if (!rc) rc = ope_encoder_ctl(e, OPE_SET_MUXING_DELAY(9600));
 if (!rc) rc = ope_encoder_ctl(e, OPE_SET_DECISION_DELAY(0));
 return rc;
}
*/
import "C"

import (
	"context"
	"errors"
	"io"
	"os"
	"sync"
	"time"
	"unsafe"

	"github.com/joega/yakker/internal/recording"
)

// Recorder jobs run independently of playback, including when there is no
// output device. The shared manager owns scheduling and linked part retries.
type Recorder struct {
	mu     sync.Mutex
	active map[*capture]struct{}
}

type capture struct {
	cancel   context.CancelFunc
	done     chan recording.CaptureResult
	finished chan struct{}
}

func (j *capture) Stop()                                { j.cancel(); <-j.finished }
func (j *capture) Done() <-chan recording.CaptureResult { return j.done }

// NetworkChanged closes stale readers. The scheduler keeps each playable
// part and retries inside the original capture window.
func (r *Recorder) NetworkChanged() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for j := range r.active {
		j.cancel()
	}
}

func (r *Recorder) Start(parent context.Context, o recording.CaptureOptions) (recording.CaptureJob, error) {
	if err := parent.Err(); err != nil {
		return nil, err
	}
	if !o.End.After(time.Now()) {
		return nil, errors.New("recording end has passed")
	}
	w, err := newOpusWriter(o.Path)
	if err != nil {
		return nil, err
	}
	if o.Buffered != nil {
		return recordBuffered(parent, o, w), nil
	}
	window := captureWindow{limit: int64(time.Until(o.End).Seconds() * Rate), write: w.write}
	ctx, cancel := context.WithDeadline(parent, o.End)
	j := &capture{cancel, make(chan recording.CaptureResult, 1), make(chan struct{})}
	r.mu.Lock()
	if r.active == nil {
		r.active = make(map[*capture]struct{})
	}
	r.active[j] = struct{}{}
	r.mu.Unlock()
	go func() {
		defer close(j.finished)
		defer close(j.done)
		defer cancel()
		var h playlistCursor
		var conv converter
		var started time.Time
		watchdog := time.AfterFunc(25*time.Second, cancel)
		err := h.receive(ctx, o.URL, func(samples []int16, rate int) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if started.IsZero() {
				started = time.Now()
			}
			watchdog.Reset(25 * time.Second)
			return conv.push(window.push, samples, rate)
		})
		watchdog.Stop()
		ended := time.Now()
		if ctx.Err() != nil {
			err = nil
		} // lifecycle reason and early exits are handled by Manager
		r.mu.Lock()
		delete(r.active, j)
		r.mu.Unlock()
		if w.err == nil {
			err = errors.Join(err, window.flush())
		}
		result := w.finish()
		result.StartedAt, result.EndedAt = started, ended
		result.Err = errors.Join(result.Err, err)
		j.done <- result
	}()
	return j, nil
}

// Pull complete pages out of libopusenc so the exclusive file descriptor
// never has to be reopened by name and a crash loses only buffered audio.
type opusWriter struct {
	enc     *C.OggOpusEnc
	file    *os.File
	mono    []int16
	samples int64
	err     error
}

func opeError(code C.int) error {
	if code == 0 {
		return nil
	}
	return errors.New(C.GoString(C.ope_strerror(code)))
}
func newOpusWriter(path string) (*opusWriter, error) {
	tags := C.ope_comments_create()
	if tags == nil {
		return nil, errors.New("cannot allocate recording tags")
	}
	defer C.ope_comments_destroy(tags)
	var rc C.int
	enc := C.ope_encoder_create_pull(tags, Rate, 1, 0, &rc)
	if enc == nil {
		return nil, opeError(rc)
	}
	if err := opeError(C.configure_recording(enc)); err != nil {
		C.ope_encoder_destroy(enc)
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		C.ope_encoder_destroy(enc)
		return nil, err
	}
	return &opusWriter{enc: enc, file: f}, nil
}
func writeOpusPages(enc *C.OggOpusEnc, f *os.File) error {
	var data *C.uchar
	var n C.opus_int32
	for {
		if rc := C.ope_encoder_get_page(enc, &data, &n, 0); rc <= 0 {
			return opeError(rc)
		}
		if _, err := f.Write(unsafe.Slice((*byte)(unsafe.Pointer(data)), int(n))); err != nil {
			return err
		}
	}
}
func (w *opusWriter) write(stereo []int16) error {
	if len(stereo) == 0 {
		return nil
	}
	w.mono = w.mono[:0]
	for i := 0; i < len(stereo); i += 2 {
		w.mono = append(w.mono, int16((int(stereo[i])+int(stereo[i+1]))/2))
	}
	w.err = opeError(C.ope_encoder_write(w.enc, (*C.opus_int16)(unsafe.Pointer(&w.mono[0])), C.int(len(w.mono))))
	if w.err == nil {
		w.samples += int64(len(w.mono))
		w.err = writeOpusPages(w.enc, w.file)
	}
	return w.err
}
func (w *opusWriter) finish() recording.CaptureResult {
	defer C.ope_encoder_destroy(w.enc)
	if w.err == nil && w.samples > 0 {
		w.err = opeError(C.ope_encoder_drain(w.enc))
		if w.err == nil {
			w.err = writeOpusPages(w.enc, w.file)
		}
	}
	err := errors.Join(w.err, w.file.Sync(), w.file.Close())
	if err != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		result, probeErr := probeOpus(ctx, w.file.Name())
		result.Err = errors.Join(err, probeErr)
		return result
	}
	info, err := os.Stat(w.file.Name())
	if err != nil {
		return recording.CaptureResult{Err: err}
	}
	return recording.CaptureResult{Bytes: info.Size(), DurationSeconds: float64(w.samples) / Rate}
}

// Some live servers immediately send many seconds of older audio. Retain
// the newest second during the first second of decoding, then stream to
// disk normally. The absolute sample budget also bounds later HLS bursts.
type captureWindow struct {
	write     func([]int16) error
	limit     int64
	first     time.Time
	pending   []int16
	offset    int
	streaming bool
}

func (w *captureWindow) push(pcm []int16) error {
	if w.first.IsZero() {
		w.first = time.Now()
	}
	if !w.streaming && time.Since(w.first) < time.Second {
		if w.pending == nil {
			w.pending = make([]int16, 0, 2*Rate)
		}
		n := min(len(pcm), cap(w.pending)-len(w.pending))
		w.pending = append(w.pending, pcm[:n]...)
		for pcm = pcm[n:]; len(pcm) > 0; {
			n = copy(w.pending[w.offset:], pcm)
			w.offset = (w.offset + n) % len(w.pending)
			pcm = pcm[n:]
		}
		return nil
	}
	if !w.streaming {
		if err := w.flush(); err != nil {
			return err
		}
	}
	return w.emit(pcm)
}
func (w *captureWindow) flush() error {
	if w.streaming {
		return nil
	}
	w.streaming = true
	pending := w.pending
	w.pending = nil
	if err := w.emit(pending[w.offset:]); err != nil {
		return err
	}
	return w.emit(pending[:w.offset])
}
func (w *captureWindow) emit(samples []int16) error {
	frames := min(int64(len(samples)/2), w.limit)
	if frames <= 0 {
		return nil
	}
	w.limit -= frames
	return w.write(samples[:frames*2])
}

// A subscription already has a precise boundary and no server startup
// burst. Drain even on an immediate Stop so the promised prefix survives.
func recordBuffered(parent context.Context, o recording.CaptureOptions, w *opusWriter) *capture {
	input := o.Buffered
	src := input.Source
	now := time.Now()
	limit := input.Frames + max(0, int64(o.End.Sub(now).Seconds()*Rate))
	j := &capture{src.Stop, make(chan recording.CaptureResult, 1), make(chan struct{})}
	go func() {
		defer close(j.finished)
		defer close(j.done)
		defer src.Close()
		ctx, cancel := context.WithDeadline(parent, o.End)
		defer cancel()
		defer context.AfterFunc(ctx, src.Stop)()
		buf := make([]int16, 2*4096)
		var err error
		for {
			n, readErr := src.ReadPCM(buf)
			if n > 0 && w.samples < limit {
				if err = w.write(buf[:2*min(int64(n), limit-w.samples)]); err != nil {
					break
				}
			}
			if readErr != nil {
				if !errors.Is(readErr, io.EOF) {
					err = readErr
				}
				break
			}
		}
		ended := time.Now()
		result := w.finish()
		result.EndedAt = ended
		result.Err = errors.Join(result.Err, err)
		j.done <- result
	}()
	return j
}
