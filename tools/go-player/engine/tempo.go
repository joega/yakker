package engine

import (
	"errors"
	"io"
	"math"
)

// Tempo performs waveform-similarity overlap-add. Each 20 ms output block
// advances a variable amount of source time, without resampling voices.
type Tempo struct {
	file                         *SavedFile
	start, frames, output, total int64
	speed                        float64
	base                         int64
	buf                          []int16
	tail                         [block]int16
	haveTail                     bool
}

func NewTempo(file *SavedFile, start, end int64, speed float64) (*Tempo, error) {
	if !(speed >= .75 && speed <= 2) || start < 0 || start >= end || end > file.length {
		return nil, errors.New("invalid recording range or playback speed")
	}
	if err := file.SeekFrames(start); err != nil {
		return nil, err
	}
	return &Tempo{file: file, start: start, frames: end - start, speed: speed, total: int64(math.Round(float64(end-start) / speed)), buf: make([]int16, 0, block*10)}, nil
}

// Position is in source frames, independent of decoder read-ahead.
func (t *Tempo) Position() int64 {
	if t.output >= t.total {
		return t.start + t.frames
	}
	return t.start + int64(math.Round(float64(t.output)*t.speed))
}

const overlap = block / 2
const search = 432

// ReadBlock fills up to one 20 ms stereo block. Range boundaries are exact
// even when the recording doesn't end on a packet boundary.
func (t *Tempo) ReadBlock(dst []int16) (int, error) {
	if t.output >= t.total {
		return 0, io.EOF
	}
	n := int(min(block, t.total-t.output))
	if len(dst) < 2*n {
		return 0, io.ErrShortBuffer
	}
	if t.speed == 1 {
		got, err := t.file.ReadPCM(dst[:2*n])
		t.output += int64(got)
		return got, err
	}
	ideal := t.Position() - t.start
	// Keep a sliding input window, including enough history to choose an
	// earlier alignment at the very end of a slow-speed selection.
	keep := max(int64(0), ideal-block-search)
	if keep > t.base {
		discard := min(len(t.buf), int(keep-t.base)*2)
		t.buf = t.buf[:copy(t.buf, t.buf[discard:])]
		t.base += int64(discard / 2)
	}
	want := min(t.frames, ideal+search+block+overlap)
	count := int(want-t.base) * 2
	if count > len(t.buf) {
		old := len(t.buf)
		t.buf = t.buf[:count]
		if _, err := t.file.ReadPCM(t.buf[old:]); err != nil {
			return 0, err
		}
	}
	avail := len(t.buf) / 2
	center := int(ideal - t.base)
	at := min(center, max(0, avail-n))
	if t.haveTail {
		lo := max(0, center-search)
		hi := min(center+search, avail-max(n, overlap))
		if hi >= lo {
			at = t.match(lo, hi, center)
		}
	}
	for i := 0; i < n; i++ {
		for ch := 0; ch < 2; ch++ {
			v := int(t.buf[2*min(at+i, avail-1)+ch])
			if t.haveTail && i < overlap {
				v = (int(t.tail[2*i+ch])*(overlap-i) + v*i) / overlap
			}
			dst[2*i+ch] = int16(v)
		}
	}
	t.haveTail = avail >= at+n+overlap
	if t.haveTail {
		copy(t.tail[:], t.buf[2*(at+n):])
	}
	t.output += int64(n)
	return n, nil
}

// Compare overlapping windows on a subsampled grid. A small distance
// penalty favors the expected time in silence or periodic signals.
func (t *Tempo) match(lo, hi, center int) int {
	best, score := lo, math.Inf(1)
	for pos := lo; pos <= hi; pos++ {
		sum := float64((pos - center) * (pos - center))
		for i := 0; i < overlap; i += 8 {
			d := float64(t.buf[2*(pos+i)]) - float64(t.tail[2*i])
			sum += d * d
			if sum >= score {
				break
			}
		}
		if sum < score {
			best, score = pos, sum
		}
	}
	return best
}
